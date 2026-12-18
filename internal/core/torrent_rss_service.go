package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
	"goonhub/internal/infrastructure/qbittorrent"
	"goonhub/pkg/torrentmeta"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// TorrentRSSService manages the RSS feeds and auto-download rules of qBittorrent and the
// "follow a performer" rules (docs/TORRENTS.md, "Seeding policies, trackers and RSS"). Feed
// URLs and article download URLs carry passkeys: every route needs torrents:rss, download
// URLs are never returned (articles are added by id), links are redacted, and none of them is
// ever logged nor put in an error.
type TorrentRSSService struct {
	integration *TorrentIntegration
	add         *TorrentAddService
	follows     data.TorrentRSSFollowRepository
	actors      torrentRSSActorLookup
	storage     data.StoragePathRepository
	httpClient  *http.Client
	logger      *zap.Logger
	// articles caches rss/items with the articles (every article of every feed: large and
	// slow on a busy qBittorrent); zero value ready
	articles rssArticleCache
}

// torrentRSSActorLookup reads actors (data.ActorRepository).
type torrentRSSActorLookup interface {
	GetByID(id uint) (*data.Actor, error)
}

// rssTorrentMaxBytes bounds a .torrent downloaded for an article.
const rssTorrentMaxBytes = 16 << 20

// rssFollowSyncInterval is how often the follow rules are compared with their actors.
const rssFollowSyncInterval = 10 * time.Minute

// NewTorrentRSSService creates the service and registers the follow sync task.
func NewTorrentRSSService(integration *TorrentIntegration, add *TorrentAddService, follows data.TorrentRSSFollowRepository, actors data.ActorRepository, storage data.StoragePathRepository, logger *zap.Logger) *TorrentRSSService {
	if logger == nil {
		logger = zap.NewNop()
	}
	s := &TorrentRSSService{integration: integration, add: add, follows: follows, actors: actors, storage: storage,
		httpClient: &http.Client{Timeout: 30 * time.Second}, logger: logger.With(zap.String("component", "torrent_rss"))}
	integration.Hooks().AddBackgroundTask("torrent_rss_follows", s.followLoop)
	return s
}

// --- feeds and articles ---

// TorrentRSSArticle is one article of a feed (the download URL stays server side).
type TorrentRSSArticle struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Date        string `json:"date,omitempty"`
	Link        string `json:"link,omitempty"`
	IsRead      bool   `json:"is_read"`
	HasTorrent  bool   `json:"has_torrent"`
	IsMagnet    bool   `json:"is_magnet"`
	Description string `json:"description,omitempty"`

	torrentURL string
}

// TorrentRSSFeed is one feed (path: its place in the qBittorrent tree, "\" separated).
type TorrentRSSFeed struct {
	Path          string              `json:"path"`
	Name          string              `json:"name"`
	UID           string              `json:"uid"`
	URL           string              `json:"url"`
	Host          string              `json:"host"`
	Title         string              `json:"title,omitempty"`
	LastBuildDate string              `json:"last_build_date,omitempty"`
	IsLoading     bool                `json:"is_loading"`
	HasError      bool                `json:"has_error"`
	ArticleCount  int                 `json:"article_count"`
	UnreadCount   int                 `json:"unread_count"`
	Articles      []TorrentRSSArticle `json:"articles,omitempty"`
}

// secretParam matches query parameter names that usually carry a secret.
var secretParam = regexp.MustCompile(`(?i)pass|key|auth|token|secret|uid|sig|hash`)

// redactURL removes the secrets of a URL (secret-looking query values, long tokens in the
// path) so that a link can be shown.
func redactURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return redactTrackerMessage(raw)
	}
	u.User = nil
	q := u.Query()
	for k := range q {
		if secretParam.MatchString(k) {
			q.Set(k, "redacted")
		}
	}
	u.RawQuery = q.Encode()
	u.Path = passkeyPattern.ReplaceAllString(u.Path, "redacted")
	u.RawPath = ""
	return u.String()
}

// rssString reads a string field of a raw JSON object.
func rssString(obj map[string]json.RawMessage, key string) string {
	var s string
	if raw, ok := obj[key]; ok {
		_ = json.Unmarshal(raw, &s)
	}
	return s
}

func rssBool(obj map[string]json.RawMessage, key string) bool {
	var b bool
	if raw, ok := obj[key]; ok {
		_ = json.Unmarshal(raw, &b)
	}
	return b
}

// parseRSSItems flattens the rss/items tree (folders are objects of items, feeds have a
// "uid" and a "url").
func parseRSSItems(items map[string]json.RawMessage, withArticles bool) []TorrentRSSFeed {
	var out []TorrentRSSFeed
	var walk func(prefix string, items map[string]json.RawMessage)
	walk = func(prefix string, items map[string]json.RawMessage) {
		for name, raw := range items {
			var obj map[string]json.RawMessage
			if err := json.Unmarshal(raw, &obj); err != nil {
				continue
			}
			path := name
			if prefix != "" {
				path = prefix + `\` + name
			}
			_, hasUID := obj["uid"]
			_, hasURL := obj["url"]
			if !hasUID || !hasURL {
				walk(path, obj)
				continue
			}
			feedURL := rssString(obj, "url")
			f := TorrentRSSFeed{Path: path, Name: name, UID: rssString(obj, "uid"), URL: feedURL,
				Host: torrentmeta.TrackerHost(feedURL), Title: rssString(obj, "title"),
				LastBuildDate: rssString(obj, "lastBuildDate"), IsLoading: rssBool(obj, "isLoading"), HasError: rssBool(obj, "hasError")}
			var arts []map[string]json.RawMessage
			if raw, ok := obj["articles"]; ok {
				_ = json.Unmarshal(raw, &arts)
			}
			f.ArticleCount = len(arts)
			for _, a := range arts {
				read := rssBool(a, "isRead")
				if !read {
					f.UnreadCount++
				}
				if !withArticles {
					continue
				}
				tu := rssString(a, "torrentURL")
				link := rssString(a, "link")
				if tu == "" && (strings.HasPrefix(link, "magnet:") || strings.HasSuffix(strings.ToLower(link), ".torrent")) {
					tu = link
				}
				art := TorrentRSSArticle{ID: rssString(a, "id"), Title: rssString(a, "title"), Date: rssString(a, "date"),
					IsRead: read, HasTorrent: tu != "", IsMagnet: strings.HasPrefix(tu, "magnet:"), torrentURL: tu}
				if link != "" && !strings.HasPrefix(link, "magnet:") {
					art.Link = redactURL(link)
				}
				if d := strings.TrimSpace(stripTags(rssString(a, "description"))); d != "" {
					art.Description = truncateRunes(d, 300)
				}
				f.Articles = append(f.Articles, art)
			}
			out = append(out, f)
		}
	}
	walk("", items)
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

var htmlTag = regexp.MustCompile(`<[^>]*>`)

func stripTags(s string) string {
	return strings.Join(strings.Fields(htmlTag.ReplaceAllString(s, " ")), " ")
}

// RSS and qBittorrent's load (docs/TORRENTS.md, "Load on qBittorrent"): rss/items with
// withData=true returns every article of every feed (with their HTML descriptions), the
// slowest answer of the RSS pages. The feed list is read without the articles; the articles
// are read in the background into a cache, shared by the article list, the rule preview and
// the article actions.
const (
	// rssListTimeout bounds the live read of the feed list (without articles).
	rssListTimeout = 5 * time.Second
	// rssCountsWait is how long the overview waits for the articles (for the counts) when
	// none were read yet.
	rssCountsWait = 2 * time.Second
	// rssArticlesWait bounds the wait of a request for the articles (the read goes on in the
	// background and fills the cache).
	rssArticlesWait = 15 * time.Second
	// rssArticlesMaxAge: cached articles younger than this are served as they are.
	rssArticlesMaxAge = time.Minute
	// rssArticleLookupMaxAge: an article acted on (inspect, add) is looked up in a copy at
	// most this old (read again when not found).
	rssArticleLookupMaxAge = 10 * time.Minute
)

// rssArticleCache holds the last rss/items read with the articles. One read at a time.
type rssArticleCache struct {
	mu      sync.Mutex
	feeds   []TorrentRSSFeed
	at      time.Time
	stale   bool
	lastErr error
	loading chan struct{}
}

// invalidate makes the next request read the articles again (the copy stays as fallback).
func (c *rssArticleCache) invalidate() {
	c.mu.Lock()
	c.stale = true
	c.mu.Unlock()
}

// snapshot returns the cached feeds and when they were read (nil when none).
func (c *rssArticleCache) snapshot() ([]TorrentRSSFeed, time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.feeds, c.at
}

// load returns the feeds with their articles read at most maxAge ago: from the cache, else
// read (one read at a time, detached from ctx so that it fills the cache even when the
// request gives up), waiting at most wait. When the read does not end in time or fails, the
// older copy is returned if any.
func (c *rssArticleCache) load(ctx context.Context, client qbittorrent.Client, maxAge, wait time.Duration) ([]TorrentRSSFeed, error) {
	c.mu.Lock()
	if c.feeds != nil && !c.stale && time.Since(c.at) <= maxAge {
		feeds := c.feeds
		c.mu.Unlock()
		return feeds, nil
	}
	if c.loading == nil {
		done := make(chan struct{})
		c.loading = done
		readCtx := context.WithoutCancel(ctx)
		go func() {
			items, err := client.RSSItems(readCtx, true)
			c.mu.Lock()
			defer c.mu.Unlock()
			c.lastErr = err
			if err == nil {
				c.feeds = parseRSSItems(items, true)
				if c.feeds == nil {
					c.feeds = []TorrentRSSFeed{}
				}
				c.at, c.stale = time.Now(), false
			}
			c.loading = nil
			close(done)
		}()
	}
	done := c.loading
	c.mu.Unlock()

	timer := time.NewTimer(wait)
	defer timer.Stop()
	fresh := false
	select {
	case <-done:
		fresh = true
	case <-timer.C:
	case <-ctx.Done():
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.feeds != nil {
		return c.feeds, nil // fresh, or the last copy when the read failed or is late
	}
	if fresh && c.lastErr != nil {
		return nil, mapClientError(c.lastErr)
	}
	return nil, apperrors.ErrQBittorrentBusy(nil)
}

// feedList reads the feeds without their articles (fast), with the counts and states of the
// cached articles: read now when none were read yet (waiting at most rssCountsWait), and
// read again in the background when old.
func (s *TorrentRSSService) feedList(ctx context.Context) ([]TorrentRSSFeed, error) {
	client, err := s.integration.Client()
	if err != nil {
		return nil, err
	}
	lctx, cancel := context.WithTimeout(ctx, rssListTimeout)
	items, err := client.RSSItems(lctx, false)
	cancel()
	var out []TorrentRSSFeed
	if err == nil {
		out = parseRSSItems(items, false)
	}
	cached, at := s.articles.snapshot()
	switch {
	case cached == nil:
		cached, _ = s.articles.load(ctx, client, rssArticlesMaxAge, rssCountsWait)
	case time.Since(at) > rssArticlesMaxAge && !s.integration.Busy():
		go func() { _, _ = s.articles.load(context.WithoutCancel(ctx), client, rssArticlesMaxAge, 0) }()
	}
	if err != nil {
		if cached == nil {
			return nil, mapClientError(err)
		}
		// qBittorrent slow: the feeds of the last read
		out = make([]TorrentRSSFeed, len(cached))
		copy(out, cached)
	}
	byPath := make(map[string]TorrentRSSFeed, len(cached))
	for _, f := range cached {
		byPath[f.Path] = f
	}
	for i := range out {
		if c, ok := byPath[out[i].Path]; ok {
			out[i].Title, out[i].LastBuildDate, out[i].IsLoading, out[i].HasError = c.Title, c.LastBuildDate, c.IsLoading, c.HasError
			out[i].ArticleCount, out[i].UnreadCount = c.ArticleCount, c.UnreadCount
		}
		out[i].Articles = nil
	}
	if out == nil {
		out = []TorrentRSSFeed{}
	}
	return out, nil
}

// articleFeeds returns the feeds with their articles, read at most maxAge ago when
// qBittorrent answers in time (else the last copy).
func (s *TorrentRSSService) articleFeeds(ctx context.Context, maxAge time.Duration) ([]TorrentRSSFeed, error) {
	client, err := s.integration.Client()
	if err != nil {
		return nil, err
	}
	feeds, err := s.articles.load(ctx, client, maxAge, rssArticlesWait)
	if err != nil {
		return nil, err
	}
	// copies: callers trim the articles
	out := make([]TorrentRSSFeed, len(feeds))
	copy(out, feeds)
	return out, nil
}

// TorrentRSSOverview is GET /torrents/rss.
type TorrentRSSOverview struct {
	Feeds   []TorrentRSSFeed       `json:"feeds"`
	Rules   []TorrentRSSRuleView   `json:"rules"`
	Follows []TorrentRSSFollowView `json:"follows"`
	// Options of the rule editor: the mapped storage paths, categories and defaults
	Options *TorrentAddOptions `json:"options"`
}

// Overview returns the feeds (without articles; their counts from the article cache), the
// rules and the follows (synced first).
func (s *TorrentRSSService) Overview(ctx context.Context, access *UserAccess) (*TorrentRSSOverview, error) {
	feeds, err := s.feedList(ctx)
	if err != nil {
		return nil, err
	}
	s.SyncFollows(ctx, false)
	rules, err := s.Rules(ctx, access)
	if err != nil {
		return nil, err
	}
	follows, err := s.ListFollows()
	if err != nil {
		return nil, err
	}
	opts, err := s.add.Options(ctx, access)
	if err != nil {
		return nil, err
	}
	return &TorrentRSSOverview{Feeds: feeds, Rules: rules, Follows: follows, Options: opts}, nil
}

// Articles returns the articles of one feed (by path) or of every feed (path ""), newest
// first, at most limit.
func (s *TorrentRSSService) Articles(ctx context.Context, path string, limit int) ([]TorrentRSSFeed, error) {
	feeds, err := s.articleFeeds(ctx, rssArticlesMaxAge)
	if err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 2000 {
		limit = 500
	}
	out := []TorrentRSSFeed{}
	for _, f := range feeds {
		if path != "" && f.Path != path {
			continue
		}
		if len(f.Articles) > limit {
			f.Articles = f.Articles[:limit]
		}
		if f.Articles == nil {
			f.Articles = []TorrentRSSArticle{}
		}
		out = append(out, f)
	}
	if path != "" && len(out) == 0 {
		return nil, apperrors.NewNotFoundError("feed", path)
	}
	return out, nil
}

func validRSSPath(p string) bool {
	return strings.TrimSpace(p) != "" && !strings.ContainsAny(p, "\x00\r\n") && len([]rune(p)) <= 300
}

// AddFeed adds a feed under a name (the path in qBittorrent's tree; never the URL, which would
// show the passkey as the feed's name).
func (s *TorrentRSSService) AddFeed(ctx context.Context, userID uint, feedURL, path string) error {
	client, err := s.integration.Client()
	if err != nil {
		return err
	}
	feedURL, path = strings.TrimSpace(feedURL), strings.TrimSpace(path)
	u, err := url.Parse(feedURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return apperrors.NewValidationErrorWithField("url", "the feed URL must be an http(s) URL")
	}
	if !validRSSPath(path) {
		return apperrors.NewValidationErrorWithField("path", "a feed name is required")
	}
	if err := client.RSSAddFeed(ctx, feedURL, path); err != nil {
		if errors.Is(err, qbittorrent.ErrConflict) {
			return apperrors.NewConflictError("feed", "a feed with this name or URL already exists")
		}
		return mapRSSError(err)
	}
	s.articles.invalidate()
	s.logger.Info("RSS feed added", zap.Uint("user_id", userID), zap.String("path", path), zap.String("host", u.Hostname()))
	return nil
}

// mapRSSError maps a client error of an RSS call (qBittorrent answers 409 for an unknown or
// duplicate item).
func mapRSSError(err error) error {
	if errors.Is(err, qbittorrent.ErrConflict) {
		return apperrors.NewConflictError("rss", "qBittorrent refused the request (unknown or duplicate item)")
	}
	return mapClientError(err)
}

// RemoveFeed removes a feed (or folder) by path.
func (s *TorrentRSSService) RemoveFeed(ctx context.Context, userID uint, path string) error {
	client, err := s.integration.Client()
	if err != nil {
		return err
	}
	if !validRSSPath(path) {
		return apperrors.NewValidationErrorWithField("path", "a feed is required")
	}
	if err := client.RSSRemoveItem(ctx, path); err != nil {
		return mapRSSError(err)
	}
	s.articles.invalidate()
	s.logger.Info("RSS feed removed", zap.Uint("user_id", userID), zap.String("path", path))
	return nil
}

// RefreshFeed asks qBittorrent to refresh a feed (path) or every feed (path "").
func (s *TorrentRSSService) RefreshFeed(ctx context.Context, path string) error {
	client, err := s.integration.Client()
	if err != nil {
		return err
	}
	defer s.articles.invalidate()
	if path == "" {
		feeds, err := s.feedList(ctx)
		if err != nil {
			return err
		}
		for _, f := range feeds {
			if err := client.RSSRefreshItem(ctx, f.Path); err != nil {
				return mapRSSError(err)
			}
		}
		return nil
	}
	if err := client.RSSRefreshItem(ctx, path); err != nil {
		return mapRSSError(err)
	}
	return nil
}

// article finds an article of a feed by id.
func (s *TorrentRSSService) article(ctx context.Context, feedPath, articleID string) (*TorrentRSSArticle, error) {
	if a, err := s.findArticle(ctx, rssArticleLookupMaxAge, feedPath, articleID); err == nil || !apperrors.IsNotFound(err) {
		return a, err
	}
	// not in the cached copy: the feed may have new articles
	return s.findArticle(ctx, 0, feedPath, articleID)
}

// findArticle looks an article up in the articles read at most maxAge ago.
func (s *TorrentRSSService) findArticle(ctx context.Context, maxAge time.Duration, feedPath, articleID string) (*TorrentRSSArticle, error) {
	feeds, err := s.articleFeeds(ctx, maxAge)
	if err != nil {
		return nil, err
	}
	for _, f := range feeds {
		if f.Path != feedPath {
			continue
		}
		for i := range f.Articles {
			if f.Articles[i].ID == articleID {
				a := f.Articles[i]
				if a.torrentURL == "" {
					return nil, apperrors.NewValidationError("this article has no torrent")
				}
				return &a, nil
			}
		}
	}
	return nil, apperrors.NewNotFoundError("article", articleID)
}

// download fetches the .torrent of an article (errors never contain the URL).
func (s *TorrentRSSService) download(ctx context.Context, rawURL string) ([]byte, error) {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, apperrors.NewValidationError("the article's torrent link is not an http(s) URL")
	}
	host := u.Hostname()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, apperrors.NewValidationError("invalid torrent link")
	}
	req.Header.Set("User-Agent", "GoonHub")
	resp, err := s.httpClient.Do(req)
	if err != nil {
		var ue *url.Error
		msg := "request failed"
		if errors.As(err, &ue) && ue.Timeout() {
			msg = "timed out"
		}
		return nil, apperrors.ErrQBittorrent(fmt.Sprintf("failed to download the torrent from %s: %s", host, msg), nil)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, apperrors.ErrQBittorrent(fmt.Sprintf("failed to download the torrent from %s: HTTP %d", host, resp.StatusCode), nil)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, rssTorrentMaxBytes+1))
	if err != nil {
		return nil, apperrors.ErrQBittorrent(fmt.Sprintf("failed to download the torrent from %s", host), nil)
	}
	if len(raw) > rssTorrentMaxBytes {
		return nil, apperrors.NewValidationError("the torrent file is too large")
	}
	return raw, nil
}

// InspectArticle downloads an article's torrent (or reads its magnet link) and inspects it
// like the Add dialog does (the result has a token for POST /torrents/add).
func (s *TorrentRSSService) InspectArticle(ctx context.Context, access *UserAccess, feedPath, articleID string) ([]TorrentInspectItem, error) {
	a, err := s.article(ctx, feedPath, articleID)
	if err != nil {
		return nil, err
	}
	if a.IsMagnet {
		return s.add.Inspect(ctx, access, nil, []string{a.torrentURL})
	}
	raw, err := s.download(ctx, a.torrentURL)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(a.Title)
	if name == "" {
		name = "article"
	}
	return s.add.Inspect(ctx, access, []TorrentUpload{{Filename: safeUploadName(name) + ".torrent", Data: raw}}, nil)
}

// TorrentRSSArticleAdd is POST /torrents/rss/articles/add: qBittorrent downloads the article's
// torrent itself (through its own proxy) and adds it stopped, with an explicit save path.
type TorrentRSSArticleAdd struct {
	Feed          string  `json:"feed"`
	ArticleID     string  `json:"article_id"`
	StoragePathID *uint   `json:"storage_path_id"`
	Category      *string `json:"category"`
}

// AddArticle sends an article's torrent link to qBittorrent (added stopped: pick the files on
// the torrent page, then start it).
func (s *TorrentRSSService) AddArticle(ctx context.Context, userID uint, req TorrentRSSArticleAdd) error {
	client, err := s.integration.Client()
	if err != nil {
		return err
	}
	a, err := s.article(ctx, req.Feed, req.ArticleID)
	if err != nil {
		return err
	}
	_, savePath, category, _, err := s.add.target(ctx, client, TorrentAddItem{StoragePathID: req.StoragePathID, Category: req.Category})
	if err != nil {
		return err
	}
	err = client.Add(ctx, qbittorrent.AddRequest{URLs: []string{a.torrentURL}, SavePath: savePath, Category: category,
		Stopped: true, ContentLayout: "Original"})
	if err != nil {
		return mapRSSError(err)
	}
	s.logger.Info("RSS article sent to qBittorrent", zap.Uint("user_id", userID), zap.String("feed", req.Feed), zap.String("title", a.Title))
	s.integration.RequestSync()
	return nil
}

// --- rules ---

// TorrentRSSRuleView is a rule as shown to the user.
type TorrentRSSRuleView struct {
	Name           string   `json:"name"`
	Enabled        bool     `json:"enabled"`
	MustContain    string   `json:"must_contain"`
	MustNotContain string   `json:"must_not_contain"`
	UseRegex       bool     `json:"use_regex"`
	EpisodeFilter  string   `json:"episode_filter"`
	SmartFilter    bool     `json:"smart_filter"`
	Feeds          []string `json:"feeds"`
	IgnoreDays     int      `json:"ignore_days"`
	LastMatch      string   `json:"last_match,omitempty"`
	Category       string   `json:"category"`
	AddStopped     *bool    `json:"add_stopped"`
	// StoragePathID is the storage path the save path maps to (nil: unmapped or qBittorrent
	// default); SavePath (files:view_paths) the qBittorrent path
	StoragePathID *uint   `json:"storage_path_id"`
	SavePath      *string `json:"save_path,omitempty"`
	// FollowActorID: the rule follows this actor (kept in sync with their names)
	FollowActorID *uint `json:"follow_actor_id,omitempty"`
}

// rssRuleParams reads the category, save path and stopped flag of a rule (torrentParams of
// qBittorrent 4.6+, else the legacy fields).
func rssRuleParams(r qbittorrent.RSSRule) (category, savePath string, stopped *bool) {
	category, savePath, stopped = r.AssignedCategory, r.SavePath, r.AddPaused
	if r.TorrentParams != nil {
		if v, ok := r.TorrentParams["category"].(string); ok {
			category = v
		}
		if v, ok := r.TorrentParams["save_path"].(string); ok {
			savePath = v
		}
		if v, ok := r.TorrentParams["stopped"].(bool); ok {
			stopped = &v
		}
	}
	return category, savePath, stopped
}

func (s *TorrentRSSService) ruleView(name string, r qbittorrent.RSSRule, access *UserAccess, follows map[string]uint) TorrentRSSRuleView {
	category, savePath, stopped := rssRuleParams(r)
	v := TorrentRSSRuleView{Name: name, Enabled: r.Enabled, MustContain: r.MustContain, MustNotContain: r.MustNotContain,
		UseRegex: r.UseRegex, EpisodeFilter: r.EpisodeFilter, SmartFilter: r.SmartFilter, Feeds: append([]string{}, r.AffectedFeeds...),
		IgnoreDays: r.IgnoreDays, LastMatch: r.LastMatch, Category: category, AddStopped: stopped}
	if savePath != "" {
		if _, spID, ok := s.integration.Mapper().ToLocal(savePath); ok {
			v.StoragePathID = &spID
		}
		if access.Has(PermFilesViewPaths) {
			sp := savePath
			v.SavePath = &sp
		}
	}
	if id, ok := follows[name]; ok {
		v.FollowActorID = &id
	}
	return v
}

// Rules returns the auto-download rules, by name.
func (s *TorrentRSSService) Rules(ctx context.Context, access *UserAccess) ([]TorrentRSSRuleView, error) {
	client, err := s.integration.Client()
	if err != nil {
		return nil, err
	}
	rules, err := client.RSSRules(ctx)
	if err != nil {
		return nil, mapClientError(err)
	}
	follows := map[string]uint{}
	if list, err := s.follows.List(); err == nil {
		for _, f := range list {
			follows[f.RuleName] = f.ActorID
		}
	}
	out := make([]TorrentRSSRuleView, 0, len(rules))
	for name, r := range rules {
		out = append(out, s.ruleView(name, r, access, follows))
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, nil
}

// TorrentRSSRuleInput is the body of PUT /torrents/rss/rules.
type TorrentRSSRuleInput struct {
	Name           string   `json:"name"`
	Enabled        bool     `json:"enabled"`
	MustContain    string   `json:"must_contain"`
	MustNotContain string   `json:"must_not_contain"`
	UseRegex       bool     `json:"use_regex"`
	EpisodeFilter  string   `json:"episode_filter"`
	SmartFilter    bool     `json:"smart_filter"`
	Feeds          []string `json:"feeds"`
	IgnoreDays     int      `json:"ignore_days"`
	Category       *string  `json:"category"`
	StoragePathID  *uint    `json:"storage_path_id"`
	AddStopped     bool     `json:"add_stopped"`
}

func validRuleName(name string) bool {
	return strings.TrimSpace(name) != "" && !strings.ContainsAny(name, "\x00\r\n") && len([]rune(name)) <= 200
}

// buildRule applies an input over an existing rule (unknown fields and torrent parameters
// kept). The save path is the qBittorrent root of the storage path (manual mode, never
// automatic torrent management).
func buildRule(existing qbittorrent.RSSRule, in TorrentRSSRuleInput, savePath, category string) qbittorrent.RSSRule {
	r := existing
	r.Enabled, r.MustContain, r.MustNotContain, r.UseRegex = in.Enabled, in.MustContain, in.MustNotContain, in.UseRegex
	r.EpisodeFilter, r.SmartFilter, r.IgnoreDays = in.EpisodeFilter, in.SmartFilter, in.IgnoreDays
	r.AffectedFeeds = append([]string{}, in.Feeds...)
	if r.PreviouslyMatchedEpisodes == nil {
		r.PreviouslyMatchedEpisodes = []string{}
	}
	stopped := in.AddStopped
	r.AddPaused, r.SavePath, r.AssignedCategory = &stopped, savePath, category
	params := map[string]any{}
	for k, v := range existing.TorrentParams {
		params[k] = v
	}
	params["save_path"] = savePath
	params["category"] = category
	params["stopped"] = stopped
	params["use_auto_tmm"] = false
	params["content_layout"] = "Original"
	delete(params, "download_path")
	delete(params, "use_download_path")
	r.TorrentParams = params
	return r
}

// validateRuleInput checks a rule input (feeds must exist) and resolves its save path.
func (s *TorrentRSSService) validateRuleInput(ctx context.Context, client qbittorrent.Client, in *TorrentRSSRuleInput) (savePath, category string, err error) {
	in.Name = strings.TrimSpace(in.Name)
	if !validRuleName(in.Name) {
		return "", "", apperrors.NewValidationErrorWithField("name", "a rule name is required")
	}
	if in.IgnoreDays < 0 || in.IgnoreDays > 3650 {
		return "", "", apperrors.NewValidationErrorWithField("ignore_days", "invalid number of days")
	}
	if len(in.MustContain) > 10000 || len(in.MustNotContain) > 10000 || len(in.EpisodeFilter) > 1000 {
		return "", "", apperrors.NewValidationError("the rule is too long")
	}
	feeds, err := s.feedList(ctx)
	if err != nil {
		return "", "", err
	}
	known := map[string]bool{}
	for _, f := range feeds {
		known[f.URL] = true
	}
	clean := []string{}
	for _, f := range in.Feeds {
		if !known[f] {
			return "", "", apperrors.NewValidationErrorWithField("feeds", "unknown feed")
		}
		clean = append(clean, f)
	}
	in.Feeds = clean
	_, savePath, category, _, err = s.add.target(ctx, client, TorrentAddItem{StoragePathID: in.StoragePathID, Category: in.Category})
	if err != nil {
		return "", "", err
	}
	return savePath, category, nil
}

// SetRule creates or replaces a rule.
func (s *TorrentRSSService) SetRule(ctx context.Context, access *UserAccess, in TorrentRSSRuleInput) (*TorrentRSSRuleView, error) {
	client, err := s.integration.Client()
	if err != nil {
		return nil, err
	}
	savePath, category, err := s.validateRuleInput(ctx, client, &in)
	if err != nil {
		return nil, err
	}
	rules, err := client.RSSRules(ctx)
	if err != nil {
		return nil, mapClientError(err)
	}
	rule := buildRule(rules[in.Name], in, savePath, category)
	if err := client.RSSSetRule(ctx, in.Name, rule); err != nil {
		return nil, mapRSSError(err)
	}
	s.logger.Info("RSS rule saved", zap.Uint("user_id", access.UserID), zap.String("rule", in.Name))
	follows := map[string]uint{}
	if f, err := s.followByRule(in.Name); err == nil && f != nil {
		follows[f.RuleName] = f.ActorID
	}
	v := s.ruleView(in.Name, rule, access, follows)
	return &v, nil
}

func (s *TorrentRSSService) followByRule(name string) (*data.TorrentRSSFollow, error) {
	list, err := s.follows.List()
	if err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].RuleName == name {
			return &list[i], nil
		}
	}
	return nil, nil
}

// RemoveRule removes a rule (and the follow built on it).
func (s *TorrentRSSService) RemoveRule(ctx context.Context, userID uint, name string) error {
	client, err := s.integration.Client()
	if err != nil {
		return err
	}
	if !validRuleName(name) {
		return apperrors.NewValidationErrorWithField("name", "a rule name is required")
	}
	if err := client.RSSRemoveRule(ctx, name); err != nil {
		return mapRSSError(err)
	}
	if f, err := s.followByRule(name); err == nil && f != nil {
		if err := s.follows.Delete(f.ID); err != nil {
			return apperrors.NewInternalError("failed to delete the follow", err)
		}
	}
	s.logger.Info("RSS rule removed", zap.Uint("user_id", userID), zap.String("rule", name))
	return nil
}

// TorrentRSSMatch is one article matching a rule.
type TorrentRSSMatch struct {
	Feed      string `json:"feed"`
	FeedName  string `json:"feed_name"`
	ArticleID string `json:"article_id"`
	Title     string `json:"title"`
	Date      string `json:"date,omitempty"`
}

// TorrentRSSPreview is the answer of the matching previews.
type TorrentRSSPreview struct {
	Matches []TorrentRSSMatch `json:"matches"`
	Total   int               `json:"total"`
	// Scanned is the number of articles of the rule's feeds
	Scanned int `json:"scanned"`
	// Error: the expression cannot be previewed (PCRE-only syntax, invalid)
	Error string `json:"error,omitempty"`
}

// PreviewRule lists the articles of the rule's feeds (every feed when none is set) matching
// its conditions (GoonHub's evaluation of qBittorrent's syntax, without the episode filter).
func (s *TorrentRSSService) PreviewRule(ctx context.Context, in TorrentRSSRuleInput) (*TorrentRSSPreview, error) {
	feeds, err := s.articleFeeds(ctx, rssArticlesMaxAge)
	if err != nil {
		return nil, err
	}
	out := &TorrentRSSPreview{Matches: []TorrentRSSMatch{}}
	m, err := newRSSMatcher(in.MustContain, in.MustNotContain, in.UseRegex)
	if err != nil {
		out.Error = "this expression cannot be previewed: " + err.Error()
		return out, nil
	}
	wanted := map[string]bool{}
	for _, f := range in.Feeds {
		wanted[f] = true
	}
	for _, f := range feeds {
		if len(wanted) > 0 && !wanted[f.URL] {
			continue
		}
		for _, a := range f.Articles {
			out.Scanned++
			if !m.Match(a.Title) {
				continue
			}
			out.Total++
			if len(out.Matches) < 500 {
				out.Matches = append(out.Matches, TorrentRSSMatch{Feed: f.Path, FeedName: f.Name, ArticleID: a.ID, Title: a.Title, Date: a.Date})
			}
		}
	}
	return out, nil
}

// MatchingArticles returns qBittorrent's own matching articles of a saved rule (feed name ->
// titles).
func (s *TorrentRSSService) MatchingArticles(ctx context.Context, name string) (map[string][]string, error) {
	client, err := s.integration.Client()
	if err != nil {
		return nil, err
	}
	out, err := client.RSSMatchingArticles(ctx, name)
	if err != nil {
		return nil, mapRSSError(err)
	}
	if out == nil {
		out = map[string][]string{}
	}
	return out, nil
}

// --- follow a performer ---

// TorrentRSSFollowView is a follow with its actor.
type TorrentRSSFollowView struct {
	data.TorrentRSSFollow
	ActorName    string   `json:"actor_name"`
	ActorUUID    string   `json:"actor_uuid"`
	CurrentNames []string `json:"current_names"`
	OutOfDate    bool     `json:"out_of_date"`
}

// TorrentRSSFollowInput is POST /torrents/rss/follows (create or update the follow of an
// actor).
type TorrentRSSFollowInput struct {
	ActorID        uint     `json:"actor_id"`
	Feeds          []string `json:"feeds"`
	MustNotContain string   `json:"must_not_contain"`
	Category       *string  `json:"category"`
	StoragePathID  *uint    `json:"storage_path_id"`
	AddStopped     bool     `json:"add_stopped"`
	Enabled        *bool    `json:"enabled"`
}

func (s *TorrentRSSService) actor(id uint) (*data.Actor, error) {
	a, err := s.actors.GetByID(id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperrors.NewNotFoundError("actor", id)
		}
		return nil, apperrors.NewInternalError("failed to read the actor", err)
	}
	if a == nil {
		return nil, apperrors.NewNotFoundError("actor", id)
	}
	return a, nil
}

func sameNames(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// followView builds the view of a follow (actor read again).
func (s *TorrentRSSService) followView(f data.TorrentRSSFollow) TorrentRSSFollowView {
	v := TorrentRSSFollowView{TorrentRSSFollow: f}
	if a, err := s.actors.GetByID(f.ActorID); err == nil && a != nil {
		v.ActorName, v.ActorUUID = a.Name, a.UUID.String()
		v.CurrentNames = FollowNames(a.Name, a.Aliases)
		v.OutOfDate = !sameNames(v.CurrentNames, f.SyncedNames)
	}
	if v.CurrentNames == nil {
		v.CurrentNames = []string{}
	}
	if v.SyncedNames == nil {
		v.SyncedNames = []string{}
	}
	return v
}

// ListFollows returns the follows with their actors.
func (s *TorrentRSSService) ListFollows() ([]TorrentRSSFollowView, error) {
	list, err := s.follows.List()
	if err != nil {
		return nil, apperrors.NewInternalError("failed to list the follows", err)
	}
	out := make([]TorrentRSSFollowView, 0, len(list))
	for _, f := range list {
		out = append(out, s.followView(f))
	}
	return out, nil
}

// FollowOfActor returns the follow of an actor (nil when none).
func (s *TorrentRSSService) FollowOfActor(actorID uint) (*TorrentRSSFollowView, error) {
	f, err := s.follows.GetByActor(actorID)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the follow", err)
	}
	if f == nil {
		return nil, nil
	}
	v := s.followView(*f)
	return &v, nil
}

// followRuleName is the name of a new follow rule (unique among the rules).
func followRuleName(actorName string, actorID uint, rules map[string]qbittorrent.RSSRule) string {
	base := "GoonHub follow: " + strings.Join(strings.Fields(actorName), " ")
	if _, taken := rules[base]; !taken {
		return base
	}
	return fmt.Sprintf("%s (#%d)", base, actorID)
}

// Follow creates (or updates) the rule following an actor: "must contain" is built from the
// actor's name and aliases (regex mode); the other settings come from the input.
func (s *TorrentRSSService) Follow(ctx context.Context, access *UserAccess, in TorrentRSSFollowInput) (*TorrentRSSFollowView, error) {
	client, err := s.integration.Client()
	if err != nil {
		return nil, err
	}
	a, err := s.actor(in.ActorID)
	if err != nil {
		return nil, err
	}
	names := FollowNames(a.Name, a.Aliases)
	expr := BuildFollowExpression(names)
	if expr == "" {
		return nil, apperrors.NewValidationError("the actor has no name long enough to follow")
	}
	rules, err := client.RSSRules(ctx)
	if err != nil {
		return nil, mapClientError(err)
	}
	existing, err := s.follows.GetByActor(a.ID)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the follow", err)
	}
	ruleName := followRuleName(a.Name, a.ID, rules)
	if existing != nil {
		ruleName = existing.RuleName
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	input := TorrentRSSRuleInput{Name: ruleName, Enabled: enabled, MustContain: expr, MustNotContain: in.MustNotContain,
		UseRegex: true, Feeds: in.Feeds, Category: in.Category, StoragePathID: in.StoragePathID, AddStopped: in.AddStopped}
	savePath, category, err := s.validateRuleInput(ctx, client, &input)
	if err != nil {
		return nil, err
	}
	if _, err := newRSSMatcher("", in.MustNotContain, true); err != nil {
		return nil, apperrors.NewValidationErrorWithField("must_not_contain", "invalid regular expression")
	}
	rule := buildRule(rules[ruleName], input, savePath, category)
	if err := client.RSSSetRule(ctx, ruleName, rule); err != nil {
		return nil, mapRSSError(err)
	}
	now := time.Now()
	f := existing
	if f == nil {
		uid := access.UserID
		f = &data.TorrentRSSFollow{ActorID: a.ID, RuleName: ruleName, SyncedNames: names, SyncedAt: &now, CreatedBy: &uid}
		if err := s.follows.Create(f); err != nil {
			_ = client.RSSRemoveRule(ctx, ruleName)
			return nil, apperrors.NewInternalError("failed to save the follow", err)
		}
	} else {
		f.SyncedNames, f.SyncedAt, f.SyncError = names, &now, ""
		if err := s.follows.UpdateSync(f); err != nil {
			return nil, apperrors.NewInternalError("failed to save the follow", err)
		}
	}
	s.logger.Info("Actor followed through RSS", zap.Uint("user_id", access.UserID), zap.Uint("actor_id", a.ID), zap.String("rule", ruleName))
	v := s.followView(*f)
	return &v, nil
}

// Unfollow removes a follow and, with removeRule, its qBittorrent rule.
func (s *TorrentRSSService) Unfollow(ctx context.Context, userID, id uint, removeRule bool) error {
	f, err := s.follows.GetByID(id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return apperrors.NewNotFoundError("follow", id)
		}
		return apperrors.NewInternalError("failed to read the follow", err)
	}
	if removeRule {
		client, err := s.integration.Client()
		if err != nil {
			return err
		}
		if err := client.RSSRemoveRule(ctx, f.RuleName); err != nil && !errors.Is(err, qbittorrent.ErrNotFound) {
			return mapRSSError(err)
		}
	}
	if err := s.follows.Delete(f.ID); err != nil {
		return apperrors.NewInternalError("failed to delete the follow", err)
	}
	s.logger.Info("RSS follow removed", zap.Uint("user_id", userID), zap.Uint("actor_id", f.ActorID), zap.Bool("rule_removed", removeRule))
	return nil
}

// SyncFollows updates the "must contain" of the follow rules whose actor's names changed
// (force: every follow). A rule removed in qBittorrent is reported, not recreated.
func (s *TorrentRSSService) SyncFollows(ctx context.Context, force bool) int {
	client, err := s.integration.Client()
	if err != nil {
		return 0
	}
	list, err := s.follows.List()
	if err != nil || len(list) == 0 {
		return 0
	}
	var rules map[string]qbittorrent.RSSRule
	updated := 0
	for i := range list {
		f := list[i]
		a, err := s.actors.GetByID(f.ActorID)
		if err != nil || a == nil {
			continue
		}
		names := FollowNames(a.Name, a.Aliases)
		if !force && sameNames(names, f.SyncedNames) && f.SyncError == "" {
			continue
		}
		if rules == nil {
			if rules, err = client.RSSRules(ctx); err != nil {
				return updated
			}
		}
		now := time.Now()
		rule, ok := rules[f.RuleName]
		expr := BuildFollowExpression(names)
		switch {
		case !ok:
			f.SyncError = "the rule was removed in qBittorrent"
		case expr == "":
			f.SyncError = "the actor has no name long enough to follow"
		default:
			rule.MustContain, rule.UseRegex = expr, true
			if err := client.RSSSetRule(ctx, f.RuleName, rule); err != nil {
				f.SyncError = "qBittorrent refused the rule"
			} else {
				f.SyncedNames, f.SyncedAt, f.SyncError = names, &now, ""
				updated++
			}
		}
		if err := s.follows.UpdateSync(&f); err != nil {
			s.logger.Warn("Failed to save an RSS follow", zap.Uint("follow_id", f.ID), zap.Error(err))
		}
	}
	if updated > 0 {
		s.logger.Info("RSS follow rules updated from their actors", zap.Int("rules", updated))
	}
	return updated
}

// followLoop keeps the follow rules in sync with their actors (background task).
func (s *TorrentRSSService) followLoop(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(rssFollowSyncInterval):
			s.SyncFollows(ctx, false)
		}
	}
}
