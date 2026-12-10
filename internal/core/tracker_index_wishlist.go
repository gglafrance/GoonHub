package core

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
	"goonhub/internal/infrastructure/trackers"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// Wishlist of tracker torrents to download later (docs/TRACKER_INDEX.md, "Wishlist"): personal,
// the title, size and category copied at add time. A checker reads the details page of every
// wanted item every wishlistCheckEvery: a torrent the tracker deleted turns "gone". Webhooks:
// trackers.wishlist_added, trackers.wishlist_removed (by its user, or deleted on the tracker).

const (
	maxTrackerWishlist   = 1000
	wishlistCheckEvery   = 6 * time.Hour
	wishlistCheckTick    = 15 * time.Minute
	wishlistCheckBatch   = 20
	wishlistNoteMaxRunes = 500
)

// Webhook event types of the wishlist.
const (
	WebhookEventTrackerWishlistAdded   = "trackers.wishlist_added"
	WebhookEventTrackerWishlistRemoved = "trackers.wishlist_removed"
)

var (
	trackerWebhookWishlistAdded = WebhookEventType{
		Key: WebhookEventTrackerWishlistAdded, Category: "torrents", Label: "Tracker wishlist: added",
		Description: "Torrents of the trackers put in a wishlist (Torrents > Wishlist), as one digest per window",
		Severity:    WebhookSeverityInfo, Digest: true, Filters: []string{WebhookFilterMinCount},
		digestTitle: func(n int) string {
			return plural(n, "torrent added to the wishlist", "torrents added to the wishlist")
		},
		sample: func() WebhookEvent {
			return WebhookEvent{Type: WebhookEventTrackerWishlistAdded, Count: 1, Path: "/torrents/wishlist", Items: []WebhookItem{
				{Title: "Studio pack 2024 (gaytor.rent, 4.2 GiB)", Path: "/torrents/wishlist"},
			}}
		},
	}
	trackerWebhookWishlistRemoved = WebhookEventType{
		Key: WebhookEventTrackerWishlistRemoved, Category: "torrents", Label: "Tracker wishlist: removed",
		Description: "Torrents that left a wishlist: removed by their user, or deleted on the tracker, as one digest per window",
		Severity:    WebhookSeverityNotice, Digest: true, Filters: []string{WebhookFilterMinCount},
		digestTitle: func(n int) string { return plural(n, "torrent left the wishlist", "torrents left the wishlist") },
		sample: func() WebhookEvent {
			return WebhookEvent{Type: WebhookEventTrackerWishlistRemoved, Count: 2, Path: "/torrents/wishlist", Items: []WebhookItem{
				{Title: "Studio pack 2024 (deleted on gaytor.rent)", Path: "/torrents/wishlist"},
				{Title: "Sunset session 1080p (removed from the wishlist)", Path: "/torrents/wishlist"},
			}}
		},
	}
)

// SetWebhooks lets the wishlist post its webhook events (nil: none).
func (s *TrackerIndexService) SetWebhooks(w *WebhookService) {
	s.webhooks = w
}

func (s *TrackerIndexService) emit(ev WebhookEvent) {
	if s.webhooks != nil {
		s.webhooks.Emit(ev)
	}
}

// TrackerWishlistItemView is an item of the wishlist, with the indexed torrent when the index
// has it (pictures, figures) and its qBittorrent state.
type TrackerWishlistItemView struct {
	ID           uint                `json:"id"`
	Key          string              `json:"key"`
	Tracker      string              `json:"tracker"`
	TrackerName  string              `json:"tracker_name"`
	ExternalID   string              `json:"external_id"`
	Title        string              `json:"title"`
	Size         int64               `json:"size"`
	CategoryName string              `json:"category_name"`
	Note         string              `json:"note"`
	Status       string              `json:"status"`
	GoneAt       *time.Time          `json:"gone_at,omitempty"`
	CheckedAt    *time.Time          `json:"checked_at,omitempty"`
	CreatedAt    time.Time           `json:"created_at"`
	DetailsURL   string              `json:"details_url"`
	Torrent      *TrackerTorrentView `json:"torrent,omitempty"`
	InClient     *TrackerClientMatch `json:"in_client,omitempty"`
}

func (s *TrackerIndexService) wishlistView(it data.TrackerWishlistItem, tracker string) TrackerWishlistItemView {
	v := TrackerWishlistItemView{ID: it.ID, Key: trackerKey(tracker, it.ExternalID), Tracker: tracker, ExternalID: it.ExternalID,
		Title: it.Title, Size: it.SizeBytes, CategoryName: it.CategoryName, Note: it.Note, Status: it.Status, GoneAt: it.GoneAt,
		CheckedAt: it.LastCheckedAt, CreatedAt: it.CreatedAt}
	if d, ok := s.drivers[tracker]; ok {
		v.TrackerName = d.Info().Name
		v.DetailsURL = d.DetailsURL(it.ExternalID)
	}
	if row, err := s.repo.GetTorrent(it.AccountID, it.ExternalID); err == nil && !row.Excluded {
		tv := s.rowView(*row, tracker)
		tv.Wishlisted, tv.WishlistID = true, it.ID
		v.Torrent = &tv
	}
	probe := TrackerTorrentView{ExternalID: it.ExternalID, Title: it.Title, Size: it.SizeBytes, DetailsURL: v.DetailsURL}
	if v.Torrent != nil {
		probe = *v.Torrent
	}
	v.InClient = s.clientMatch.match(&probe)
	if v.Torrent != nil {
		v.Torrent.InClient = v.InClient
	}
	return v
}

// Wishlist lists the wishlist of a user, newest first.
func (s *TrackerIndexService) Wishlist(ctx context.Context, userID uint) ([]TrackerWishlistItemView, error) {
	items, err := s.repo.ListWishlist(userID)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to list the wishlist", err)
	}
	names := s.accountTrackers()
	out := make([]TrackerWishlistItemView, 0, len(items))
	for _, it := range items {
		out = append(out, s.wishlistView(it, names[it.AccountID]))
	}
	return out, nil
}

// TrackerWishlistInput is POST /torrents/indexer/wishlist.
type TrackerWishlistInput struct {
	Tracker    string `json:"tracker"`
	ExternalID string `json:"external_id"`
	Note       string `json:"note"`
}

func cleanWishlistNote(note string) (string, error) {
	note = strings.TrimSpace(note)
	if len([]rune(note)) > wishlistNoteMaxRunes {
		return "", apperrors.NewValidationError("the note has 500 characters at most")
	}
	return note, nil
}

// AddToWishlist puts a tracker torrent in the wishlist of a user (the title, size and category
// come from the index, or from the tracker when the index does not have it).
func (s *TrackerIndexService) AddToWishlist(ctx context.Context, userID uint, in TrackerWishlistInput) (*TrackerWishlistItemView, error) {
	a, d, err := s.accountOf(in.Tracker)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.ExternalID) == "" {
		return nil, apperrors.NewValidationError("external_id is required")
	}
	note, err := cleanWishlistNote(in.Note)
	if err != nil {
		return nil, err
	}
	if existing, err := s.repo.FindWishlistItem(userID, a.ID, in.ExternalID); err != nil {
		return nil, apperrors.NewInternalError("failed to read the wishlist", err)
	} else if existing != nil {
		v := s.wishlistView(*existing, a.Tracker)
		return &v, nil
	}
	if n, err := s.repo.CountWishlist(userID); err != nil {
		return nil, apperrors.NewInternalError("failed to count the wishlist", err)
	} else if n >= maxTrackerWishlist {
		return nil, apperrors.NewValidationError("1000 torrents at most in the wishlist")
	}
	it := &data.TrackerWishlistItem{UserID: userID, AccountID: a.ID, ExternalID: in.ExternalID, Note: note, Status: data.TrackerWishlistWanted}
	if row, err := s.repo.GetTorrent(a.ID, in.ExternalID); err == nil {
		it.Title, it.SizeBytes, it.CategoryName = row.Title, row.SizeBytes, row.CategoryName
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, apperrors.NewInternalError("failed to read the torrent", err)
	} else {
		det, derr := s.Details(ctx, a.Tracker, in.ExternalID, false)
		if derr != nil {
			return nil, derr
		}
		it.Title, it.SizeBytes, it.CategoryName = det.Title, det.Size, det.CategoryName
	}
	now := time.Now()
	it.LastCheckedAt = &now
	if err := s.repo.CreateWishlistItem(it); err != nil {
		if strings.Contains(err.Error(), "uq_tracker_wishlist_torrent") {
			existing, ferr := s.repo.FindWishlistItem(userID, a.ID, in.ExternalID)
			if ferr == nil && existing != nil {
				v := s.wishlistView(*existing, a.Tracker)
				return &v, nil
			}
		}
		return nil, apperrors.NewInternalError("failed to add to the wishlist", err)
	}
	s.emit(WebhookEvent{Type: WebhookEventTrackerWishlistAdded, Count: 1, Path: "/torrents/wishlist",
		Items: []WebhookItem{{Title: wishlistWebhookTitle(it.Title, d.Info().Name, it.SizeBytes, ""), Path: "/torrents/wishlist"}}})
	v := s.wishlistView(*it, a.Tracker)
	return &v, nil
}

func wishlistWebhookTitle(title, tracker string, size int64, reason string) string {
	if title == "" {
		title = "(untitled)"
	}
	if reason != "" {
		return fmt.Sprintf("%s (%s)", title, reason)
	}
	if size > 0 {
		return fmt.Sprintf("%s (%s, %s)", title, tracker, formatWebhookBytes(size))
	}
	return fmt.Sprintf("%s (%s)", title, tracker)
}

// UpdateWishlistNote changes the note of an item.
func (s *TrackerIndexService) UpdateWishlistNote(ctx context.Context, userID, id uint, note string) error {
	note, err := cleanWishlistNote(note)
	if err != nil {
		return err
	}
	if err := s.repo.UpdateWishlistNote(userID, id, note); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return apperrors.NewNotFoundError("wishlist item", id)
		}
		return apperrors.NewInternalError("failed to save the note", err)
	}
	return nil
}

// RemoveFromWishlist removes an item of a user.
func (s *TrackerIndexService) RemoveFromWishlist(ctx context.Context, userID, id uint) error {
	it, err := s.repo.GetWishlistItem(userID, id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return apperrors.NewNotFoundError("wishlist item", id)
	}
	if err != nil {
		return apperrors.NewInternalError("failed to read the wishlist", err)
	}
	if err := s.repo.DeleteWishlistItem(userID, id); err != nil {
		return apperrors.NewInternalError("failed to remove from the wishlist", err)
	}
	s.emit(WebhookEvent{Type: WebhookEventTrackerWishlistRemoved, Count: 1, Path: "/torrents/wishlist",
		Items: []WebhookItem{{Title: wishlistWebhookTitle(it.Title, "", 0, "removed from the wishlist"), Path: "/torrents/wishlist"}}})
	return nil
}

// MarkWishlistedDetail sets Wishlisted on a detail view for a user.
func (s *TrackerIndexService) MarkWishlistedDetail(userID uint, v *TrackerTorrentDetailView) {
	if v == nil || userID == 0 {
		return
	}
	a, err := s.repo.GetAccountByTracker(v.Tracker)
	if err != nil || a == nil {
		return
	}
	if it, err := s.repo.FindWishlistItem(userID, a.ID, v.ExternalID); err == nil && it != nil {
		v.Wishlisted, v.WishlistID = true, it.ID
	}
}

// markWishlisted sets Wishlisted on the views of a search (the user's own wishlist).
func (s *TrackerIndexService) markWishlisted(userID uint, resp *TrackerSearchResponse) {
	if userID == 0 {
		return
	}
	keys, err := s.repo.WishlistKeys(userID)
	if err != nil || len(keys) == 0 {
		return
	}
	accounts, _ := s.repo.ListAccounts()
	ids := map[string]uint{}
	for _, a := range accounts {
		ids[a.Tracker] = a.ID
	}
	mark := func(v *TrackerTorrentView) {
		if id, ok := keys[fmt.Sprintf("%d:%s", ids[v.Tracker], v.ExternalID)]; ok {
			v.Wishlisted, v.WishlistID = true, id
		}
	}
	if resp.Index != nil {
		for i := range resp.Index.Items {
			mark(&resp.Index.Items[i])
		}
	}
	for j := range resp.Live {
		for i := range resp.Live[j].Items {
			mark(&resp.Live[j].Items[i])
		}
	}
}

// wishlistLoop checks the wanted items of the wishlists: the details page of each one every
// wishlistCheckEvery; a torrent the tracker deleted turns "gone" (webhook).
func (s *TrackerIndexService) wishlistLoop(ctx context.Context) {
	t := time.NewTicker(wishlistCheckTick)
	defer t.Stop()
	for {
		s.checkWishlist(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (s *TrackerIndexService) checkWishlist(ctx context.Context) {
	items, err := s.repo.WishlistToCheck(time.Now().Add(-wishlistCheckEvery), wishlistCheckBatch)
	if err != nil || len(items) == 0 {
		return
	}
	names := s.accountTrackers()
	for _, it := range items {
		if ctx.Err() != nil {
			return
		}
		ts, err := s.sessionFor(it.AccountID)
		if err != nil {
			continue // disabled account: checked again later
		}
		_, derr := ts.driver.Details(ctx, ts.session, it.ExternalID)
		switch {
		case derr == nil:
			_ = s.repo.MarkWishlistChecked(it.ID, false)
		case errors.Is(derr, trackers.ErrNotFound):
			// a signed-out page can look like a missing torrent: make sure the session works
			if _, verr := ts.driver.Verify(ctx, ts.session); verr != nil {
				s.noteResult(ts, verr)
				continue
			}
			if err := s.repo.MarkWishlistChecked(it.ID, true); err != nil {
				continue
			}
			tracker := ts.driver.Info().Name
			s.logger.Info("wishlisted torrent deleted on the tracker", zap.String("tracker", names[it.AccountID]), zap.Uint("item_id", it.ID))
			s.emit(WebhookEvent{Type: WebhookEventTrackerWishlistRemoved, Count: 1, Path: "/torrents/wishlist",
				Items: []WebhookItem{{Title: wishlistWebhookTitle(it.Title, "", 0, "deleted on "+tracker), Path: "/torrents/wishlist"}}})
		default:
			s.noteResult(ts, derr)
		}
	}
}
