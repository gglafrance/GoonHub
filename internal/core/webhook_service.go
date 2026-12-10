package core

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"goonhub/internal/apperrors"
	"goonhub/internal/config"
	"goonhub/internal/data"
	"goonhub/internal/lifecycle"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// WebhookWorkerStatus is a remote worker's status, polled for the connected/disconnected
// events (workers.Service).
type WebhookWorkerStatus struct {
	ID     uint
	Name   string
	Status string
}

// WebhookWorkerLister lists the remote workers with their status.
type WebhookWorkerLister func() ([]WebhookWorkerStatus, error)

// Worker statuses compared by the monitor (workers.StatusOnline / StatusOffline).
const (
	webhookWorkerOnline  = "online"
	webhookWorkerOffline = "offline"
)

// webhookDigestCheck is how often the digests are checked for their window end.
const webhookDigestCheck = 15 * time.Second

// webhookDigestMaxItems bounds the distinct items kept by a digest.
const webhookDigestMaxItems = 10

// WebhookService sends the events to the Discord webhooks (docs/WEBHOOKS.md): it listens to
// the audit log, the event bus and a few hooks, matches the events against each enabled
// webhook (event types and filters), gathers the digest types over the webhook's window,
// and delivers through one queue per webhook (rate limits, retries, auto-disable on 404/401).
type WebhookService struct {
	repo     data.WebhookRepository
	cfg      config.WebhooksConfig
	eventBus *EventBus
	audit    *AuditService
	storage  *StoragePathService
	workers  WebhookWorkerLister
	images   WebhookImageSource
	sender   *discordSender
	logger   *zap.Logger
	lc       *lifecycle.Manager
	now      func() time.Time

	started atomic.Bool
	stopped atomic.Bool
	ingest  chan WebhookEvent
	busID   string

	mu      sync.RWMutex
	hooks   map[uint]data.Webhook
	wantBus bool

	queuesMu sync.Mutex
	queues   map[uint]*webhookQueue

	// digests is only used by the dispatcher goroutine
	digests map[webhookDigestKey]*webhookDigest
	// monitor state, only used by the monitor goroutine
	workerStatus map[uint]string
	diskLow      map[uint]bool
}

type webhookQueue struct {
	ch   chan WebhookEvent
	rate webhookRateState
}

type webhookDigestKey struct {
	webhookID uint
	eventType string
}

type webhookDigest struct {
	started time.Time
	count   int
	path    string
	items   []WebhookItem
	counts  map[string]int
}

// NewWebhookService creates the service; Start runs the listeners, the dispatcher and the
// monitors.
func NewWebhookService(repo data.WebhookRepository, cfg config.WebhooksConfig, eventBus *EventBus, audit *AuditService, logger *zap.Logger) *WebhookService {
	if cfg.MaxWebhooks <= 0 {
		cfg.MaxWebhooks = 20
	}
	if cfg.QueueSize <= 0 {
		cfg.QueueSize = 200
	}
	if cfg.DisableAfter <= 0 {
		cfg.DisableAfter = 3
	}
	if cfg.DeliveryLogSize <= 0 {
		cfg.DeliveryLogSize = 50
	}
	if cfg.DefaultDigestMinutes <= 0 {
		cfg.DefaultDigestMinutes = 10
	}
	if cfg.MonitorInterval <= 0 {
		cfg.MonitorInterval = time.Minute
	}
	if len(cfg.AllowedHosts) == 0 {
		cfg.AllowedHosts = []string{"discord.com", "discordapp.com", "canary.discord.com", "ptb.discord.com"}
	}
	logger = logger.With(zap.String("component", "webhooks"))
	return &WebhookService{
		repo:         repo,
		cfg:          cfg,
		eventBus:     eventBus,
		audit:        audit,
		sender:       newDiscordSender(cfg.RequestTimeout, cfg.MaxAttempts, cfg.InitialBackoff, cfg.MaxBackoff),
		logger:       logger,
		lc:           lifecycle.NewManager(logger),
		now:          time.Now,
		ingest:       make(chan WebhookEvent, 2048),
		hooks:        map[uint]data.Webhook{},
		queues:       map[uint]*webhookQueue{},
		digests:      map[webhookDigestKey]*webhookDigest{},
		workerStatus: map[uint]string{},
		diskLow:      map[uint]bool{},
	}
}

// SetStorage enables the low disk space check of the storage paths.
func (s *WebhookService) SetStorage(storage *StoragePathService) { s.storage = storage }

// SetImageSource enables the images of the messages (the webhooks' image mode).
func (s *WebhookService) SetImageSource(src WebhookImageSource) { s.images = src }

// SetWorkerLister enables the remote worker connected/disconnected events.
func (s *WebhookService) SetWorkerLister(fn WebhookWorkerLister) { s.workers = fn }

// Config returns the webhook configuration.
func (s *WebhookService) Config() config.WebhooksConfig { return s.cfg }

// reload refreshes the cached webhooks (after a change, and periodically).
func (s *WebhookService) reload(ctx context.Context) error {
	list, err := s.repo.List(ctx)
	if err != nil {
		return err
	}
	hooks := make(map[uint]data.Webhook, len(list))
	wantBus := false
	for _, w := range list {
		hooks[w.ID] = w
		if w.Enabled && webhookSubscribed(&w, WebhookEventBusEvent) {
			wantBus = true
		}
	}
	s.mu.Lock()
	s.hooks, s.wantBus = hooks, wantBus
	s.mu.Unlock()
	return nil
}

func (s *WebhookService) lookup(id uint) (data.Webhook, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	w, ok := s.hooks[id]
	return w, ok
}

func (s *WebhookService) enabledHooks() []data.Webhook {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]data.Webhook, 0, len(s.hooks))
	for _, w := range s.hooks {
		if w.Enabled {
			out = append(out, w)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Start loads the webhooks and runs the listeners, the dispatcher and the monitors. Nothing
// runs with webhooks.enabled false.
func (s *WebhookService) Start() {
	if !s.cfg.Enabled || !s.started.CompareAndSwap(false, true) {
		return
	}
	if err := s.reload(context.Background()); err != nil {
		s.logger.Error("Failed to load the webhooks", zap.Error(err))
	}
	s.lc.Go("webhooks-dispatcher", s.runDispatcher)
	s.lc.Go("webhooks-monitor", s.runMonitor)
	if s.eventBus != nil {
		id, ch := s.eventBus.SubscribeBuffered(1024)
		s.busID = id
		s.lc.Go("webhooks-bus", func(done <-chan struct{}) { s.runBus(done, ch) })
	}
	if s.audit != nil {
		s.audit.Subscribe(s.onAuditEntry)
	}
	s.Emit(WebhookEvent{
		Type: WebhookEventSystemStarted, Title: "GoonHub started",
		Fields: []WebhookField{{"Version", AppVersion(), true}},
	})
}

// Stop ends the listeners and the queues (messages still queued are dropped).
func (s *WebhookService) Stop(timeout time.Duration) {
	if !s.started.Load() || !s.stopped.CompareAndSwap(false, true) {
		return
	}
	if s.eventBus != nil && s.busID != "" {
		s.eventBus.Unsubscribe(s.busID)
	}
	if err := s.lc.Shutdown(timeout); err != nil {
		s.logger.Warn("Webhook queues did not stop in time", zap.Error(err))
	}
}

// Emit hands an event to the dispatcher without blocking (dropped when the intake is full or
// the service is not running). Safe on a nil service.
func (s *WebhookService) Emit(ev WebhookEvent) {
	if s == nil || !s.started.Load() || s.stopped.Load() {
		return
	}
	if ev.At.IsZero() {
		ev.At = s.now()
	}
	select {
	case s.ingest <- ev:
	default:
		s.logger.Warn("Webhook intake full, dropping an event", zap.String("type", ev.Type))
	}
}

func (s *WebhookService) runDispatcher(done <-chan struct{}) {
	ticker := time.NewTicker(webhookDigestCheck)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return
		case ev := <-s.ingest:
			s.dispatch(ev)
		case <-ticker.C:
			s.flushDigests()
		}
	}
}

func webhookSubscribed(w *data.Webhook, eventType string) bool {
	for _, e := range w.Events {
		if e == eventType {
			return true
		}
	}
	return false
}

// matchType reports whether a live event type matches a filter pattern ("scan:*" = prefix).
func matchType(pattern, eventType string) bool {
	if p, ok := strings.CutSuffix(pattern, "*"); ok {
		return strings.HasPrefix(eventType, p)
	}
	return pattern == eventType
}

func containsString(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// webhookEventPasses applies a webhook's filter of the event type to an event. min_count of
// a digest type is checked when the digest is sent.
func webhookEventPasses(typ *WebhookEventType, f data.WebhookEventFilter, ev WebhookEvent) bool {
	if f.OnlyFailures && typ.supportsFilter(WebhookFilterOnlyFailures) && !ev.Failed {
		return false
	}
	if f.MinSeverity != "" && typ.supportsFilter(WebhookFilterMinSeverity) {
		sev := ev.Severity
		if sev == "" {
			sev = typ.Severity
		}
		if webhookSeverityRank(sev) < webhookSeverityRank(f.MinSeverity) {
			return false
		}
	}
	if typ.Key == WebhookEventAuditAction {
		picked := len(f.Actions) > 0 || len(f.Categories) > 0
		if picked && !containsString(f.Actions, ev.Action) && !containsString(f.Categories, ev.Category) {
			return false
		}
		if !picked && f.MinSeverity == "" {
			return false
		}
	}
	if typ.Key == WebhookEventBusEvent {
		ok := false
		for _, p := range f.Types {
			if matchType(p, ev.BusType) {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	if !typ.Digest && f.MinCount > 0 && typ.supportsFilter(WebhookFilterMinCount) && max(ev.Count, 1) < f.MinCount {
		return false
	}
	return true
}

func (s *WebhookService) dispatch(ev WebhookEvent) {
	typ, ok := LookupWebhookEvent(ev.Type)
	if !ok {
		return
	}
	for _, w := range s.enabledHooks() {
		if !webhookSubscribed(&w, ev.Type) || !webhookEventPasses(typ, w.Filters[ev.Type], ev) {
			continue
		}
		if typ.Digest {
			s.addToDigest(w.ID, ev)
		} else {
			s.enqueue(w.ID, ev)
		}
	}
}

func (s *WebhookService) addToDigest(webhookID uint, ev WebhookEvent) {
	key := webhookDigestKey{webhookID, ev.Type}
	d := s.digests[key]
	if d == nil {
		d = &webhookDigest{started: s.now(), counts: map[string]int{}}
		s.digests[key] = d
	}
	d.count += max(ev.Count, 1)
	if d.path == "" {
		d.path = ev.Path
	}
	for _, it := range ev.Items {
		if _, seen := d.counts[it.Title]; seen {
			d.counts[it.Title]++
			continue
		}
		if len(d.items) < webhookDigestMaxItems {
			d.items = append(d.items, it)
			d.counts[it.Title] = 1
		}
	}
}

// flushDigests sends the digests whose window ended (those under min_count are dropped).
func (s *WebhookService) flushDigests() {
	now := s.now()
	for key, d := range s.digests {
		w, ok := s.lookup(key.webhookID)
		if !ok || !w.Enabled {
			delete(s.digests, key)
			continue
		}
		window := time.Duration(max(w.DigestMinutes, 1)) * time.Minute
		if now.Sub(d.started) < window {
			continue
		}
		delete(s.digests, key)
		if minCount := w.Filters[key.eventType].MinCount; minCount > 0 && d.count < minCount {
			continue
		}
		items := make([]WebhookItem, len(d.items))
		for i, it := range d.items {
			if n := d.counts[it.Title]; n > 1 {
				it.Title = fmt.Sprintf("%s ×%d", it.Title, n)
			}
			items[i] = it
		}
		s.enqueue(key.webhookID, WebhookEvent{Type: key.eventType, Count: d.count, Items: items, Path: d.path, At: now})
	}
}

func (s *WebhookService) queue(id uint) *webhookQueue {
	s.queuesMu.Lock()
	defer s.queuesMu.Unlock()
	q := s.queues[id]
	if q == nil {
		q = &webhookQueue{ch: make(chan WebhookEvent, s.cfg.QueueSize)}
		s.queues[id] = q
		s.lc.Go(fmt.Sprintf("webhook-queue-%d", id), func(done <-chan struct{}) { s.runQueue(id, q, done) })
	}
	return q
}

func (s *WebhookService) enqueue(id uint, ev WebhookEvent) {
	q := s.queue(id)
	select {
	case q.ch <- ev:
	default:
		s.logger.Warn("Webhook queue full, dropping a message", zap.Uint("webhook_id", id), zap.String("type", ev.Type))
	}
}

// queueLength returns how many messages wait for a webhook.
func (s *WebhookService) queueLength(id uint) int {
	s.queuesMu.Lock()
	defer s.queuesMu.Unlock()
	if q := s.queues[id]; q != nil {
		return len(q.ch)
	}
	return 0
}

func (s *WebhookService) runQueue(id uint, q *webhookQueue, done <-chan struct{}) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		select {
		case <-done:
			cancel()
		case <-ctx.Done():
		}
	}()
	for {
		select {
		case <-done:
			return
		case ev := <-q.ch:
			// The current webhook (it may have been edited, disabled or deleted meanwhile)
			w, ok := s.lookup(id)
			if !ok || !w.Enabled {
				continue
			}
			s.deliver(ctx, &w, q, ev)
		}
	}
}

// imageMode is the image mode a webhook gets ("off" when the server turned images off).
func (s *WebhookService) imageMode(w *data.Webhook) string {
	if w == nil || !s.cfg.IncludeImages || !ValidWebhookImageMode(w.ImageMode) {
		return WebhookImagesOff
	}
	return w.ImageMode
}

// buildMessage formats an event for a webhook and loads its images (attached files).
func (s *WebhookService) buildMessage(ctx context.Context, ev WebhookEvent, w *data.Webhook) (DiscordPayload, []webhookAttachment) {
	opts := webhookDiscordFormat{BaseURL: s.cfg.PublicBaseURL, ImageMode: s.imageMode(w)}
	var files []webhookAttachment
	if slots := webhookImageSlots(ev, opts.ImageMode); len(slots) > 0 {
		opts.Images, files = loadWebhookImages(ctx, s.images, slots, opts.ImageMode == WebhookImagesLarge, s.cfg.MaxImageBytes)
	}
	return formatDiscord(ev, w, opts), files
}

// sendMessage sends a message with its files; a message Discord refuses as too large
// (413) is sent again without them.
func (s *WebhookService) sendMessage(ctx context.Context, sender *discordSender, w *data.Webhook, payload DiscordPayload, files []webhookAttachment, rs *webhookRateState) (DiscordPayload, webhookDeliveryResult, error) {
	body, contentType, err := encodeDiscordMessage(payload, files)
	if err != nil {
		return payload, webhookDeliveryResult{}, err
	}
	res := sender.send(ctx, w.URL, body, contentType, rs)
	if res.HTTPStatus == http.StatusRequestEntityTooLarge && len(files) > 0 && ctx.Err() == nil {
		payload = withoutAttachedImages(payload)
		if body, contentType, err = encodeDiscordMessage(payload, nil); err != nil {
			return payload, res, err
		}
		attempts := res.Attempts
		res = sender.send(ctx, w.URL, body, contentType, rs)
		res.Attempts += attempts
	}
	return payload, res, nil
}

// withoutAttachedImages drops the images that point to attached files (external URLs stay).
func withoutAttachedImages(p DiscordPayload) DiscordPayload {
	attached := func(img *DiscordEmbedImage) bool { return img != nil && strings.HasPrefix(img.URL, "attachment://") }
	embeds := make([]DiscordEmbed, 0, len(p.Embeds))
	for i, e := range p.Embeds {
		if attached(e.Thumbnail) {
			e.Thumbnail = nil
		}
		if attached(e.Image) {
			if i > 0 {
				continue // an item embed only holds its image
			}
			e.Image = nil
		}
		embeds = append(embeds, e)
	}
	p.Embeds = embeds
	p.Attachments = nil
	return p
}

// deliver sends one message, logs it and updates the webhook's health.
func (s *WebhookService) deliver(ctx context.Context, w *data.Webhook, q *webhookQueue, ev WebhookEvent) {
	payload, files := s.buildMessage(ctx, ev, w)
	payload, res, err := s.sendMessage(ctx, s.sender, w, payload, files, &q.rate)
	if err != nil {
		s.logger.Error("Failed to encode a webhook message", zap.Uint("webhook_id", w.ID), zap.Error(err))
		return
	}
	if ctx.Err() != nil {
		return
	}
	s.logDelivery(w.ID, ev.Type, payload, res, false)
	at := s.now()
	failures, err := s.repo.RecordResult(context.Background(), w.ID, res.OK, at)
	if err != nil {
		s.logger.Warn("Failed to record the webhook result", zap.Uint("webhook_id", w.ID), zap.Error(err))
		return
	}
	if !res.OK {
		s.logger.Warn("Webhook delivery failed",
			zap.Uint("webhook_id", w.ID), zap.String("webhook", w.Name), zap.String("type", ev.Type),
			zap.Int("http_status", res.HTTPStatus), zap.String("error", res.Error))
	}
	if res.Gone && failures >= s.cfg.DisableAfter {
		reason := fmt.Sprintf("Turned off after %d deliveries answered %d by Discord: the webhook was deleted or its token changed. Paste a new URL and enable it again.", failures, res.HTTPStatus)
		if err := s.repo.Disable(context.Background(), w.ID, truncateRunes(reason, 255), at); err != nil {
			s.logger.Error("Failed to disable a gone webhook", zap.Uint("webhook_id", w.ID), zap.Error(err))
			return
		}
		s.logger.Warn("Webhook disabled: Discord says it no longer exists", zap.Uint("webhook_id", w.ID), zap.String("webhook", w.Name))
		s.audit.Record(AuditRecord{
			Action: AuditActionWebhookDisabled, ActorKind: data.AuditActorSystem,
			ResourceType: "webhook", ResourceID: fmt.Sprint(w.ID), ResourceLabel: w.Name,
			Details: map[string]any{"http_status": res.HTTPStatus, "consecutive_failures": failures},
		})
		_ = s.reload(context.Background())
	}
}

func (s *WebhookService) logDelivery(webhookID uint, eventType string, payload DiscordPayload, res webhookDeliveryResult, test bool) {
	title := ""
	if len(payload.Embeds) > 0 {
		title = payload.Embeds[0].Title
	}
	d := &data.WebhookDelivery{
		WebhookID:  webhookID,
		EventType:  eventType,
		Title:      truncateRunes(title, 255),
		Status:     data.WebhookDeliveryFailed,
		Attempts:   max(res.Attempts, 1),
		Error:      truncateRunes(res.Error, 500),
		DurationMS: int(res.Duration / time.Millisecond),
		Test:       test,
		CreatedAt:  s.now(),
	}
	if res.OK {
		d.Status = data.WebhookDeliverySuccess
	}
	if res.HTTPStatus > 0 {
		v := res.HTTPStatus
		d.HTTPStatus = &v
	}
	if err := s.repo.AddDelivery(context.Background(), d, s.cfg.DeliveryLogSize); err != nil {
		s.logger.Warn("Failed to log a webhook delivery", zap.Uint("webhook_id", webhookID), zap.Error(err))
	}
}

// ---------------------------------------------------------------------------------------
// Management (API)
// ---------------------------------------------------------------------------------------

// WebhookInput is a webhook as the admin edits it. URL "" on update keeps the current one.
type WebhookInput struct {
	Name          string                             `json:"name"`
	URL           string                             `json:"url"`
	Enabled       bool                               `json:"enabled"`
	Events        []string                           `json:"events"`
	Filters       map[string]data.WebhookEventFilter `json:"filters"`
	Mention       string                             `json:"mention"`
	Username      string                             `json:"username"`
	AvatarURL     string                             `json:"avatar_url"`
	DigestMinutes int                                `json:"digest_minutes"`
	// ImageMode: "off" (default), "thumbnail" or "large"
	ImageMode string `json:"image_mode"`
}

// WebhookView is a webhook as the API shows it: the URL masked, never in full.
type WebhookView struct {
	data.Webhook
	URLMasked   string `json:"url_masked"`
	QueueLength int    `json:"queue_length"`
}

func (s *WebhookService) view(w data.Webhook) WebhookView {
	if w.Events == nil {
		w.Events = data.WebhookEventList{}
	}
	if w.Filters == nil {
		w.Filters = data.WebhookFilters{}
	}
	return WebhookView{Webhook: w, URLMasked: MaskWebhookURL(w.URL), QueueLength: s.queueLength(w.ID)}
}

var webhookKeyPattern = regexp.MustCompile(`^[a-z0-9_.:\-*]{1,100}$`)

// validateInput checks and normalizes an input (url only when given).
func (s *WebhookService) validateInput(in *WebhookInput, requireURL bool) error {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len([]rune(in.Name)) > 100 {
		return apperrors.NewValidationError("name is required (100 characters at most)")
	}
	if requireURL || strings.TrimSpace(in.URL) != "" {
		u, err := ValidateDiscordWebhookURL(in.URL, s.cfg.AllowedHosts)
		if err != nil {
			return err
		}
		in.URL = u
	}
	seen := map[string]bool{}
	events := make([]string, 0, len(in.Events))
	for _, e := range in.Events {
		if _, ok := LookupWebhookEvent(e); !ok {
			return apperrors.NewValidationError(fmt.Sprintf("unknown event type %q", e))
		}
		if !seen[e] {
			seen[e] = true
			events = append(events, e)
		}
	}
	if len(events) == 0 {
		return apperrors.NewValidationError("pick at least one event")
	}
	in.Events = events
	filters := map[string]data.WebhookEventFilter{}
	for key, f := range in.Filters {
		typ, ok := LookupWebhookEvent(key)
		if !ok || !seen[key] {
			continue // filters of unselected types are dropped
		}
		if f.MinCount < 0 || f.MinCount > 1000000 {
			return apperrors.NewValidationError("min_count must be between 0 and 1000000")
		}
		if f.MinSeverity != "" && !ValidAuditSeverity(f.MinSeverity) {
			return apperrors.NewValidationError("min_severity must be info, notice, warning or critical")
		}
		if len(f.Actions) > 200 || len(f.Categories) > 50 || len(f.Types) > 50 {
			return apperrors.NewValidationError("too many filter values")
		}
		for _, list := range [][]string{f.Actions, f.Categories, f.Types} {
			for _, v := range list {
				if !webhookKeyPattern.MatchString(v) {
					return apperrors.NewValidationError(fmt.Sprintf("invalid filter value %q", v))
				}
			}
		}
		// keep only what the type supports
		clean := data.WebhookEventFilter{}
		if typ.supportsFilter(WebhookFilterOnlyFailures) {
			clean.OnlyFailures = f.OnlyFailures
		}
		if typ.supportsFilter(WebhookFilterMinCount) {
			clean.MinCount = f.MinCount
		}
		if typ.supportsFilter(WebhookFilterMinSeverity) {
			clean.MinSeverity = f.MinSeverity
		}
		if typ.supportsFilter(WebhookFilterActions) {
			clean.Actions = f.Actions
		}
		if typ.supportsFilter(WebhookFilterCategories) {
			clean.Categories = f.Categories
		}
		if typ.supportsFilter(WebhookFilterTypes) {
			clean.Types = f.Types
		}
		filters[key] = clean
	}
	if seen[WebhookEventAuditAction] {
		f := filters[WebhookEventAuditAction]
		if len(f.Actions) == 0 && len(f.Categories) == 0 && f.MinSeverity == "" {
			return apperrors.NewValidationError("audit log actions: pick actions, categories or a minimum severity")
		}
	}
	if seen[WebhookEventBusEvent] && len(filters[WebhookEventBusEvent].Types) == 0 {
		return apperrors.NewValidationError("live events: list the event types to send")
	}
	in.Filters = filters
	mention, err := NormalizeDiscordMention(in.Mention)
	if err != nil {
		return err
	}
	in.Mention = mention
	in.Username = strings.TrimSpace(in.Username)
	if len([]rune(in.Username)) > discordUsernameMax || strings.Contains(strings.ToLower(in.Username), "discord") {
		return apperrors.NewValidationError(`username: 80 characters at most, without "discord"`)
	}
	in.AvatarURL = strings.TrimSpace(in.AvatarURL)
	if in.AvatarURL != "" && (len(in.AvatarURL) > 500 || !strings.HasPrefix(in.AvatarURL, "https://")) {
		return apperrors.NewValidationError("avatar_url must be an https URL (500 characters at most)")
	}
	in.ImageMode = strings.TrimSpace(in.ImageMode)
	if in.ImageMode == "" {
		in.ImageMode = WebhookImagesOff
	}
	if !ValidWebhookImageMode(in.ImageMode) {
		return apperrors.NewValidationError("image_mode must be off, thumbnail or large")
	}
	if in.DigestMinutes == 0 {
		in.DigestMinutes = s.cfg.DefaultDigestMinutes
	}
	if in.DigestMinutes < 1 || in.DigestMinutes > 1440 {
		return apperrors.NewValidationError("digest_minutes must be between 1 and 1440")
	}
	return nil
}

func applyWebhookInput(w *data.Webhook, in WebhookInput) {
	w.Name = in.Name
	if in.URL != "" {
		w.URL = in.URL
	}
	w.Events = data.WebhookEventList(in.Events)
	w.Filters = data.WebhookFilters(in.Filters)
	w.Mention = in.Mention
	w.Username = in.Username
	w.AvatarURL = in.AvatarURL
	w.DigestMinutes = in.DigestMinutes
	w.ImageMode = in.ImageMode
	if in.Enabled && !w.Enabled {
		// Enabled again (after an automatic disable): a fresh start
		w.DisabledReason, w.DisabledAt, w.ConsecutiveFailures = "", nil, 0
	}
	w.Enabled = in.Enabled
}

// List returns every webhook (URLs masked).
func (s *WebhookService) List(ctx context.Context) ([]WebhookView, error) {
	list, err := s.repo.List(ctx)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to list the webhooks", err)
	}
	out := make([]WebhookView, 0, len(list))
	for _, w := range list {
		out = append(out, s.view(w))
	}
	return out, nil
}

func (s *WebhookService) get(ctx context.Context, id uint) (*data.Webhook, error) {
	w, err := s.repo.Get(ctx, id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, apperrors.NewNotFoundError("webhook", id)
	}
	if err != nil {
		return nil, apperrors.NewInternalError("failed to load the webhook", err)
	}
	return w, nil
}

// Get returns one webhook.
func (s *WebhookService) Get(ctx context.Context, id uint) (*WebhookView, error) {
	w, err := s.get(ctx, id)
	if err != nil {
		return nil, err
	}
	v := s.view(*w)
	return &v, nil
}

// Create adds a webhook (at most webhooks.max_webhooks).
func (s *WebhookService) Create(ctx context.Context, actorID uint, in WebhookInput) (*WebhookView, error) {
	if err := s.validateInput(&in, true); err != nil {
		return nil, err
	}
	n, err := s.repo.Count(ctx)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to count the webhooks", err)
	}
	if n >= int64(s.cfg.MaxWebhooks) {
		return nil, apperrors.NewValidationError(fmt.Sprintf("at most %d webhooks (webhooks.max_webhooks)", s.cfg.MaxWebhooks))
	}
	w := &data.Webhook{Kind: data.WebhookKindDiscord}
	applyWebhookInput(w, in)
	if actorID != 0 {
		w.CreatedBy = &actorID
	}
	if err := s.repo.Create(ctx, w); err != nil {
		return nil, apperrors.NewInternalError("failed to create the webhook", err)
	}
	s.afterChange(ctx)
	v := s.view(*w)
	return &v, nil
}

// Update replaces a webhook's settings (an empty URL keeps the current one).
func (s *WebhookService) Update(ctx context.Context, id uint, in WebhookInput) (*WebhookView, error) {
	w, err := s.get(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := s.validateInput(&in, false); err != nil {
		return nil, err
	}
	applyWebhookInput(w, in)
	if err := s.repo.Update(ctx, w); err != nil {
		return nil, apperrors.NewInternalError("failed to update the webhook", err)
	}
	s.afterChange(ctx)
	v := s.view(*w)
	return &v, nil
}

// Delete removes a webhook and its delivery log.
func (s *WebhookService) Delete(ctx context.Context, id uint) error {
	if err := s.repo.Delete(ctx, id); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return apperrors.NewNotFoundError("webhook", id)
		}
		return apperrors.NewInternalError("failed to delete the webhook", err)
	}
	s.afterChange(ctx)
	return nil
}

func (s *WebhookService) afterChange(ctx context.Context) {
	if err := s.reload(ctx); err != nil {
		s.logger.Warn("Failed to reload the webhooks", zap.Error(err))
	}
}

// Deliveries returns the last deliveries of a webhook.
func (s *WebhookService) Deliveries(ctx context.Context, id uint) ([]data.WebhookDelivery, error) {
	if _, err := s.get(ctx, id); err != nil {
		return nil, err
	}
	list, err := s.repo.ListDeliveries(ctx, id, s.cfg.DeliveryLogSize)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to list the deliveries", err)
	}
	if list == nil {
		list = []data.WebhookDelivery{}
	}
	return list, nil
}

// WebhookTestResult is the outcome of a test message.
type WebhookTestResult struct {
	OK         bool   `json:"ok"`
	HTTPStatus int    `json:"http_status,omitempty"`
	Error      string `json:"error,omitempty"`
	DurationMS int    `json:"duration_ms"`
}

// Test sends a test message right away (one try, a rate limit is waited) and logs it.
func (s *WebhookService) Test(ctx context.Context, id uint) (*WebhookTestResult, error) {
	w, err := s.get(ctx, id)
	if err != nil {
		return nil, err
	}
	labels := make([]string, 0, len(w.Events))
	for _, e := range w.Events {
		if t, ok := LookupWebhookEvent(e); ok {
			labels = append(labels, t.Label)
		}
	}
	ev := WebhookEvent{
		Type: "test", Severity: WebhookSeveritySuccess, Title: "Test message from GoonHub",
		Description: "This channel will receive: " + strings.Join(labels, ", "), At: s.now(),
	}
	// The image mode is shown with the newest scene's thumbnail
	if s.imageMode(w) != WebhookImagesOff && s.images != nil {
		if id, err := s.images.SampleScene(ctx); err == nil && id > 0 {
			ev.Image = sceneImage(fmt.Sprint(id))
		}
	}
	sendCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	payload, files := s.buildMessage(sendCtx, ev, w)
	sender := *s.sender
	sender.maxAttempts = 1
	payload, res, err := s.sendMessage(sendCtx, &sender, w, payload, files, &webhookRateState{})
	if err != nil {
		return nil, apperrors.NewInternalError("failed to encode the test message", err)
	}
	s.logDelivery(w.ID, "test", payload, res, true)
	return &WebhookTestResult{OK: res.OK, HTTPStatus: res.HTTPStatus, Error: res.Error, DurationMS: int(res.Duration / time.Millisecond)}, nil
}

// WebhookPreviewInput asks for the message of a sample event with a webhook's look.
type WebhookPreviewInput struct {
	EventType string `json:"event_type"`
	Mention   string `json:"mention"`
	Username  string `json:"username"`
	AvatarURL string `json:"avatar_url"`
	ImageMode string `json:"image_mode"`
}

// Preview returns the Discord message of a sample event of the type (the live preview of
// the editor uses the server's formatting).
func (s *WebhookService) Preview(in WebhookPreviewInput) (*DiscordPayload, error) {
	typ, ok := LookupWebhookEvent(in.EventType)
	if !ok {
		return nil, apperrors.NewValidationError(fmt.Sprintf("unknown event type %q", in.EventType))
	}
	mention, err := NormalizeDiscordMention(in.Mention)
	if err != nil {
		return nil, err
	}
	ev := typ.sample()
	ev.At = s.now()
	w := &data.Webhook{Mention: mention, Username: strings.TrimSpace(in.Username), AvatarURL: strings.TrimSpace(in.AvatarURL), ImageMode: in.ImageMode}
	// The sample's images are not loaded: their attachment names are shown as placeholders
	opts := webhookDiscordFormat{BaseURL: s.cfg.PublicBaseURL, ImageMode: s.imageMode(w)}
	for i, slot := range webhookImageSlots(ev, opts.ImageMode) {
		opts.Images = append(opts.Images, webhookEmbedImage{Item: slot.Item, URL: fmt.Sprintf("attachment://%s-%d.webp", slot.Image.Kind, i+1)})
	}
	payload := formatDiscord(ev, w, opts)
	return &payload, nil
}
