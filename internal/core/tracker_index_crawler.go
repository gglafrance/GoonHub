package core

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
	"goonhub/internal/infrastructure/trackers"

	"go.uber.org/zap"
)

// Crawl of an account (docs/TRACKER_INDEX.md, "Crawl"). One goroutine per enabled account whose
// index is on; every request is paced by the session (request_interval_ms). In order of
// priority: the refresh (newest torrents, every refresh_minutes, until a page brings nothing
// new), the details of the torrents the refresh found, one page of the backfill (the whole
// list, resumable), then (details_mode "all") the details of the older torrents. A full
// re-read starts again after resync_days.

const (
	// refreshMaxPages bounds a refresh (it stops earlier on a page without new torrents)
	refreshMaxPages = 40
	// signedOutRetry is the pause after a refused session (the user must fix the cookies)
	signedOutRetry  = time.Hour
	maxErrorBackoff = 30 * time.Minute
)

type crawlWorker struct {
	accountID uint
	cancel    context.CancelFunc
	wake      chan struct{}
	done      chan struct{}
	mu        sync.Mutex
	doing     string
}

func (w *crawlWorker) setActivity(a string) {
	w.mu.Lock()
	w.doing = a
	w.mu.Unlock()
}

func (w *crawlWorker) activity() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.doing
}

func (w *crawlWorker) poke() {
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

// reloadAll (re)starts the workers of every account.
func (s *TrackerIndexService) reloadAll() {
	accounts, err := s.repo.ListAccounts()
	if err != nil {
		s.logger.Error("failed to list the tracker accounts", zap.Error(err))
		return
	}
	for _, a := range accounts {
		s.reload(a.ID)
	}
}

// reload drops the session of an account and restarts its worker with its current settings.
func (s *TrackerIndexService) reload(accountID uint) {
	s.mu.Lock()
	delete(s.sessions, accountID)
	w := s.workers[accountID]
	delete(s.workers, accountID)
	base := s.baseCtx
	s.mu.Unlock()
	if w != nil {
		w.cancel()
		<-w.done
	}
	if base == nil || base.Err() != nil {
		return
	}
	a, err := s.repo.GetAccount(accountID)
	if err != nil || !a.Enabled || !a.IndexEnabled {
		return
	}
	ctx, cancel := context.WithCancel(base)
	nw := &crawlWorker{accountID: accountID, cancel: cancel, wake: make(chan struct{}, 1), done: make(chan struct{})}
	s.mu.Lock()
	s.workers[accountID] = nw
	s.mu.Unlock()
	go func() {
		defer close(nw.done)
		defer func() {
			if r := recover(); r != nil {
				s.logger.Error("tracker crawl panicked", zap.Uint("account_id", accountID), zap.Any("panic", r))
			}
		}()
		s.crawlLoop(ctx, nw)
	}()
}

func (s *TrackerIndexService) reloadUsersOfProxy(proxyID uint) {
	accounts, _ := s.repo.ListAccounts()
	for _, a := range accounts {
		if a.ProxyID != nil && *a.ProxyID == proxyID {
			s.reload(a.ID)
		}
	}
}

func (s *TrackerIndexService) stopAll() {
	s.mu.Lock()
	workers := make([]*crawlWorker, 0, len(s.workers))
	for _, w := range s.workers {
		workers = append(workers, w)
	}
	s.workers = map[uint]*crawlWorker{}
	s.mu.Unlock()
	for _, w := range workers {
		w.cancel()
		<-w.done
	}
}

func (s *TrackerIndexService) wakeAll() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, w := range s.workers {
		w.poke()
	}
}

func (s *TrackerIndexService) wait(ctx context.Context, w *crawlWorker, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-w.wake:
		return true
	case <-t.C:
		return true
	}
}

func (s *TrackerIndexService) crawlLoop(ctx context.Context, w *crawlWorker) {
	backoff := time.Duration(0)
	for ctx.Err() == nil {
		a, err := s.repo.GetAccount(w.accountID)
		if err != nil || !a.Enabled || !a.IndexEnabled {
			return
		}
		state, err := s.repo.GetCrawlState(a.ID)
		if err != nil {
			s.logger.Error("failed to read the crawl state", zap.Uint("account_id", a.ID), zap.Error(err))
			if !s.wait(ctx, w, time.Minute) {
				return
			}
			continue
		}
		if state.Paused {
			w.setActivity("paused")
			if !s.wait(ctx, w, time.Hour) {
				return
			}
			continue
		}
		ts, err := s.sessionFor(a.ID)
		if err != nil {
			w.setActivity("error")
			if !s.wait(ctx, w, 5*time.Minute) {
				return
			}
			continue
		}
		idle, err := s.crawlStep(ctx, w, ts, a, state)
		if ctx.Err() != nil {
			return
		}
		s.noteResult(ts, err)
		if err != nil {
			s.recordCrawlError(a.ID, err)
			switch {
			case errors.Is(err, trackers.ErrSignedOut), errors.Is(err, trackers.ErrBadCredentials):
				w.setActivity("signed out")
				s.logger.Warn("tracker session refused, crawl paused", zap.String("tracker", a.Tracker))
				if !s.wait(ctx, w, signedOutRetry) {
					return
				}
			default:
				backoff = min(max(backoff*2, 30*time.Second), maxErrorBackoff)
				w.setActivity("waiting after an error")
				s.logger.Warn("tracker crawl step failed", zap.String("tracker", a.Tracker), zap.Duration("retry_in", backoff), zap.Error(err))
				if !s.wait(ctx, w, backoff) {
					return
				}
			}
			continue
		}
		backoff = 0
		s.saveCookies(ts)
		if idle > 0 {
			w.setActivity("idle")
			if !s.wait(ctx, w, idle) {
				return
			}
		}
	}
}

func (s *TrackerIndexService) recordCrawlError(accountID uint, err error) {
	st, gerr := s.repo.GetCrawlState(accountID)
	if gerr != nil {
		return
	}
	now := time.Now()
	st.LastError, st.LastErrorAt = trackers.Truncate(trackerErrorMessage(err), 500), &now
	_ = s.repo.SaveCrawlState(st)
}

// crawlStep does one unit of work; idle > 0 means nothing to do before that delay.
func (s *TrackerIndexService) crawlStep(ctx context.Context, w *crawlWorker, ts *trackerSession, a *data.TrackerAccount, st *data.TrackerCrawlState) (time.Duration, error) {
	now := time.Now()
	refreshEvery := time.Duration(a.RefreshMinutes) * time.Minute
	if st.LastRefreshAt == nil || now.Sub(*st.LastRefreshAt) >= refreshEvery {
		w.setActivity("refreshing the newest torrents")
		return 0, s.refresh(ctx, ts, a, st)
	}
	if a.DetailsMode != "off" {
		t, err := s.repo.NextDetailsPending(a.ID, false)
		if err != nil {
			return 0, err
		}
		if t != nil {
			w.setActivity("reading details of new torrents")
			return 0, s.fetchDetails(ctx, ts, a, t)
		}
	}
	if !st.BackfillDone {
		w.setActivity("indexing the whole list")
		return 0, s.backfillPage(ctx, ts, a, st)
	}
	if a.DetailsMode == "all" {
		t, err := s.repo.NextDetailsPending(a.ID, true)
		if err != nil {
			return 0, err
		}
		if t != nil {
			w.setActivity("reading details of older torrents")
			return 0, s.fetchDetails(ctx, ts, a, t)
		}
	}
	if a.ResyncDays > 0 && st.BackfillFinishedAt != nil && now.Sub(*st.BackfillFinishedAt) >= time.Duration(a.ResyncDays)*24*time.Hour {
		st.BackfillDone, st.BackfillCursor, st.BackfillPages = false, "", 0
		st.BackfillStartedAt, st.BackfillFinishedAt = &now, nil
		return 0, s.repo.SaveCrawlState(st)
	}
	return st.LastRefreshAt.Add(refreshEvery).Sub(now) + time.Second, nil
}

// indexRules returns the exclusion rules of the index scope applying to an account.
func (s *TrackerIndexService) indexRules(accountID uint) []data.TrackerExclusion {
	rules, err := s.repo.ListExclusions()
	if err != nil {
		return nil
	}
	var out []data.TrackerExclusion
	for _, r := range rules {
		if r.Scope == data.TrackerScopeIndex && (r.AccountID == nil || *r.AccountID == accountID) {
			out = append(out, r)
		}
	}
	return out
}

// exclusionMatches is the Go side of data.TrackerExclusionSQL (same rules).
func exclusionMatches(r data.TrackerExclusion, category, categoryName string, subcats, tags []string, title, uploader string) bool {
	v := strings.ToLower(strings.TrimSpace(r.Value))
	switch r.Field {
	case data.TrackerExcludeTag:
		for _, t := range tags {
			if strings.ToLower(t) == v {
				return true
			}
		}
	case data.TrackerExcludeCategory:
		lc := strings.ToLower(category)
		if lc == v || strings.SplitN(lc, "/", 2)[0] == v || strings.ToLower(categoryName) == v {
			return true
		}
		for _, sc := range subcats {
			if strings.ToLower(sc) == v {
				return true
			}
		}
	case data.TrackerExcludeKeyword:
		return strings.Contains(strings.ToLower(title), v)
	case data.TrackerExcludeUploader:
		return strings.ToLower(uploader) == v
	}
	return false
}

func excludedBy(rules []data.TrackerExclusion, t trackers.Torrent) bool {
	for _, r := range rules {
		if exclusionMatches(r, t.Category, t.CategoryName, t.Subcategories, t.Tags, t.Title, t.Uploader) {
			return true
		}
	}
	return false
}

func toUpsert(t trackers.Torrent, rules []data.TrackerExclusion) data.TrackerTorrentUpsert {
	u := data.TrackerTorrentUpsert{ExternalID: t.ExternalID, Title: t.Title, Category: t.Category, CategoryName: t.CategoryName,
		Subcategories: t.Subcategories, Tags: trackers.UniqueTags(t.Tags), TagsKnown: t.TagsKnown, Description: t.Description,
		SizeBytes: t.Size, SizeExact: t.SizeExact, FileCount: t.FileCount, Seeders: t.Seeders, Leechers: t.Leechers,
		Snatched: t.Snatched, Uploader: t.Uploader, Freeleech: t.Freeleech, Extra: t.Extra, Excluded: excludedBy(rules, t)}
	if !t.AddedAt.IsZero() {
		at := t.AddedAt
		u.AddedAt = &at
	}
	for _, img := range t.Images {
		u.Images = append(u.Images, data.TrackerImage{Thumb: img.Thumb, Full: img.Full})
	}
	return u
}

func (s *TrackerIndexService) storePage(a *data.TrackerAccount, page *trackers.Page, wantDetails bool) (int, error) {
	rules := s.indexRules(a.ID)
	rows := make([]data.TrackerTorrentUpsert, 0, len(page.Torrents))
	for _, t := range page.Torrents {
		if t.ExternalID == "" {
			continue
		}
		rows = append(rows, toUpsert(t, rules))
	}
	n, err := s.repo.UpsertTorrents(a.ID, rows, wantDetails)
	if err == nil && n > 0 {
		s.facets.clear()
	}
	return n, err
}

// refresh reads the newest torrents until a page brings nothing new.
func (s *TrackerIndexService) refresh(ctx context.Context, ts *trackerSession, a *data.TrackerAccount, st *data.TrackerCrawlState) error {
	cursor := ""
	total := 0
	firstRun := st.LastRefreshAt == nil && st.BackfillPages == 0
	for i := 0; i < refreshMaxPages; i++ {
		page, err := ts.driver.List(ctx, ts.session, trackers.ListRequest{Cursor: cursor})
		if err != nil {
			return err
		}
		// the very first refresh of an empty index does not ask the details of the whole page
		// set: the backfill will read them (details_mode "all"), only the newest are wanted
		n, err := s.storePage(a, page, !firstRun || i == 0)
		if err != nil {
			return err
		}
		total += n
		if page.Total > 0 {
			st.RemoteTotal = page.Total
		}
		if n == 0 || !page.HasMore || firstRun {
			break
		}
		cursor = page.Next
	}
	now := time.Now()
	st.LastRefreshAt, st.LastRefreshNew = &now, total
	st.LastError, st.LastErrorAt = "", nil
	if st.BackfillStartedAt == nil && !st.BackfillDone {
		st.BackfillStartedAt = &now
	}
	if total > 0 {
		s.logger.Info("tracker refresh", zap.String("tracker", a.Tracker), zap.Int("new", total))
	}
	return s.repo.SaveCrawlState(st)
}

// backfillPage reads the next page of the whole list.
func (s *TrackerIndexService) backfillPage(ctx context.Context, ts *trackerSession, a *data.TrackerAccount, st *data.TrackerCrawlState) error {
	page, err := ts.driver.List(ctx, ts.session, trackers.ListRequest{Cursor: st.BackfillCursor, Oldest: true})
	if err != nil {
		return err
	}
	if _, err := s.storePage(a, page, false); err != nil {
		return err
	}
	now := time.Now()
	if st.BackfillStartedAt == nil {
		st.BackfillStartedAt = &now
	}
	st.BackfillPages++
	if page.Total > 0 {
		st.RemoteTotal = page.Total
	}
	if page.HasMore && page.Next != "" {
		st.BackfillCursor = page.Next
	} else {
		st.BackfillDone, st.BackfillCursor, st.BackfillFinishedAt = true, "", &now
		s.logger.Info("tracker backfill done", zap.String("tracker", a.Tracker), zap.Int("pages", st.BackfillPages))
	}
	st.LastError, st.LastErrorAt = "", nil
	return s.repo.SaveCrawlState(st)
}

func detailsToData(d *trackers.Details, rules []data.TrackerExclusion) data.TrackerTorrentDetails {
	out := data.TrackerTorrentDetails{Title: d.Title, Category: d.Category, CategoryName: d.CategoryName,
		Subcategories: d.Subcategories, Tags: trackers.UniqueTags(d.Tags), Description: d.Description, SizeBytes: d.Size,
		SizeExact: d.SizeExact, FileCount: d.FileCount, Seeders: d.Seeders, Leechers: d.Leechers, Snatched: d.Snatched,
		Uploader: d.Uploader, Freeleech: d.Freeleech, Extra: d.Extra, Excluded: excludedBy(rules, d.Torrent)}
	for _, img := range d.Images {
		out.Images = append(out.Images, data.TrackerImage{Thumb: img.Thumb, Full: img.Full})
	}
	return out
}

// fetchDetails reads the details page of an indexed torrent and stores what it adds.
func (s *TrackerIndexService) fetchDetails(ctx context.Context, ts *trackerSession, a *data.TrackerAccount, t *data.TrackerTorrent) error {
	d, err := ts.driver.Details(ctx, ts.session, t.ExternalID)
	if errors.Is(err, trackers.ErrNotFound) || errors.Is(err, trackers.ErrUnexpected) {
		// gone, or a page the driver does not understand: do not retry in a loop
		_ = s.repo.MarkDetailsFailed(t.ID)
		return nil
	}
	if err != nil {
		return err
	}
	if d.Title == "" {
		d.Title = t.Title
	}
	if err := s.repo.ApplyDetails(t.ID, detailsToData(d, s.indexRules(a.ID))); err != nil {
		return err
	}
	s.facets.clear()
	return nil
}

// --- crawl control ---

// CrawlAction is POST /admin/torrents/indexer/accounts/:tracker/crawl.
type CrawlAction string

const (
	CrawlRunNow        CrawlAction = "run_now"
	CrawlPause         CrawlAction = "pause"
	CrawlResume        CrawlAction = "resume"
	CrawlRestartFull   CrawlAction = "restart_backfill"
	CrawlPurge         CrawlAction = "purge"
	CrawlRetryFailures CrawlAction = "retry_details"
)

// ControlCrawl pauses, resumes, refreshes now, restarts the full read, or purges the index of
// an account (purge needs confirm).
func (s *TrackerIndexService) ControlCrawl(ctx context.Context, tracker string, action CrawlAction, confirm bool) (map[string]any, error) {
	a, err := s.repo.GetAccountByTracker(tracker)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the account", err)
	}
	if a == nil {
		return nil, apperrors.NewNotFoundError("tracker account", tracker)
	}
	st, err := s.repo.GetCrawlState(a.ID)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the crawl state", err)
	}
	out := map[string]any{"ok": true}
	switch action {
	case CrawlRunNow:
		st.LastRefreshAt = nil
		st.Paused = false
	case CrawlPause:
		st.Paused = true
	case CrawlResume:
		st.Paused = false
	case CrawlRestartFull:
		now := time.Now()
		st.BackfillDone, st.BackfillCursor, st.BackfillPages, st.BackfillStartedAt, st.BackfillFinishedAt = false, "", 0, &now, nil
	case CrawlRetryFailures:
		n, err := s.retryFailedDetails(a.ID)
		if err != nil {
			return nil, apperrors.NewInternalError("failed to reset the failed details", err)
		}
		out["reset"] = n
	case CrawlPurge:
		if !confirm {
			return nil, apperrors.NewTorrentError(apperrors.CodeTorrentConfirmRequired, 400, "purging the index needs confirm: true", nil)
		}
		n, err := s.repo.PurgeIndex(a.ID)
		if err != nil {
			return nil, apperrors.NewInternalError("failed to purge the index", err)
		}
		s.facets.clear()
		out["deleted"] = n
		s.reload(a.ID)
		return out, nil
	default:
		return nil, apperrors.NewValidationError("unknown action")
	}
	if action != CrawlRetryFailures {
		if err := s.repo.SaveCrawlState(st); err != nil {
			return nil, apperrors.NewInternalError("failed to save the crawl state", err)
		}
	}
	s.mu.Lock()
	w := s.workers[a.ID]
	s.mu.Unlock()
	if w != nil {
		w.poke()
	} else if action == CrawlResume || action == CrawlRunNow {
		s.reload(a.ID)
	}
	return out, nil
}
