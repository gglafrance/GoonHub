package core

import (
	"context"
	"errors"
	"sort"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"goonhub/internal/apperrors"
	"goonhub/internal/changelog"
	"goonhub/internal/data"
	"goonhub/internal/mocks"

	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// fakeWhatsNewRepo is an in-memory WhatsNewRepository.
type fakeWhatsNewRepo struct {
	createdAt     map[uint]time.Time
	read          map[uint]map[string]bool
	announcements []data.Announcement
	usernames     map[uint]string
	nextID        uint
	now           time.Time
}

func newFakeWhatsNewRepo() *fakeWhatsNewRepo {
	return &fakeWhatsNewRepo{
		createdAt: map[uint]time.Time{},
		read:      map[uint]map[string]bool{},
		usernames: map[uint]string{},
		now:       time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC),
	}
}

func (f *fakeWhatsNewRepo) UserCreatedAt(_ context.Context, userID uint) (time.Time, error) {
	t, ok := f.createdAt[userID]
	if !ok {
		return time.Time{}, gorm.ErrRecordNotFound
	}
	return t, nil
}

func (f *fakeWhatsNewRepo) ReadKeys(_ context.Context, userID uint) ([]string, error) {
	out := []string{}
	for k := range f.read[userID] {
		out = append(out, k)
	}
	sort.Strings(out)
	return out, nil
}

func (f *fakeWhatsNewRepo) MarkRead(_ context.Context, userID uint, keys []string) error {
	if f.read[userID] == nil {
		f.read[userID] = map[string]bool{}
	}
	for _, k := range keys {
		f.read[userID][k] = true
	}
	return nil
}

func (f *fakeWhatsNewRepo) withAuthor(a data.Announcement) data.Announcement {
	if a.AuthorID != nil {
		a.AuthorName = f.usernames[*a.AuthorID]
	}
	return a
}

func (f *fakeWhatsNewRepo) ListAnnouncements(_ context.Context, limit int) ([]data.Announcement, error) {
	out := []data.Announcement{}
	for i := len(f.announcements) - 1; i >= 0 && len(out) < limit; i-- {
		out = append(out, f.withAuthor(f.announcements[i]))
	}
	return out, nil
}

func (f *fakeWhatsNewRepo) GetAnnouncement(_ context.Context, id uint) (*data.Announcement, error) {
	for _, a := range f.announcements {
		if a.ID == id {
			a = f.withAuthor(a)
			return &a, nil
		}
	}
	return nil, gorm.ErrRecordNotFound
}

func (f *fakeWhatsNewRepo) CreateAnnouncement(_ context.Context, a *data.Announcement) error {
	f.nextID++
	f.now = f.now.Add(time.Minute)
	a.ID, a.CreatedAt, a.UpdatedAt = f.nextID, f.now, f.now
	f.announcements = append(f.announcements, *a)
	return nil
}

func (f *fakeWhatsNewRepo) UpdateAnnouncement(_ context.Context, id uint, title, body string) error {
	for i := range f.announcements {
		if f.announcements[i].ID == id {
			f.announcements[i].Title, f.announcements[i].Body = title, body
			return nil
		}
	}
	return gorm.ErrRecordNotFound
}

func (f *fakeWhatsNewRepo) DeleteAnnouncement(_ context.Context, id uint) error {
	for i := range f.announcements {
		if f.announcements[i].ID == id {
			f.announcements = append(f.announcements[:i], f.announcements[i+1:]...)
			for _, read := range f.read {
				delete(read, data.AnnouncementKey(id))
			}
			return nil
		}
	}
	return gorm.ErrRecordNotFound
}

const testChangelogNew = `
id: new
date: 2026-12-01
title: New things
entries:
  - id: for-all
    title: For all
    description: Everyone sees it
  - id: admin-only
    title: Admin only
    description: Needs jobs:manage
    permissions: [jobs:manage]
`

const testChangelogOld = `
id: old
date: 2026-11-01
title: Old things
entries:
  - id: old-entry
    category: fixed
    title: Old
    description: Before
`

const testChangelogHistory = `
id: hist
date: 2026-11-30
title: History
history: true
entries:
  - id: hist-entry
    category: improved
    title: Written after the fact
    description: Never unread
`

func testChangelog(t *testing.T) *changelog.Changelog {
	t.Helper()
	cl, err := changelog.Parse(fstest.MapFS{
		"r/new.yaml":  {Data: []byte(testChangelogNew)},
		"r/old.yaml":  {Data: []byte(testChangelogOld)},
		"r/hist.yaml": {Data: []byte(testChangelogHistory)},
	}, "r")
	if err != nil {
		t.Fatalf("changelog: %v", err)
	}
	return cl
}

func newTestWhatsNew(t *testing.T) (*WhatsNewService, *fakeWhatsNewRepo, *mocks.MockUserSettingsRepository, *EventBus) {
	t.Helper()
	ctrl := gomock.NewController(t)
	settings := mocks.NewMockUserSettingsRepository(ctrl)
	settings.EXPECT().GetByUserID(gomock.Any()).Return(nil, gorm.ErrRecordNotFound).AnyTimes()
	repo := newFakeWhatsNewRepo()
	bus := NewEventBus(zap.NewNop())
	return NewWhatsNewService(repo, settings, testChangelog(t), bus, zap.NewNop()), repo, settings, bus
}

func entryIDs(view *WhatsNewView, unreadOnly bool) string {
	var ids []string
	for _, r := range view.Releases {
		for _, e := range r.Entries {
			if !unreadOnly || e.Unread {
				ids = append(ids, e.ID)
			}
		}
	}
	return strings.Join(ids, ",")
}

// An account created before a release sees its entries unread; entries of older releases and
// history releases never count; permission-gated entries are hidden from users without it.
func TestWhatsNew_UnreadRules(t *testing.T) {
	svc, repo, _, _ := newTestWhatsNew(t)
	ctx := context.Background()
	repo.createdAt[1] = time.Date(2026, 11, 15, 10, 0, 0, 0, time.UTC)
	user := NewUserAccess(1, "user", false, PermScenesView)

	view, err := svc.Get(ctx, user)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got := entryIDs(view, false); got != "for-all,hist-entry,old-entry" {
		t.Fatalf("visible entries: %s", got)
	}
	if got := entryIDs(view, true); got != "for-all" || view.Unread != 1 {
		t.Fatalf("unread: %s (%d)", got, view.Unread)
	}
	if !view.AutoOpen {
		t.Fatal("auto open is on without a settings row")
	}
	if view.Releases[0].ID != "new" || view.Releases[1].ID != "hist" || !view.Releases[1].History {
		t.Fatalf("releases: %+v", view.Releases)
	}

	admin := NewUserAccess(1, "admin", true)
	view, err = svc.Get(ctx, admin)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got := entryIDs(view, true); got != "for-all,admin-only" || view.Unread != 2 {
		t.Fatalf("superuser unread: %s (%d)", got, view.Unread)
	}
}

// A brand-new account never gets the entries released before (or on) its creation day.
func TestWhatsNew_NewAccountSeesNothingOld(t *testing.T) {
	svc, repo, _, _ := newTestWhatsNew(t)
	repo.createdAt[2] = time.Date(2026, 12, 1, 23, 30, 0, 0, time.UTC)
	status, err := svc.Status(context.Background(), NewUserAccess(2, "user", false))
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if status.Unread != 0 {
		t.Fatalf("expected nothing unread, got %d", status.Unread)
	}
}

func TestWhatsNew_UnknownUser(t *testing.T) {
	svc, _, _, _ := newTestWhatsNew(t)
	if _, err := svc.Get(context.Background(), NewUserAccess(9, "user", false)); !apperrors.IsUnauthorized(err) {
		t.Fatalf("expected unauthorized, got %v", err)
	}
	if _, err := svc.Get(context.Background(), nil); !apperrors.IsUnauthorized(err) {
		t.Fatalf("expected unauthorized without access, got %v", err)
	}
}

func TestWhatsNew_AutoOpenSetting(t *testing.T) {
	ctrl := gomock.NewController(t)
	settings := mocks.NewMockUserSettingsRepository(ctrl)
	settings.EXPECT().GetByUserID(uint(1)).Return(&data.UserSettings{WhatsNewAutoOpen: false}, nil)
	repo := newFakeWhatsNewRepo()
	repo.createdAt[1] = time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC)
	svc := NewWhatsNewService(repo, settings, testChangelog(t), NewEventBus(zap.NewNop()), zap.NewNop())
	status, err := svc.Status(context.Background(), NewUserAccess(1, "user", false))
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if status.AutoOpen || status.Unread != 1 {
		t.Fatalf("unexpected status: %+v", status)
	}
}

// Marking read stores only the unread keys the user may see, tells the user's other tabs, and
// lowers the count; all marks everything.
func TestWhatsNew_MarkRead(t *testing.T) {
	svc, repo, _, bus := newTestWhatsNew(t)
	ctx := context.Background()
	repo.createdAt[1] = time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC)
	repo.usernames[5] = "boss"
	author := uint(5)
	if err := repo.CreateAnnouncement(ctx, &data.Announcement{Title: "Hello", AuthorID: &author}); err != nil {
		t.Fatal(err)
	}
	user := NewUserAccess(1, "user", false)
	subID, events := bus.SubscribeUser(1)
	defer bus.Unsubscribe(subID)

	status, err := svc.MarkRead(ctx, user, []string{"for-all", "admin-only", "old-entry", "nope"}, false)
	if err != nil {
		t.Fatalf("mark: %v", err)
	}
	if status.Unread != 1 {
		t.Fatalf("expected the announcement left unread, got %d", status.Unread)
	}
	keys, _ := repo.ReadKeys(ctx, 1)
	if strings.Join(keys, ",") != "for-all" {
		t.Fatalf("stored keys: %v", keys)
	}
	select {
	case e := <-events:
		if e.Type != WhatsNewReadEvent || e.Data.(map[string]any)["unread"] != 1 {
			t.Fatalf("unexpected event: %+v", e)
		}
	case <-time.After(time.Second):
		t.Fatal("no personal event")
	}

	status, err = svc.MarkRead(ctx, user, nil, true)
	if err != nil {
		t.Fatalf("mark all: %v", err)
	}
	if status.Unread != 0 {
		t.Fatalf("expected nothing unread, got %d", status.Unread)
	}
	keys, _ = repo.ReadKeys(ctx, 1)
	if strings.Join(keys, ",") != "announcement:1,for-all" {
		t.Fatalf("stored keys: %v", keys)
	}

	// Nothing left: no write, no event
	if _, err := svc.MarkRead(ctx, user, nil, true); err != nil {
		t.Fatalf("mark all again: %v", err)
	}
	<-events
	select {
	case e := <-events:
		t.Fatalf("unexpected event: %+v", e)
	default:
	}
}

func TestWhatsNew_MarkReadValidation(t *testing.T) {
	svc, repo, _, _ := newTestWhatsNew(t)
	repo.createdAt[1] = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	user := NewUserAccess(1, "user", false)
	if _, err := svc.MarkRead(context.Background(), user, nil, false); !apperrors.IsValidation(err) {
		t.Fatalf("empty: %v", err)
	}
	many := make([]string, MaxWhatsNewReadKeys+1)
	for i := range many {
		many[i] = "k"
	}
	if _, err := svc.MarkRead(context.Background(), user, many, false); !apperrors.IsValidation(err) {
		t.Fatalf("too many: %v", err)
	}
}

func TestWhatsNew_AnnouncementLifecycle(t *testing.T) {
	svc, repo, _, bus := newTestWhatsNew(t)
	ctx := context.Background()
	repo.createdAt[1] = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	repo.createdAt[2] = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	repo.usernames[1] = "writer"
	writer := NewUserAccess(1, "editor", false, PermAnnouncementsPublish)
	other := NewUserAccess(3, "editor", false, PermAnnouncementsPublish)
	manager := NewUserAccess(4, "mod", false, PermAnnouncementsManage)
	reader := NewUserAccess(2, "user", false)
	subID, events := bus.Subscribe()
	defer bus.Unsubscribe(subID)

	if _, err := svc.CreateAnnouncement(ctx, reader, AnnouncementInput{Title: "x"}); !apperrors.IsForbidden(err) {
		t.Fatalf("create without permission: %v", err)
	}
	a, err := svc.CreateAnnouncement(ctx, writer, AnnouncementInput{Title: "  Maintenance  ", Body: "Down **tonight**\r\nfor an hour"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if a.Title != "Maintenance" || a.Body != "Down **tonight**\nfor an hour" || a.Author != "writer" || !a.CanEdit || a.Key != "announcement:1" {
		t.Fatalf("created: %+v", a)
	}
	if e := <-events; e.Type != AnnouncementsChangedEvent {
		t.Fatalf("event: %+v", e)
	}

	// Unread for the others, read for its author
	view, _ := svc.Get(ctx, reader)
	if len(view.Announcements) != 1 || !view.Announcements[0].Unread || view.Announcements[0].CanEdit {
		t.Fatalf("reader view: %+v", view.Announcements)
	}
	view, _ = svc.Get(ctx, writer)
	if view.Announcements[0].Unread {
		t.Fatal("the author has read their announcement")
	}

	// Someone else's: refused with publish only, allowed with manage
	if _, err := svc.UpdateAnnouncement(ctx, other, a.ID, AnnouncementInput{Title: "Mine now"}); !apperrors.IsForbidden(err) {
		t.Fatalf("update someone else's: %v", err)
	}
	if err := svc.DeleteAnnouncement(ctx, other, a.ID); !apperrors.IsForbidden(err) {
		t.Fatalf("delete someone else's: %v", err)
	}
	updated, err := svc.UpdateAnnouncement(ctx, manager, a.ID, AnnouncementInput{Title: "Maintenance moved", Body: ""})
	if err != nil || updated.Title != "Maintenance moved" || !updated.CanEdit {
		t.Fatalf("update with manage: %+v, %v", updated, err)
	}
	<-events
	if _, err := svc.UpdateAnnouncement(ctx, manager, 99, AnnouncementInput{Title: "x"}); !apperrors.IsNotFound(err) {
		t.Fatalf("update unknown: %v", err)
	}

	list, err := svc.ListAnnouncements(ctx, other)
	if err != nil || len(list) != 1 || list[0].CanEdit {
		t.Fatalf("list for another publisher: %+v, %v", list, err)
	}

	if err := svc.DeleteAnnouncement(ctx, writer, a.ID); err != nil {
		t.Fatalf("delete own: %v", err)
	}
	<-events
	view, _ = svc.Get(ctx, reader)
	if len(view.Announcements) != 0 {
		t.Fatalf("deleted announcement still listed: %+v", view.Announcements)
	}
}

// Announcements published before the account was created are not unread.
func TestWhatsNew_AnnouncementOlderThanAccount(t *testing.T) {
	svc, repo, _, _ := newTestWhatsNew(t)
	ctx := context.Background()
	repo.createdAt[1] = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	if _, err := svc.CreateAnnouncement(ctx, NewUserAccess(1, "admin", true), AnnouncementInput{Title: "Old news"}); err != nil {
		t.Fatal(err)
	}
	repo.createdAt[2] = repo.now.Add(time.Hour)
	view, err := svc.Get(ctx, NewUserAccess(2, "user", false))
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Announcements) != 1 || view.Announcements[0].Unread {
		t.Fatalf("announcement older than the account: %+v", view.Announcements)
	}
}

func TestNormalizeAnnouncement(t *testing.T) {
	tests := []struct {
		name  string
		in    AnnouncementInput
		field string
	}{
		{"empty title", AnnouncementInput{Title: "   "}, "title"},
		{"long title", AnnouncementInput{Title: strings.Repeat("a", MaxAnnouncementTitleLength+1)}, "title"},
		{"newline in title", AnnouncementInput{Title: "a\nb"}, "title"},
		{"long body", AnnouncementInput{Title: "t", Body: strings.Repeat("b", MaxAnnouncementBodyLength+1)}, "body"},
		{"control in body", AnnouncementInput{Title: "t", Body: "a\x07b"}, "body"},
		{"bidi override in body", AnnouncementInput{Title: "t", Body: "a\u202eb"}, "body"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := normalizeAnnouncement(tt.in)
			var verr *apperrors.ValidationError
			if !errors.As(err, &verr) || verr.Field != tt.field {
				t.Fatalf("got %v, want a validation error on %s", err, tt.field)
			}
		})
	}
	title, body, err := normalizeAnnouncement(AnnouncementInput{Title: "Café", Body: "<script>x</script>\n\n- item\tok"})
	if err != nil || title != "Café" || body != "<script>x</script>\n\n- item\tok" {
		t.Fatalf("valid input: %q %q %v", title, body, err)
	}
}

// Every permission named by the embedded changelog exists in the catalog (a typo would hide an
// entry from everyone but the superusers).
func TestEmbeddedChangelogPermissionsExist(t *testing.T) {
	cl, err := changelog.Load()
	if err != nil {
		t.Fatalf("changelog: %v", err)
	}
	known := map[string]bool{}
	for _, p := range PermissionCatalog {
		known[p.Name] = true
	}
	for _, p := range cl.Permissions() {
		if !known[p] {
			t.Errorf("changelog permission %q is not in the catalog", p)
		}
	}
}
