package core

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"goonhub/internal/config"
	"goonhub/internal/data"
	"goonhub/internal/lifecycle"

	"go.uber.org/zap"
)

// AuditRecord is what a caller records (docs/AUDIT_LOG.md). Only Action is required: the
// category, severity and summary default to the action catalog. An entry without ActorID
// is a system entry unless ActorKind says otherwise.
type AuditRecord struct {
	ActorID       *uint
	ActorUsername string
	ActorKind     string
	Action        string
	Category      string
	Severity      string
	Failed        bool
	ResourceType  string
	ResourceID    string
	ResourceLabel string
	Summary       string
	Details       map[string]any
	HTTPMethod    string
	HTTPRoute     string
	HTTPStatus    int
	IP            string
	UserAgent     string
	RequestID     string
	At            time.Time
}

// AuditRecorder records audit entries without blocking. *AuditService implements it (a nil
// *AuditService records nothing), so services take this interface and work without it.
type AuditRecorder interface {
	Record(r AuditRecord)
}

// AuditEntrySubscriber receives each entry once it is stored (with its ID). It is called
// from the writer goroutine: it must not block (queue the work).
type AuditEntrySubscriber func(entry data.AuditEntry)

// AuditService records the audit log through a buffered asynchronous writer (Record never
// blocks a request), serves it, exports it and purges it after the retention.
type AuditService struct {
	repo     data.AuditRepository
	cfg      config.AuditConfig
	logger   *zap.Logger
	eventBus *EventBus

	queue   chan data.AuditEntry
	dropped atomic.Int64
	started atomic.Bool
	stopped atomic.Bool
	lc      *lifecycle.Manager
	subID   string

	subMu       sync.RWMutex
	subscribers []AuditEntrySubscriber

	now func() time.Time
}

// NewAuditService creates the service; Start runs the writer, the purge and the event
// listener.
func NewAuditService(repo data.AuditRepository, cfg config.AuditConfig, eventBus *EventBus, logger *zap.Logger) *AuditService {
	if cfg.QueueSize <= 0 {
		cfg.QueueSize = 4096
	}
	if cfg.BatchSize <= 0 {
		cfg.BatchSize = 200
	}
	if cfg.FlushInterval <= 0 {
		cfg.FlushInterval = time.Second
	}
	if cfg.PurgeInterval <= 0 {
		cfg.PurgeInterval = 6 * time.Hour
	}
	if cfg.PurgeBatchSize <= 0 {
		cfg.PurgeBatchSize = 5000
	}
	if cfg.ExportMaxRows <= 0 {
		cfg.ExportMaxRows = 100000
	}
	logger = logger.With(zap.String("component", "audit"))
	return &AuditService{
		repo:     repo,
		cfg:      cfg,
		logger:   logger,
		eventBus: eventBus,
		queue:    make(chan data.AuditEntry, cfg.QueueSize),
		lc:       lifecycle.NewManager(logger),
		now:      time.Now,
	}
}

// Config returns the audit configuration.
func (s *AuditService) Config() config.AuditConfig {
	if s == nil {
		return config.AuditConfig{}
	}
	return s.cfg
}

// Subscribe adds a subscriber of the stored entries (e.g. the Discord webhooks).
func (s *AuditService) Subscribe(fn AuditEntrySubscriber) {
	if s == nil || fn == nil {
		return
	}
	s.subMu.Lock()
	s.subscribers = append(s.subscribers, fn)
	s.subMu.Unlock()
}

// truncateRunes cuts s to at most max bytes on a rune boundary.
func truncateRunes(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return truncateAuditString(s, max-3)
}

// buildEntry turns a record into a row: catalog defaults, sanitized details, column sizes.
func (s *AuditService) buildEntry(r AuditRecord) data.AuditEntry {
	action, known := LookupAuditAction(r.Action)
	category := r.Category
	if category == "" {
		category = auditCategoryOf(r.Action)
	}
	severity := r.Severity
	if !ValidAuditSeverity(severity) {
		severity = sevInfo
		if known {
			severity = action.Severity
		}
	}
	summary := r.Summary
	if summary == "" && known {
		summary = action.Label
	}
	kind := r.ActorKind
	if kind == "" {
		kind = data.AuditActorSystem
		if r.ActorID != nil {
			kind = data.AuditActorUser
		}
	}
	status := data.AuditStatusSuccess
	if r.Failed {
		status = data.AuditStatusFailure
	}
	at := r.At
	if at.IsZero() {
		at = s.now()
	}
	var httpStatus *int
	if r.HTTPStatus > 0 {
		v := r.HTTPStatus
		httpStatus = &v
	}
	return data.AuditEntry{
		CreatedAt:     at,
		ActorUserID:   r.ActorID,
		ActorUsername: truncateRunes(r.ActorUsername, 100),
		ActorKind:     kind,
		Action:        truncateRunes(r.Action, 100),
		Category:      truncateRunes(category, 50),
		Severity:      severity,
		Status:        status,
		ResourceType:  truncateRunes(r.ResourceType, 50),
		ResourceID:    truncateRunes(r.ResourceID, 100),
		ResourceLabel: truncateRunes(r.ResourceLabel, 255),
		Summary:       truncateRunes(summary, 500),
		Details:       data.AuditDetails(SanitizeAuditDetails(r.Details)),
		HTTPMethod:    truncateRunes(r.HTTPMethod, 10),
		HTTPRoute:     truncateRunes(r.HTTPRoute, 255),
		HTTPStatus:    httpStatus,
		IP:            truncateRunes(r.IP, 64),
		UserAgent:     truncateRunes(r.UserAgent, 512),
		RequestID:     truncateRunes(r.RequestID, 64),
	}
}

// Record queues an entry. It never blocks: when the queue is full the entry is dropped and
// counted (a warning entry tells how many were lost). Safe on a nil service, before Start
// (queued) and after Stop (dropped).
func (s *AuditService) Record(r AuditRecord) {
	if s == nil || !s.cfg.Enabled || r.Action == "" || s.stopped.Load() {
		return
	}
	entry := s.buildEntry(r)
	select {
	case s.queue <- entry:
	default:
		if s.dropped.Add(1) == 1 {
			s.logger.Warn("Audit queue full, dropping entries", zap.String("action", r.Action))
		}
	}
}

// RecordSystem records an entry of the system (a background worker).
func (s *AuditService) RecordSystem(action, resourceType, resourceID, label string, details map[string]any) {
	s.Record(AuditRecord{
		Action: action, ActorKind: data.AuditActorSystem,
		ResourceType: resourceType, ResourceID: resourceID, ResourceLabel: label, Details: details,
	})
}

// Start runs the writer, the retention purge and the scan listener, and records the start.
func (s *AuditService) Start() {
	if s == nil || !s.started.CompareAndSwap(false, true) {
		return
	}
	s.lc.Go("audit-writer", s.runWriter)
	if s.cfg.RetentionDays > 0 {
		s.lc.Go("audit-purge", s.runPurge)
	}
	if s.eventBus != nil {
		id, ch := s.eventBus.Subscribe()
		s.subID = id
		s.lc.Go("audit-events", func(done <-chan struct{}) { s.runEvents(done, ch) })
	}
	s.RecordSystem(AuditActionSystemStarted, "", "", "", map[string]any{"version": AppVersion()})
}

// Stop stops recording, writes what is queued and waits for the writer (bounded).
func (s *AuditService) Stop(timeout time.Duration) {
	if s == nil || !s.started.Load() || !s.stopped.CompareAndSwap(false, true) {
		return
	}
	if s.eventBus != nil && s.subID != "" {
		s.eventBus.Unsubscribe(s.subID)
	}
	if err := s.lc.Shutdown(timeout); err != nil {
		s.logger.Warn("Audit writer did not stop in time", zap.Error(err))
	}
}

func (s *AuditService) runWriter(done <-chan struct{}) {
	ticker := time.NewTicker(s.cfg.FlushInterval)
	defer ticker.Stop()
	batch := make([]data.AuditEntry, 0, s.cfg.BatchSize)
	flush := func() {
		if n := s.dropped.Swap(0); n > 0 {
			batch = append(batch, s.buildEntry(AuditRecord{
				Action: auditActionDropped, ActorKind: data.AuditActorSystem,
				Details: map[string]any{"dropped": n},
			}))
		}
		if len(batch) == 0 {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		err := s.repo.InsertBatch(ctx, batch)
		cancel()
		if err != nil {
			s.logger.Error("Failed to write audit entries", zap.Int("count", len(batch)), zap.Error(err))
		} else {
			s.notify(batch)
		}
		batch = make([]data.AuditEntry, 0, s.cfg.BatchSize)
	}
	for {
		select {
		case e := <-s.queue:
			batch = append(batch, e)
			if len(batch) >= s.cfg.BatchSize {
				flush()
			}
		case <-ticker.C:
			flush()
		case <-done:
			for {
				select {
				case e := <-s.queue:
					batch = append(batch, e)
					if len(batch) >= s.cfg.BatchSize {
						flush()
					}
					continue
				default:
				}
				break
			}
			flush()
			return
		}
	}
}

func (s *AuditService) notify(entries []data.AuditEntry) {
	s.subMu.RLock()
	subs := append([]AuditEntrySubscriber(nil), s.subscribers...)
	s.subMu.RUnlock()
	if len(subs) == 0 {
		return
	}
	for _, e := range entries {
		for _, fn := range subs {
			func() {
				defer func() {
					if r := recover(); r != nil {
						s.logger.Error("Audit subscriber panicked", zap.Any("panic", r))
					}
				}()
				fn(e)
			}()
		}
	}
}

// PurgeExpired deletes the entries older than the retention and returns how many.
func (s *AuditService) PurgeExpired(ctx context.Context) (int64, error) {
	if s.cfg.RetentionDays <= 0 {
		return 0, nil
	}
	cutoff := s.now().AddDate(0, 0, -s.cfg.RetentionDays)
	n, err := s.repo.PurgeBefore(ctx, cutoff, s.cfg.PurgeBatchSize)
	if err != nil {
		return n, err
	}
	if n > 0 {
		s.logger.Info("Purged expired audit entries", zap.Int64("deleted", n), zap.Int("retention_days", s.cfg.RetentionDays))
		s.RecordSystem(AuditActionAuditPurge, "", "", "", map[string]any{"deleted": n, "retention_days": s.cfg.RetentionDays})
	}
	return n, nil
}

func (s *AuditService) runPurge(done <-chan struct{}) {
	// First run shortly after the start, then every purge_interval
	timer := time.NewTimer(time.Minute)
	defer timer.Stop()
	for {
		select {
		case <-done:
			return
		case <-timer.C:
			ctx, cancel := context.WithCancel(context.Background())
			go func() {
				select {
				case <-done:
					cancel()
				case <-ctx.Done():
				}
			}()
			if _, err := s.PurgeExpired(ctx); err != nil && ctx.Err() == nil {
				s.logger.Error("Audit retention purge failed", zap.Error(err))
			}
			cancel()
			timer.Reset(s.cfg.PurgeInterval)
		}
	}
}

// runEvents turns the scan lifecycle events into system entries (scans also run from the
// trigger scheduler, outside any request).
func (s *AuditService) runEvents(done <-chan struct{}, ch <-chan SceneEvent) {
	for {
		select {
		case <-done:
			return
		case ev, ok := <-ch:
			if !ok {
				return
			}
			s.handleEvent(ev)
		}
	}
}

func (s *AuditService) handleEvent(ev SceneEvent) {
	switch ev.Type {
	case "scan:started":
		if scan, ok := ev.Data.(*data.ScanHistory); ok && scan != nil {
			s.RecordSystem(AuditActionScanStarted, "scan", strconv.FormatUint(uint64(scan.ID), 10), "", nil)
		}
	case "scan:completed", "scan:failed", "scan:cancelled":
		scan, ok := ev.Data.(*data.ScanHistory)
		if !ok || scan == nil {
			return
		}
		status := strings.TrimPrefix(ev.Type, "scan:")
		details := map[string]any{
			"status":         status,
			"files_found":    scan.FilesFound,
			"videos_added":   scan.VideosAdded,
			"videos_removed": scan.VideosRemoved,
			"videos_moved":   scan.VideosMoved,
			"copies_found":   scan.CopiesFound,
			"errors":         scan.Errors,
		}
		if scan.CompletedAt != nil {
			details["duration_seconds"] = int(scan.CompletedAt.Sub(scan.StartedAt).Seconds())
		}
		rec := AuditRecord{
			Action: AuditActionScanFinished, ActorKind: data.AuditActorSystem,
			ResourceType: "scan", ResourceID: strconv.FormatUint(uint64(scan.ID), 10),
			Details: details, Failed: status == "failed",
		}
		if status == "failed" {
			rec.Severity = sevWarning
		}
		s.Record(rec)
	}
}

// List returns a page of the log (newest first) and the total.
func (s *AuditService) List(ctx context.Context, filter data.AuditFilter, page, limit int) ([]data.AuditEntry, int64, error) {
	return s.repo.List(ctx, filter, page, limit)
}

// Get returns one entry.
func (s *AuditService) Get(ctx context.Context, id uint64) (*data.AuditEntry, error) {
	return s.repo.Get(ctx, id)
}

// Actors lists the users present in the log.
func (s *AuditService) Actors(ctx context.Context) ([]data.AuditActorOption, error) {
	return s.repo.Actors(ctx)
}

// AuditResourceKey identifies a resource of an entry.
type AuditResourceKey struct {
	Type string
	ID   string
}

// ResourceRefs resolves the resources that still exist (current name and app page).
func (s *AuditService) ResourceRefs(ctx context.Context, keys []AuditResourceKey) map[AuditResourceKey]data.AuditResourceRef {
	byType := map[string][]string{}
	seen := map[AuditResourceKey]bool{}
	for _, k := range keys {
		if k.Type == "" || k.ID == "" || seen[k] {
			continue
		}
		seen[k] = true
		byType[k.Type] = append(byType[k.Type], k.ID)
	}
	out := map[AuditResourceKey]data.AuditResourceRef{}
	for typ, ids := range byType {
		refs, err := s.repo.ResourceRefs(ctx, typ, ids)
		if err != nil {
			s.logger.Warn("Failed to resolve audit resources", zap.String("type", typ), zap.Error(err))
			continue
		}
		for id, ref := range refs {
			out[AuditResourceKey{typ, id}] = ref
		}
	}
	return out
}

// Labels returns the current names of resources (the label snapshot taken before an
// action). Bounded by a short timeout: a slow lookup gives no label rather than a slow
// request.
func (s *AuditService) Labels(resourceType string, ids []string) map[string]string {
	if s == nil || resourceType == "" || len(ids) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	refs, err := s.repo.ResourceRefs(ctx, resourceType, ids)
	if err != nil {
		s.logger.Debug("Audit label lookup failed", zap.String("type", resourceType), zap.Error(err))
		return nil
	}
	out := make(map[string]string, len(refs))
	for id, ref := range refs {
		out[id] = ref.Label
	}
	return out
}

// auditCSVHeader is the first row of an export.
var auditCSVHeader = []string{
	"id", "created_at", "actor_user_id", "actor_username", "actor_kind", "action", "category",
	"severity", "status", "resource_type", "resource_id", "resource_label", "summary",
	"http_method", "http_route", "http_status", "ip", "user_agent", "request_id", "details",
}

// csvSafe neutralizes spreadsheet formulas (a cell starting with = + - @ or a control
// character is prefixed with a quote).
func csvSafe(s string) string {
	if s == "" {
		return s
	}
	switch s[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + s
	}
	return s
}

// ExportCSV writes the matching entries (newest first, at most export_max_rows) as CSV and
// returns how many rows were written.
func (s *AuditService) ExportCSV(ctx context.Context, filter data.AuditFilter, w io.Writer) (int, error) {
	cw := csv.NewWriter(w)
	if err := cw.Write(auditCSVHeader); err != nil {
		return 0, err
	}
	rows := 0
	err := s.repo.Iterate(ctx, filter, 1000, s.cfg.ExportMaxRows, func(entries []data.AuditEntry) error {
		for _, e := range entries {
			actorID, httpStatus := "", ""
			if e.ActorUserID != nil {
				actorID = strconv.FormatUint(uint64(*e.ActorUserID), 10)
			}
			if e.HTTPStatus != nil {
				httpStatus = strconv.Itoa(*e.HTTPStatus)
			}
			details, err := json.Marshal(e.Details)
			if err != nil {
				details = []byte("{}")
			}
			rec := []string{
				strconv.FormatUint(e.ID, 10), e.CreatedAt.UTC().Format(time.RFC3339), actorID,
				csvSafe(e.ActorUsername), e.ActorKind, e.Action, e.Category, e.Severity, e.Status,
				e.ResourceType, csvSafe(e.ResourceID), csvSafe(e.ResourceLabel), csvSafe(e.Summary),
				e.HTTPMethod, e.HTTPRoute, httpStatus, e.IP, csvSafe(e.UserAgent), e.RequestID,
				string(details),
			}
			if err := cw.Write(rec); err != nil {
				return err
			}
			rows++
		}
		cw.Flush()
		return cw.Error()
	})
	cw.Flush()
	if err == nil {
		err = cw.Error()
	}
	if err != nil {
		return rows, fmt.Errorf("failed to export the audit log: %w", err)
	}
	return rows, nil
}
