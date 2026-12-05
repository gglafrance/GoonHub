package core

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"goonhub/internal/apperrors"
	"goonhub/internal/config"
	"goonhub/internal/data"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// fakeWebhookRepo is an in-memory webhook repository.
type fakeWebhookRepo struct {
	mu         sync.Mutex
	hooks      map[uint]*data.Webhook
	nextID     uint
	deliveries []data.WebhookDelivery
}

func newFakeWebhookRepo(hooks ...data.Webhook) *fakeWebhookRepo {
	r := &fakeWebhookRepo{hooks: map[uint]*data.Webhook{}}
	for i := range hooks {
		h := hooks[i]
		r.hooks[h.ID] = &h
		if h.ID > r.nextID {
			r.nextID = h.ID
		}
	}
	return r
}

func (r *fakeWebhookRepo) List(context.Context) ([]data.Webhook, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []data.Webhook
	for id := uint(1); id <= r.nextID; id++ {
		if h, ok := r.hooks[id]; ok {
			out = append(out, *h)
		}
	}
	return out, nil
}

func (r *fakeWebhookRepo) Get(_ context.Context, id uint) (*data.Webhook, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if h, ok := r.hooks[id]; ok {
		c := *h
		return &c, nil
	}
	return nil, gorm.ErrRecordNotFound
}

func (r *fakeWebhookRepo) Count(context.Context) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return int64(len(r.hooks)), nil
}

func (r *fakeWebhookRepo) Create(_ context.Context, w *data.Webhook) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.nextID++
	w.ID = r.nextID
	c := *w
	r.hooks[w.ID] = &c
	return nil
}

func (r *fakeWebhookRepo) Update(_ context.Context, w *data.Webhook) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.hooks[w.ID]; !ok {
		return gorm.ErrRecordNotFound
	}
	c := *w
	r.hooks[w.ID] = &c
	return nil
}

func (r *fakeWebhookRepo) Delete(_ context.Context, id uint) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.hooks[id]; !ok {
		return gorm.ErrRecordNotFound
	}
	delete(r.hooks, id)
	return nil
}

func (r *fakeWebhookRepo) RecordResult(_ context.Context, id uint, success bool, at time.Time) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	h := r.hooks[id]
	if h == nil {
		return 0, nil
	}
	if success {
		h.ConsecutiveFailures = 0
		h.LastSuccessAt = &at
	} else {
		h.ConsecutiveFailures++
		h.LastFailureAt = &at
	}
	return h.ConsecutiveFailures, nil
}

func (r *fakeWebhookRepo) Disable(_ context.Context, id uint, reason string, at time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if h := r.hooks[id]; h != nil {
		h.Enabled, h.DisabledReason, h.DisabledAt = false, reason, &at
	}
	return nil
}

func (r *fakeWebhookRepo) AddDelivery(_ context.Context, d *data.WebhookDelivery, _ int) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.deliveries = append(r.deliveries, *d)
	return nil
}

func (r *fakeWebhookRepo) ListDeliveries(_ context.Context, id uint, _ int) ([]data.WebhookDelivery, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []data.WebhookDelivery
	for _, d := range r.deliveries {
		if d.WebhookID == id {
			out = append(out, d)
		}
	}
	return out, nil
}

func (r *fakeWebhookRepo) hook(id uint) data.Webhook {
	r.mu.Lock()
	defer r.mu.Unlock()
	return *r.hooks[id]
}

func (r *fakeWebhookRepo) deliveryCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.deliveries)
}

func testWebhookConfig() config.WebhooksConfig {
	return config.WebhooksConfig{
		Enabled: true, MaxWebhooks: 3, QueueSize: 10, MaxAttempts: 2, InitialBackoff: time.Millisecond,
		MaxBackoff: 10 * time.Millisecond, RequestTimeout: 2 * time.Second, DisableAfter: 2, DeliveryLogSize: 10,
		DefaultDigestMinutes: 10, MonitorInterval: time.Hour, LowDiskPercent: 5,
	}
}

func validURL() string {
	return "https://discord.com/api/webhooks/123456789012/" + testWebhookToken
}

func TestWebhookCatalogConsistent(t *testing.T) {
	cats := map[string]bool{}
	for _, c := range WebhookEventCategories {
		cats[c.Key] = true
	}
	known := map[string]bool{
		WebhookFilterOnlyFailures: true, WebhookFilterMinCount: true, WebhookFilterMinSeverity: true,
		WebhookFilterActions: true, WebhookFilterCategories: true, WebhookFilterTypes: true,
	}
	seen := map[string]bool{}
	for _, typ := range webhookEventList {
		if seen[typ.Key] || !cats[typ.Category] || typ.Label == "" || typ.sample == nil || webhookSeverityRank(typ.Severity) == 0 {
			t.Errorf("bad catalog entry %+v", typ)
		}
		seen[typ.Key] = true
		if typ.Digest && typ.digestTitle == nil {
			t.Errorf("%s: digest without title", typ.Key)
		}
		for _, f := range typ.Filters {
			if !known[f] {
				t.Errorf("%s: unknown filter %s", typ.Key, f)
			}
		}
		if s := typ.sample(); s.Type != typ.Key {
			t.Errorf("%s: sample of type %s", typ.Key, s.Type)
		}
	}
	for action, typ := range webhookAuditSources {
		if _, ok := LookupAuditAction(action); !ok {
			t.Errorf("audit source %s is not an audit action", action)
		}
		if !seen[typ] {
			t.Errorf("audit source %s maps to unknown %s", action, typ)
		}
	}
	for _, typ := range webhookBusSources {
		if !seen[typ] {
			t.Errorf("bus source maps to unknown %s", typ)
		}
	}
}

func TestWebhookPreviewEveryType(t *testing.T) {
	cfg := testWebhookConfig()
	cfg.PublicBaseURL = "https://hub.example"
	s := NewWebhookService(newFakeWebhookRepo(), cfg, nil, nil, zap.NewNop())
	for _, typ := range WebhookEventTypes() {
		p, err := s.Preview(WebhookPreviewInput{EventType: typ.Key, Mention: "role:123456789012", Username: "Hub"})
		if err != nil {
			t.Fatalf("%s: %v", typ.Key, err)
		}
		if len(p.Embeds) != 1 || p.Embeds[0].Title == "" || p.Content != "<@&123456789012>" || p.Username != "Hub" {
			t.Fatalf("%s preview %+v", typ.Key, p)
		}
	}
	if _, err := s.Preview(WebhookPreviewInput{EventType: "nope"}); !apperrors.IsValidation(err) {
		t.Fatalf("unknown type: %v", err)
	}
	if _, err := s.Preview(WebhookPreviewInput{EventType: WebhookEventScanStarted, Mention: "@admins"}); !apperrors.IsValidation(err) {
		t.Fatalf("bad mention: %v", err)
	}
}

func TestWebhookValidateInput(t *testing.T) {
	s := NewWebhookService(newFakeWebhookRepo(), testWebhookConfig(), nil, nil, zap.NewNop())
	base := func() WebhookInput {
		return WebhookInput{Name: " Admins ", URL: validURL(), Enabled: true, Events: []string{WebhookEventScanFinished, WebhookEventScanFinished}}
	}
	in := base()
	in.Filters = map[string]data.WebhookEventFilter{
		WebhookEventScanFinished: {OnlyFailures: true, MinCount: 5, Actions: []string{"x"}},
		WebhookEventLockout:      {MinCount: 2},
	}
	in.Mention = "user:123456789012"
	if err := s.validateInput(&in, true); err != nil {
		t.Fatal(err)
	}
	if in.Name != "Admins" || len(in.Events) != 1 || in.DigestMinutes != 10 || in.Mention != "<@123456789012>" {
		t.Fatalf("normalized %+v", in)
	}
	f := in.Filters[WebhookEventScanFinished]
	if !f.OnlyFailures || f.MinCount != 0 || f.Actions != nil {
		t.Fatalf("unsupported filter fields kept: %+v", f)
	}
	if _, ok := in.Filters[WebhookEventLockout]; ok {
		t.Fatal("filter of an unselected type kept")
	}

	cases := map[string]func(*WebhookInput){
		"no name":          func(i *WebhookInput) { i.Name = "" },
		"bad url":          func(i *WebhookInput) { i.URL = "https://example.com/hook" },
		"no events":        func(i *WebhookInput) { i.Events = nil },
		"unknown event":    func(i *WebhookInput) { i.Events = []string{"nope"} },
		"audit unfiltered": func(i *WebhookInput) { i.Events = []string{WebhookEventAuditAction} },
		"bus untyped":      func(i *WebhookInput) { i.Events = []string{WebhookEventBusEvent} },
		"discord username": func(i *WebhookInput) { i.Username = "My Discord bot" },
		"http avatar":      func(i *WebhookInput) { i.AvatarURL = "http://x/a.png" },
		"digest window":    func(i *WebhookInput) { i.DigestMinutes = 2000 },
		"bad mention":      func(i *WebhookInput) { i.Mention = "everyone" },
		"bad filter value": func(i *WebhookInput) {
			i.Events = []string{WebhookEventAuditAction}
			i.Filters = map[string]data.WebhookEventFilter{WebhookEventAuditAction: {Actions: []string{"DROP TABLE"}}}
		},
	}
	for name, mutate := range cases {
		in := base()
		mutate(&in)
		if err := s.validateInput(&in, true); !apperrors.IsValidation(err) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// update without URL keeps the stored one
	in = base()
	in.URL = ""
	if err := s.validateInput(&in, false); err != nil {
		t.Fatalf("update without url: %v", err)
	}
}

func TestWebhookCRUDMasksAndReEnables(t *testing.T) {
	repo := newFakeWebhookRepo()
	s := NewWebhookService(repo, testWebhookConfig(), nil, nil, zap.NewNop())
	ctx := context.Background()
	v, err := s.Create(ctx, 4, WebhookInput{Name: "a", URL: validURL(), Enabled: true, Events: []string{WebhookEventLockout}})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(v)
	if strings.Contains(string(raw), testWebhookToken[:20]) || !strings.Contains(string(raw), "url_masked") {
		t.Fatalf("view leaks the URL: %s", raw)
	}
	if v.CreatedBy == nil || *v.CreatedBy != 4 {
		t.Fatalf("created_by %v", v.CreatedBy)
	}

	// auto-disabled, then enabled again: the warning is cleared, the URL kept
	now := time.Now()
	_ = repo.Disable(ctx, v.ID, "gone", now)
	if _, err := s.Update(ctx, v.ID, WebhookInput{Name: "b", Enabled: true, Events: []string{WebhookEventLockout}}); err != nil {
		t.Fatal(err)
	}
	h := repo.hook(v.ID)
	if !h.Enabled || h.DisabledReason != "" || h.DisabledAt != nil || h.URL != validURL() || h.Name != "b" {
		t.Fatalf("after re-enable %+v", h)
	}

	for i := 0; i < 2; i++ {
		if _, err := s.Create(ctx, 4, WebhookInput{Name: "x", URL: validURL(), Events: []string{WebhookEventLockout}}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Create(ctx, 4, WebhookInput{Name: "x", URL: validURL(), Events: []string{WebhookEventLockout}}); !apperrors.IsValidation(err) {
		t.Fatalf("max webhooks: %v", err)
	}
	if err := s.Delete(ctx, 99); !apperrors.IsNotFound(err) {
		t.Fatalf("delete unknown: %v", err)
	}
}

func TestWebhookEventPasses(t *testing.T) {
	scan, _ := LookupWebhookEvent(WebhookEventScanFinished)
	audit, _ := LookupWebhookEvent(WebhookEventAuditAction)
	bus, _ := LookupWebhookEvent(WebhookEventBusEvent)
	purge, _ := LookupWebhookEvent(WebhookEventTrashPurged)
	cases := []struct {
		name string
		typ  *WebhookEventType
		f    data.WebhookEventFilter
		ev   WebhookEvent
		want bool
	}{
		{"no filter", scan, data.WebhookEventFilter{}, WebhookEvent{}, true},
		{"only failures, ok scan", scan, data.WebhookEventFilter{OnlyFailures: true}, WebhookEvent{}, false},
		{"only failures, failed scan", scan, data.WebhookEventFilter{OnlyFailures: true}, WebhookEvent{Failed: true}, true},
		{"audit action picked", audit, data.WebhookEventFilter{Actions: []string{"tag.merge"}}, WebhookEvent{Action: "tag.merge", Category: "tag"}, true},
		{"audit category picked", audit, data.WebhookEventFilter{Categories: []string{"trash"}}, WebhookEvent{Action: "trash.empty", Category: "trash"}, true},
		{"audit not picked", audit, data.WebhookEventFilter{Actions: []string{"tag.merge"}}, WebhookEvent{Action: "tag.create", Category: "tag"}, false},
		{"audit nothing picked", audit, data.WebhookEventFilter{}, WebhookEvent{Action: "tag.create"}, false},
		{"audit min severity", audit, data.WebhookEventFilter{MinSeverity: "warning"}, WebhookEvent{Action: "x", Severity: "critical"}, true},
		{"audit under severity", audit, data.WebhookEventFilter{MinSeverity: "warning"}, WebhookEvent{Action: "x", Severity: "notice"}, false},
		{"audit category and severity", audit, data.WebhookEventFilter{Categories: []string{"trash"}, MinSeverity: "critical"}, WebhookEvent{Category: "trash", Severity: "warning"}, false},
		{"bus prefix", bus, data.WebhookEventFilter{Types: []string{"scan:*"}}, WebhookEvent{BusType: "scan:progress"}, true},
		{"bus exact miss", bus, data.WebhookEventFilter{Types: []string{"scene:trashed"}}, WebhookEvent{BusType: "scene:restored"}, false},
		{"min count reached", purge, data.WebhookEventFilter{MinCount: 5}, WebhookEvent{Count: 5}, true},
		{"min count missed", purge, data.WebhookEventFilter{MinCount: 5}, WebhookEvent{Count: 4}, false},
	}
	for _, c := range cases {
		if got := webhookEventPasses(c.typ, c.f, c.ev); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func TestWebhookDigestGathersAndFlushes(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	repo := newFakeWebhookRepo(
		data.Webhook{ID: 1, Enabled: true, Events: data.WebhookEventList{WebhookEventScenesAdded}, DigestMinutes: 10},
		data.Webhook{ID: 2, Enabled: true, Events: data.WebhookEventList{WebhookEventScenesAdded}, DigestMinutes: 10,
			Filters: data.WebhookFilters{WebhookEventScenesAdded: {MinCount: 5}}},
		data.Webhook{ID: 3, Enabled: true, Events: data.WebhookEventList{WebhookEventLockout}, DigestMinutes: 10},
	)
	s := NewWebhookService(repo, testWebhookConfig(), nil, nil, zap.NewNop())
	s.now = func() time.Time { return now }
	if err := s.reload(context.Background()); err != nil {
		t.Fatal(err)
	}
	// queues are inspected, not run
	for _, id := range []uint{1, 2, 3} {
		s.queues[id] = &webhookQueue{ch: make(chan WebhookEvent, 10)}
	}
	for i, title := range []string{"A", "B", "A"} {
		s.dispatch(WebhookEvent{Type: WebhookEventScenesAdded, Count: 1, Items: []WebhookItem{{Title: title, Path: "/watch/" + title}}, At: now.Add(time.Duration(i) * time.Second)})
	}
	if len(s.digests) != 2 {
		t.Fatalf("digests %d (webhook 3 does not listen to new scenes)", len(s.digests))
	}
	s.flushDigests()
	if len(s.queues[1].ch) != 0 {
		t.Fatal("digest sent before its window")
	}
	now = now.Add(10 * time.Minute)
	s.flushDigests()
	if len(s.digests) != 0 {
		t.Fatalf("digests left %d", len(s.digests))
	}
	if len(s.queues[2].ch) != 0 {
		t.Fatal("digest under min_count sent")
	}
	ev := <-s.queues[1].ch
	if ev.Count != 3 || len(ev.Items) != 2 || ev.Items[0].Title != "A ×2" || ev.Items[1].Title != "B" {
		t.Fatalf("digest %+v", ev)
	}
	if p := formatDiscord(ev, nil, webhookDiscordFormat{}); p.Embeds[0].Title != "3 new scenes" {
		t.Fatalf("digest title %q", p.Embeds[0].Title)
	}
}

func TestWebhookEventsFromAudit(t *testing.T) {
	status := 403
	entries := []struct {
		entry data.AuditEntry
		want  string
		check func(WebhookEvent) bool
	}{
		{data.AuditEntry{Action: AuditActionTrashAutoPurge, Status: "success", Details: data.AuditDetails{"deleted": 3, "size_bytes": int64(3 << 30), "retention_days": 7, "titles": []any{"x"}}},
			WebhookEventTrashPurged, func(e WebhookEvent) bool {
				return e.Count == 3 && strings.Contains(e.Title, "3 scenes") && e.Fields[1].Value == "3.0 GB"
			}},
		{data.AuditEntry{Action: AuditActionLoginFailed, Status: "failure", ActorUsername: "bob", IP: "203.0.113.7"},
			WebhookEventLoginFailed, func(e WebhookEvent) bool { return e.Items[0].Title == "bob from 203.0.113.7" }},
		{data.AuditEntry{Action: AuditActionLockout, Status: "failure", ActorUsername: "bob"},
			WebhookEventLockout, func(e WebhookEvent) bool { return strings.Contains(e.Title, "bob") }},
		{data.AuditEntry{Action: "user.create", Status: "success", ActorUsername: "admin", Details: data.AuditDetails{"username": "alice", "role": "user"}},
			WebhookEventUserCreated, func(e WebhookEvent) bool { return e.Title == "New user: alice" && e.Path == "/u/alice" }},
		{data.AuditEntry{Action: "together.lobby_create", Status: "success", ActorUsername: "alice", Details: data.AuditDetails{"visibility": "public", "name": "Friday"}},
			WebhookEventPublicLobby, func(e WebhookEvent) bool { return e.Title == "alice opened a public lobby: Friday" }},
		{data.AuditEntry{Action: "scene.upload", Status: "success", ActorUsername: "alice"},
			WebhookEventScenesAdded, func(e WebhookEvent) bool { return e.Items[0].Title == "Uploaded by alice" }},
	}
	for _, c := range entries {
		evs := webhookEventsFromAudit(c.entry)
		if len(evs) != 2 || evs[0].Type != c.want || !c.check(evs[0]) {
			t.Errorf("%s: %+v", c.entry.Action, evs)
		}
		if evs[len(evs)-1].Type != WebhookEventAuditAction {
			t.Errorf("%s: no audit.action event", c.entry.Action)
		}
	}
	// private lobby and failed creation: only audit.action
	for _, e := range []data.AuditEntry{
		{Action: "together.lobby_create", Status: "success", Details: data.AuditDetails{"visibility": "private"}},
		{Action: "user.create", Status: "failure", HTTPStatus: &status},
	} {
		evs := webhookEventsFromAudit(e)
		if len(evs) != 1 || evs[0].Type != WebhookEventAuditAction || (e.Status == "failure" && (!evs[0].Failed || !strings.Contains(evs[0].Fields[1].Value, "403"))) {
			t.Errorf("%s: %+v", e.Action, evs)
		}
	}
}

func TestWebhookEventsFromBus(t *testing.T) {
	evs := webhookEventsFromBus(SceneEvent{Type: "scan:scene_added", Data: map[string]any{"scene_id": uint(7), "title": "New one", "scene_path": "/media/x.mp4"}}, false)
	if len(evs) != 1 || evs[0].Items[0].Path != "/watch/7" || evs[0].Items[0].Title != "New one" {
		t.Fatalf("scene added %+v", evs)
	}
	end := time.Now()
	evs = webhookEventsFromBus(SceneEvent{Type: "scan:failed", Data: &data.ScanHistory{VideosAdded: 2, StartedAt: end.Add(-time.Minute), CompletedAt: &end}}, false)
	if len(evs) != 1 || !evs[0].Failed || evs[0].Severity != WebhookSeverityWarning || evs[0].Title != "Library scan failed" {
		t.Fatalf("scan failed %+v", evs)
	}
	evs = webhookEventsFromBus(SceneEvent{Type: "scene:failed", SceneID: 3, Data: map[string]any{"phase": "sprites", "error": "/media/secret/path"}}, true)
	if len(evs) != 2 || evs[0].Items[0].Title != "sprites" || evs[1].Type != WebhookEventBusEvent {
		t.Fatalf("job failed %+v", evs)
	}
	bus := evs[1]
	if bus.BusType != "scene:failed" || bus.Path != "/watch/3" {
		t.Fatalf("bus event %+v", bus)
	}
	// generic event: secret-looking keys left out
	g := webhookBusEvent(SceneEvent{Type: "x:y", Data: map[string]any{"token": "s3cret", "count": 2.0, "nested": map[string]any{"a": 1}}})
	for _, f := range g.Fields {
		if f.Name == "token" || f.Name == "nested" {
			t.Fatalf("field %s kept", f.Name)
		}
	}
	// personal events never become bus events
	if evs := webhookEventsFromBus(SceneEvent{Type: "chat:message", UserID: 2}, true); len(evs) != 0 {
		t.Fatalf("targeted event forwarded: %+v", evs)
	}
}

// End to end: an audit entry reaches a Discord webhook (httptest), is logged, and a webhook
// answered 404 repeatedly is turned off with an audit entry.
func TestWebhookDeliveryAndAutoDisable(t *testing.T) {
	var mu sync.Mutex
	var bodies []string
	status := http.StatusNoContent
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		bodies = append(bodies, string(b))
		st := status
		mu.Unlock()
		w.WriteHeader(st)
	}))
	defer srv.Close()

	repo := newFakeWebhookRepo(data.Webhook{ID: 1, Name: "admins", URL: srv.URL, Enabled: true, DigestMinutes: 10,
		Events: data.WebhookEventList{WebhookEventLockout}, Mention: "@here"})
	auditRepo := &fakeAuditRepo{}
	audit := NewAuditService(auditRepo, testAuditConfig(), nil, zap.NewNop())
	s := NewWebhookService(repo, testWebhookConfig(), nil, audit, zap.NewNop())
	s.Start()
	defer s.Stop(2 * time.Second)

	waitFor := func(cond func() bool) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for !cond() {
			if time.Now().After(deadline) {
				t.Fatal("timed out")
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	lockout := data.AuditEntry{Action: AuditActionLockout, Status: "failure", ActorUsername: "bob"}
	s.onAuditEntry(lockout)
	waitFor(func() bool { return repo.deliveryCount() == 1 })
	mu.Lock()
	body := bodies[0]
	mu.Unlock()
	if !strings.Contains(body, "Account bob locked") || !strings.Contains(body, `"content":"@here"`) {
		t.Fatalf("message %s", body)
	}
	if d := repo.deliveries[0]; d.Status != data.WebhookDeliverySuccess || d.EventType != WebhookEventLockout {
		t.Fatalf("delivery %+v", d)
	}

	mu.Lock()
	status = http.StatusNotFound
	mu.Unlock()
	s.onAuditEntry(lockout)
	s.onAuditEntry(lockout)
	// the audit entry is recorded right after the disable
	waitFor(func() bool { return len(audit.queue) > 0 })
	if h := repo.hook(1); !strings.Contains(h.DisabledReason, "404") || h.ConsecutiveFailures != 2 {
		t.Fatalf("disabled webhook %+v", h)
	}
	select {
	case e := <-audit.queue:
		if e.Action != AuditActionWebhookDisabled || e.ResourceID != "1" {
			t.Fatalf("audit entry %+v", e)
		}
	default:
		t.Fatal("auto-disable not recorded in the audit log")
	}
	// disabled: further events are not sent
	before := repo.deliveryCount()
	s.onAuditEntry(lockout)
	time.Sleep(100 * time.Millisecond)
	if repo.deliveryCount() != before {
		t.Fatal("a disabled webhook received a message")
	}
}

func TestWebhookTestMessage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(b), "Test message from GoonHub") || !strings.Contains(string(b), "Account locked") {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	repo := newFakeWebhookRepo(data.Webhook{ID: 1, URL: srv.URL, Events: data.WebhookEventList{WebhookEventLockout}})
	s := NewWebhookService(repo, testWebhookConfig(), nil, nil, zap.NewNop())
	res, err := s.Test(context.Background(), 1)
	if err != nil || !res.OK {
		t.Fatalf("test %+v, %v", res, err)
	}
	if repo.deliveryCount() != 1 || !repo.deliveries[0].Test {
		t.Fatalf("test delivery not logged: %+v", repo.deliveries)
	}
	if _, err := s.Test(context.Background(), 9); !apperrors.IsNotFound(err) {
		t.Fatalf("unknown webhook: %v", err)
	}
}

func TestWebhookMonitors(t *testing.T) {
	s := NewWebhookService(newFakeWebhookRepo(), testWebhookConfig(), nil, nil, zap.NewNop())
	s.started.Store(true)
	statuses := []WebhookWorkerStatus{{ID: 1, Name: "gpu", Status: "online"}, {ID: 2, Name: "cpu", Status: "offline"}}
	s.SetWorkerLister(func() ([]WebhookWorkerStatus, error) { return statuses, nil })
	s.checkWorkers(true)
	if len(s.ingest) != 0 {
		t.Fatal("initial state reported")
	}
	statuses = []WebhookWorkerStatus{{ID: 1, Name: "gpu", Status: "offline"}, {ID: 2, Name: "cpu", Status: "online"}, {ID: 3, Name: "new", Status: "online"}}
	s.checkWorkers(false)
	got := map[string]string{}
	for len(s.ingest) > 0 {
		ev := <-s.ingest
		got[ev.Type] = ev.Title
	}
	if !strings.Contains(got[WebhookEventWorkerOffline], "gpu") || !strings.Contains(got[WebhookEventWorkerOnline], "cpu") || len(got) != 2 {
		t.Fatalf("worker events %v", got)
	}
}

func TestFormatWebhookBytes(t *testing.T) {
	cases := map[int64]string{0: "0 B", 1023: "1023 B", 1536: "1.5 KB", 3 << 30: "3.0 GB"}
	for in, want := range cases {
		if got := formatWebhookBytes(in); got != want {
			t.Errorf("%d: %s, want %s", in, got, want)
		}
	}
}
