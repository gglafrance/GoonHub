package core

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"goonhub/internal/apperrors"
	"goonhub/internal/changelog"
	"goonhub/internal/data"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// What's new (docs/WHATS_NEW.md): the changelog embedded in the binary, the announcements of
// the users holding announcements:publish, and what each user has read.
const (
	// WhatsNewReadEvent tells the other tabs and devices of a user that their unread count
	// changed (personal, data {unread})
	WhatsNewReadEvent = "settings:whats_new"
	// AnnouncementsChangedEvent tells every client that an announcement was published, edited
	// or deleted (broadcast, no data: the clients read GET /whats-new/status)
	AnnouncementsChangedEvent = "whats_new:announcements"

	MaxAnnouncementTitleLength = 120
	MaxAnnouncementBodyLength  = 5000
	// WhatsNewAnnouncementLimit is the number of announcements shown in the window and page
	WhatsNewAnnouncementLimit = 50
	// AnnouncementManageLimit is the number of announcements listed in Settings
	AnnouncementManageLimit = 200
	// MaxWhatsNewReadKeys caps the keys of one POST /whats-new/read
	MaxWhatsNewReadKeys = 200
)

// WhatsNewEntryView is a changelog entry as a user sees it.
type WhatsNewEntryView struct {
	ID          string `json:"id"`
	Category    string `json:"category"`
	Title       string `json:"title"`
	Icon        string `json:"icon,omitempty"`
	Description string `json:"description"`
	Link        string `json:"link,omitempty"`
	LinkLabel   string `json:"link_label,omitempty"`
	Unread      bool   `json:"unread"`
}

// WhatsNewReleaseView is a release with the entries the user may see.
type WhatsNewReleaseView struct {
	ID      string              `json:"id"`
	Date    string              `json:"date"`
	Title   string              `json:"title"`
	History bool                `json:"history"`
	Entries []WhatsNewEntryView `json:"entries"`
}

// AnnouncementView is an announcement as a user sees it.
type AnnouncementView struct {
	ID        uint      `json:"id"`
	Key       string    `json:"key"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	Author    string    `json:"author"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Unread    bool      `json:"unread"`
	// CanEdit: the user may edit and delete it (own with announcements:publish, any with
	// announcements:manage)
	CanEdit bool `json:"can_edit"`
}

// WhatsNewStatus is what the header needs: the unread count and whether the window opens on
// its own.
type WhatsNewStatus struct {
	Unread   int  `json:"unread"`
	AutoOpen bool `json:"auto_open"`
}

// WhatsNewView is the whole What's new content of a user, newest first.
type WhatsNewView struct {
	WhatsNewStatus
	Releases      []WhatsNewReleaseView `json:"releases"`
	Announcements []AnnouncementView    `json:"announcements"`
}

// AnnouncementInput is the editable part of an announcement.
type AnnouncementInput struct {
	Title string
	Body  string
}

// WhatsNewService serves the What's new window, its read state and the announcements.
type WhatsNewService struct {
	repo         data.WhatsNewRepository
	settingsRepo data.UserSettingsRepository
	changelog    *changelog.Changelog
	eventBus     *EventBus
	logger       *zap.Logger
	now          func() time.Time
}

func NewWhatsNewService(repo data.WhatsNewRepository, settingsRepo data.UserSettingsRepository, cl *changelog.Changelog, eventBus *EventBus, logger *zap.Logger) *WhatsNewService {
	if cl == nil {
		cl = &changelog.Changelog{}
	}
	return &WhatsNewService{repo: repo, settingsRepo: settingsRepo, changelog: cl, eventBus: eventBus, logger: logger, now: time.Now}
}

// Get returns the releases and announcements the user may see, with what is unread. An item
// is unread when it is newer than the account (an entry: its release date after the day the
// account was created; an announcement: published after), its release is not a history
// release, and the user has not read it.
func (s *WhatsNewService) Get(ctx context.Context, access *UserAccess) (*WhatsNewView, error) {
	if access == nil {
		return nil, apperrors.NewUnauthorizedError("not authenticated")
	}
	createdAt, err := s.repo.UserCreatedAt(ctx, access.UserID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperrors.NewUnauthorizedError("unknown user")
		}
		return nil, apperrors.NewInternalError("failed to read the account", err)
	}
	keys, err := s.repo.ReadKeys(ctx, access.UserID)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the read state", err)
	}
	read := make(map[string]bool, len(keys))
	for _, k := range keys {
		read[k] = true
	}
	announcements, err := s.repo.ListAnnouncements(ctx, WhatsNewAnnouncementLimit)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to list the announcements", err)
	}

	view := &WhatsNewView{Releases: []WhatsNewReleaseView{}, Announcements: []AnnouncementView{}}
	view.AutoOpen = s.autoOpen(access.UserID)
	accountDay := dayOf(createdAt)
	for _, r := range s.changelog.Releases {
		rv := WhatsNewReleaseView{ID: r.ID, Date: r.Date, Title: r.Title, History: r.History, Entries: []WhatsNewEntryView{}}
		fresh := !r.History && r.Day().After(accountDay)
		for _, e := range r.Entries {
			if !e.Visible(access.Has) {
				continue
			}
			ev := WhatsNewEntryView{
				ID: e.ID, Category: e.Category, Title: e.Title, Icon: e.Icon, Description: e.Description,
				Link: e.Link, LinkLabel: e.LinkLabel,
				Unread: fresh && !read[e.ID],
			}
			if ev.Unread {
				view.Unread++
			}
			rv.Entries = append(rv.Entries, ev)
		}
		if len(rv.Entries) > 0 {
			view.Releases = append(view.Releases, rv)
		}
	}
	for _, a := range announcements {
		av := s.announcementView(a, access)
		av.Unread = a.CreatedAt.After(createdAt) && !read[av.Key]
		if av.Unread {
			view.Unread++
		}
		view.Announcements = append(view.Announcements, av)
	}
	return view, nil
}

// Status returns the unread count of the user and whether the window opens on its own.
func (s *WhatsNewService) Status(ctx context.Context, access *UserAccess) (*WhatsNewStatus, error) {
	view, err := s.Get(ctx, access)
	if err != nil {
		return nil, err
	}
	return &view.WhatsNewStatus, nil
}

// MarkRead records the given items as read (all: every unread item). Only unread items are
// stored: unknown keys, items the user may not see and items already read are ignored. The
// other tabs and devices of the user are told the new unread count.
func (s *WhatsNewService) MarkRead(ctx context.Context, access *UserAccess, keys []string, all bool) (*WhatsNewStatus, error) {
	if access == nil {
		return nil, apperrors.NewUnauthorizedError("not authenticated")
	}
	if !all && len(keys) == 0 {
		return nil, apperrors.NewValidationError("keys or all is required")
	}
	if len(keys) > MaxWhatsNewReadKeys {
		return nil, apperrors.NewValidationError("too many keys")
	}
	view, err := s.Get(ctx, access)
	if err != nil {
		return nil, err
	}
	unread := unreadKeys(view)
	wanted := make(map[string]bool, len(keys))
	for _, k := range keys {
		wanted[k] = true
	}
	var mark []string
	for _, k := range unread {
		if all || wanted[k] {
			mark = append(mark, k)
		}
	}
	if len(mark) == 0 {
		return &view.WhatsNewStatus, nil
	}
	if err := s.repo.MarkRead(ctx, access.UserID, mark); err != nil {
		return nil, apperrors.NewInternalError("failed to mark items read", err)
	}
	status := view.WhatsNewStatus
	status.Unread -= len(mark)
	s.eventBus.PublishToUser(access.UserID, SceneEvent{Type: WhatsNewReadEvent, Data: map[string]any{"unread": status.Unread}})
	return &status, nil
}

// unreadKeys returns the keys of the unread items of a view.
func unreadKeys(view *WhatsNewView) []string {
	var out []string
	for _, r := range view.Releases {
		for _, e := range r.Entries {
			if e.Unread {
				out = append(out, e.ID)
			}
		}
	}
	for _, a := range view.Announcements {
		if a.Unread {
			out = append(out, a.Key)
		}
	}
	return out
}

// ListAnnouncements returns the announcements for Settings (newest first), with what the
// user may edit.
func (s *WhatsNewService) ListAnnouncements(ctx context.Context, access *UserAccess) ([]AnnouncementView, error) {
	if access == nil {
		return nil, apperrors.NewUnauthorizedError("not authenticated")
	}
	list, err := s.repo.ListAnnouncements(ctx, AnnouncementManageLimit)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to list the announcements", err)
	}
	out := make([]AnnouncementView, 0, len(list))
	for _, a := range list {
		out = append(out, s.announcementView(a, access))
	}
	return out, nil
}

// CreateAnnouncement publishes an announcement (announcements:publish). It is read for its
// author; every other user sees it as unread.
func (s *WhatsNewService) CreateAnnouncement(ctx context.Context, access *UserAccess, in AnnouncementInput) (*AnnouncementView, error) {
	if access == nil {
		return nil, apperrors.NewUnauthorizedError("not authenticated")
	}
	if !access.Has(PermAnnouncementsPublish) {
		return nil, apperrors.NewForbiddenError("publishing announcements needs announcements:publish")
	}
	title, body, err := normalizeAnnouncement(in)
	if err != nil {
		return nil, err
	}
	author := access.UserID
	a := &data.Announcement{Title: title, Body: body, AuthorID: &author}
	if err := s.repo.CreateAnnouncement(ctx, a); err != nil {
		return nil, apperrors.NewInternalError("failed to create the announcement", err)
	}
	if err := s.repo.MarkRead(ctx, access.UserID, []string{data.AnnouncementKey(a.ID)}); err != nil {
		s.logger.Warn("failed to mark an announcement read for its author", zap.Uint("announcement_id", a.ID), zap.Error(err))
	}
	s.announcementsChanged()
	created, err := s.repo.GetAnnouncement(ctx, a.ID)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the announcement", err)
	}
	view := s.announcementView(*created, access)
	return &view, nil
}

// UpdateAnnouncement changes the title and body of an announcement (own with
// announcements:publish, any with announcements:manage). It does not become unread again.
func (s *WhatsNewService) UpdateAnnouncement(ctx context.Context, access *UserAccess, id uint, in AnnouncementInput) (*AnnouncementView, error) {
	if _, err := s.editableAnnouncement(ctx, access, id); err != nil {
		return nil, err
	}
	title, body, err := normalizeAnnouncement(in)
	if err != nil {
		return nil, err
	}
	if err := s.repo.UpdateAnnouncement(ctx, id, title, body); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperrors.NewNotFoundError("announcement", id)
		}
		return nil, apperrors.NewInternalError("failed to update the announcement", err)
	}
	s.announcementsChanged()
	updated, err := s.repo.GetAnnouncement(ctx, id)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the announcement", err)
	}
	view := s.announcementView(*updated, access)
	return &view, nil
}

// DeleteAnnouncement removes an announcement and its read state (same rights as editing).
func (s *WhatsNewService) DeleteAnnouncement(ctx context.Context, access *UserAccess, id uint) error {
	if _, err := s.editableAnnouncement(ctx, access, id); err != nil {
		return err
	}
	if err := s.repo.DeleteAnnouncement(ctx, id); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return apperrors.NewNotFoundError("announcement", id)
		}
		return apperrors.NewInternalError("failed to delete the announcement", err)
	}
	s.announcementsChanged()
	return nil
}

// editableAnnouncement returns the announcement if the user may edit it: 404 when it does
// not exist, 403 when it is someone else's and the user lacks announcements:manage.
func (s *WhatsNewService) editableAnnouncement(ctx context.Context, access *UserAccess, id uint) (*data.Announcement, error) {
	if access == nil {
		return nil, apperrors.NewUnauthorizedError("not authenticated")
	}
	a, err := s.repo.GetAnnouncement(ctx, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperrors.NewNotFoundError("announcement", id)
		}
		return nil, apperrors.NewInternalError("failed to read the announcement", err)
	}
	if !canEditAnnouncement(*a, access) {
		return nil, apperrors.NewForbiddenError("only the author (announcements:publish) or announcements:manage may change this announcement")
	}
	return a, nil
}

func canEditAnnouncement(a data.Announcement, access *UserAccess) bool {
	if access.Has(PermAnnouncementsManage) {
		return true
	}
	return access.Has(PermAnnouncementsPublish) && a.AuthorID != nil && *a.AuthorID == access.UserID
}

func (s *WhatsNewService) announcementView(a data.Announcement, access *UserAccess) AnnouncementView {
	return AnnouncementView{
		ID: a.ID, Key: data.AnnouncementKey(a.ID), Title: a.Title, Body: a.Body, Author: a.AuthorName,
		CreatedAt: a.CreatedAt, UpdatedAt: a.UpdatedAt, CanEdit: canEditAnnouncement(a, access),
	}
}

func (s *WhatsNewService) announcementsChanged() {
	s.eventBus.Publish(SceneEvent{Type: AnnouncementsChangedEvent})
}

// autoOpen reads the user's setting (on when the user has no settings row or it cannot be read).
func (s *WhatsNewService) autoOpen(userID uint) bool {
	settings, err := s.settingsRepo.GetByUserID(userID)
	if err != nil || settings == nil {
		return true
	}
	return settings.WhatsNewAutoOpen
}

// dayOf returns midnight UTC of the day of t.
func dayOf(t time.Time) time.Time {
	y, m, d := t.UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// normalizeAnnouncement trims and validates an announcement: a title of 1 to 120 characters
// on one line, a body of at most 5000 characters (line breaks kept). Control characters and
// bidirectional overrides are refused. The body is stored as typed: the UI escapes it and
// renders only a small markdown subset (no HTML).
func normalizeAnnouncement(in AnnouncementInput) (string, string, error) {
	title := strings.TrimSpace(in.Title)
	body := strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(in.Body, "\r\n", "\n"), "\r", "\n"))
	if title == "" {
		return "", "", apperrors.NewValidationErrorWithField("title", "title is required")
	}
	if utf8.RuneCountInString(title) > MaxAnnouncementTitleLength {
		return "", "", apperrors.NewValidationErrorWithField("title", "title is too long (120 characters at most)")
	}
	if utf8.RuneCountInString(body) > MaxAnnouncementBodyLength {
		return "", "", apperrors.NewValidationErrorWithField("body", "text is too long (5000 characters at most)")
	}
	if !utf8.ValidString(title) || !utf8.ValidString(body) {
		return "", "", apperrors.NewValidationError("invalid UTF-8")
	}
	if badAnnouncementRune(title, false) {
		return "", "", apperrors.NewValidationErrorWithField("title", "title contains control characters")
	}
	if badAnnouncementRune(body, true) {
		return "", "", apperrors.NewValidationErrorWithField("body", "text contains control characters")
	}
	return title, body, nil
}

func badAnnouncementRune(s string, multiline bool) bool {
	for _, r := range s {
		if multiline && (r == '\n' || r == '\t') {
			continue
		}
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
			return true
		}
	}
	return false
}
