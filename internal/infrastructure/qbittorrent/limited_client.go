package qbittorrent

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

// LimitedClient wraps a Client with a Limiter: at most the limiter's slots of requests in
// flight, user-facing requests first (Interactive contexts), latency measured.
//
// A request whose context ends while qBittorrent works on it is not cancelled: qBittorrent
// would do the work anyway (its WebAPI runs on its main thread), so the request completes in
// the background, keeping its slot until then (bounded by the client's own timeouts), and
// the caller gets an ErrBusy error at once. That way GoonHub never has more requests queued
// in qBittorrent than the limiter allows.
type LimitedClient struct {
	inner Client
	lim   *Limiter
}

var _ Client = (*LimitedClient)(nil)

// NewLimitedClient wraps inner (lim nil: a limiter with the defaults).
func NewLimitedClient(inner Client, lim *Limiter) *LimitedClient {
	if lim == nil {
		lim = NewLimiter(0, 0)
	}
	return &LimitedClient{inner: inner, lim: lim}
}

// Limiter returns the limiter (load, latency).
func (c *LimitedClient) Limiter() *Limiter { return c.lim }

// Load is the limiter's state.
func (c *LimitedClient) Load() Load { return c.lim.Load() }

// Unwrap returns the wrapped client.
func (c *LimitedClient) Unwrap() Client { return c.inner }

// sampled reports whether a request result says something about qBittorrent's latency (a
// refused connection fails at once: no sample).
func (c *LimitedClient) sampled(err error, elapsed time.Duration) bool {
	return err == nil || !errors.Is(err, ErrUnreachable) || elapsed >= c.lim.busyLatency
}

type result[T any] struct {
	v   T
	err error
}

// run performs one request under the limiter.
func run[T any](c *LimitedClient, ctx context.Context, fn func(context.Context) (T, error)) (T, error) {
	var zero T
	ticket, err := c.lim.Acquire(ctx, PriorityOf(ctx))
	if err != nil {
		return zero, &busyError{endpoint: "queue", cause: err}
	}
	if ctx.Err() != nil {
		ticket.Done(0, false)
		return zero, &busyError{endpoint: "queue", cause: ctx.Err()}
	}
	ch := make(chan result[T], 1)
	inner := context.WithoutCancel(ctx)
	start := c.lim.now()
	go func() {
		v, err := fn(inner)
		elapsed := c.lim.now().Sub(start)
		ticket.Done(elapsed, c.sampled(err, elapsed))
		ch <- result[T]{v: v, err: err}
	}()
	select {
	case r := <-ch:
		return r.v, r.err
	case <-ctx.Done():
		return zero, &busyError{endpoint: "request", cause: ctx.Err()}
	}
}

func (c *LimitedClient) do(ctx context.Context, fn func(context.Context) error) error {
	_, err := run(c, ctx, func(ctx context.Context) (struct{}, error) { return struct{}{}, fn(ctx) })
	return err
}

// WebAPIVersion is cached by the HTTP client after the first call: not limited (a cached
// answer would count as a 0 ms sample).
func (c *LimitedClient) WebAPIVersion(ctx context.Context) (string, error) {
	return c.inner.WebAPIVersion(ctx)
}

func (c *LimitedClient) Login(ctx context.Context) error {
	return c.do(ctx, func(ctx context.Context) error { return c.inner.Login(ctx) })
}

func (c *LimitedClient) Version(ctx context.Context) (string, error) {
	return run(c, ctx, func(ctx context.Context) (string, error) { return c.inner.Version(ctx) })
}

func (c *LimitedClient) Preferences(ctx context.Context) (map[string]json.RawMessage, error) {
	return run(c, ctx, func(ctx context.Context) (map[string]json.RawMessage, error) { return c.inner.Preferences(ctx) })
}

func (c *LimitedClient) SetPreferences(ctx context.Context, prefs map[string]any) error {
	return c.do(ctx, func(ctx context.Context) error { return c.inner.SetPreferences(ctx, prefs) })
}

func (c *LimitedClient) DefaultSavePath(ctx context.Context) (string, error) {
	return run(c, ctx, func(ctx context.Context) (string, error) { return c.inner.DefaultSavePath(ctx) })
}

func (c *LimitedClient) MainData(ctx context.Context, rid int64) (*MainData, error) {
	return run(c, ctx, func(ctx context.Context) (*MainData, error) { return c.inner.MainData(ctx, rid) })
}

func (c *LimitedClient) Torrents(ctx context.Context, filter TorrentFilter) ([]TorrentInfo, error) {
	return run(c, ctx, func(ctx context.Context) ([]TorrentInfo, error) { return c.inner.Torrents(ctx, filter) })
}

func (c *LimitedClient) Properties(ctx context.Context, hash string) (*TorrentProperties, error) {
	return run(c, ctx, func(ctx context.Context) (*TorrentProperties, error) { return c.inner.Properties(ctx, hash) })
}

func (c *LimitedClient) Files(ctx context.Context, hash string) ([]TorrentFile, error) {
	return run(c, ctx, func(ctx context.Context) ([]TorrentFile, error) { return c.inner.Files(ctx, hash) })
}

func (c *LimitedClient) Trackers(ctx context.Context, hash string) ([]Tracker, error) {
	return run(c, ctx, func(ctx context.Context) ([]Tracker, error) { return c.inner.Trackers(ctx, hash) })
}

func (c *LimitedClient) PieceStates(ctx context.Context, hash string) ([]int, error) {
	return run(c, ctx, func(ctx context.Context) ([]int, error) { return c.inner.PieceStates(ctx, hash) })
}

func (c *LimitedClient) PieceHashes(ctx context.Context, hash string) ([]string, error) {
	return run(c, ctx, func(ctx context.Context) ([]string, error) { return c.inner.PieceHashes(ctx, hash) })
}

func (c *LimitedClient) Add(ctx context.Context, req AddRequest) error {
	return c.do(ctx, func(ctx context.Context) error { return c.inner.Add(ctx, req) })
}

func (c *LimitedClient) SetFilePriority(ctx context.Context, hash string, indexes []int, priority int) error {
	return c.do(ctx, func(ctx context.Context) error { return c.inner.SetFilePriority(ctx, hash, indexes, priority) })
}

func (c *LimitedClient) Start(ctx context.Context, hashes []string) error {
	return c.do(ctx, func(ctx context.Context) error { return c.inner.Start(ctx, hashes) })
}

func (c *LimitedClient) Stop(ctx context.Context, hashes []string) error {
	return c.do(ctx, func(ctx context.Context) error { return c.inner.Stop(ctx, hashes) })
}

func (c *LimitedClient) Recheck(ctx context.Context, hashes []string) error {
	return c.do(ctx, func(ctx context.Context) error { return c.inner.Recheck(ctx, hashes) })
}

func (c *LimitedClient) Reannounce(ctx context.Context, hashes []string) error {
	return c.do(ctx, func(ctx context.Context) error { return c.inner.Reannounce(ctx, hashes) })
}

func (c *LimitedClient) Delete(ctx context.Context, hashes []string, deleteFiles bool) error {
	return c.do(ctx, func(ctx context.Context) error { return c.inner.Delete(ctx, hashes, deleteFiles) })
}

func (c *LimitedClient) SetCategory(ctx context.Context, hashes []string, category string) error {
	return c.do(ctx, func(ctx context.Context) error { return c.inner.SetCategory(ctx, hashes, category) })
}

func (c *LimitedClient) AddTags(ctx context.Context, hashes []string, tags []string) error {
	return c.do(ctx, func(ctx context.Context) error { return c.inner.AddTags(ctx, hashes, tags) })
}

func (c *LimitedClient) RemoveTags(ctx context.Context, hashes []string, tags []string) error {
	return c.do(ctx, func(ctx context.Context) error { return c.inner.RemoveTags(ctx, hashes, tags) })
}

func (c *LimitedClient) SetShareLimits(ctx context.Context, hashes []string, ratioLimit float64, seedingTimeLimit, inactiveSeedingTimeLimit int64) error {
	return c.do(ctx, func(ctx context.Context) error {
		return c.inner.SetShareLimits(ctx, hashes, ratioLimit, seedingTimeLimit, inactiveSeedingTimeLimit)
	})
}

func (c *LimitedClient) SetDownloadLimit(ctx context.Context, hashes []string, limit int64) error {
	return c.do(ctx, func(ctx context.Context) error { return c.inner.SetDownloadLimit(ctx, hashes, limit) })
}

func (c *LimitedClient) SetUploadLimit(ctx context.Context, hashes []string, limit int64) error {
	return c.do(ctx, func(ctx context.Context) error { return c.inner.SetUploadLimit(ctx, hashes, limit) })
}

func (c *LimitedClient) ToggleSequentialDownload(ctx context.Context, hashes []string) error {
	return c.do(ctx, func(ctx context.Context) error { return c.inner.ToggleSequentialDownload(ctx, hashes) })
}

func (c *LimitedClient) ToggleFirstLastPiecePrio(ctx context.Context, hashes []string) error {
	return c.do(ctx, func(ctx context.Context) error { return c.inner.ToggleFirstLastPiecePrio(ctx, hashes) })
}

func (c *LimitedClient) RenameFile(ctx context.Context, hash, oldPath, newPath string) error {
	return c.do(ctx, func(ctx context.Context) error { return c.inner.RenameFile(ctx, hash, oldPath, newPath) })
}

func (c *LimitedClient) RenameFolder(ctx context.Context, hash, oldPath, newPath string) error {
	return c.do(ctx, func(ctx context.Context) error { return c.inner.RenameFolder(ctx, hash, oldPath, newPath) })
}

func (c *LimitedClient) ExportTorrent(ctx context.Context, hash string) ([]byte, error) {
	return run(c, ctx, func(ctx context.Context) ([]byte, error) { return c.inner.ExportTorrent(ctx, hash) })
}

func (c *LimitedClient) Categories(ctx context.Context) (map[string]Category, error) {
	return run(c, ctx, func(ctx context.Context) (map[string]Category, error) { return c.inner.Categories(ctx) })
}

func (c *LimitedClient) CreateCategory(ctx context.Context, name, savePath string) error {
	return c.do(ctx, func(ctx context.Context) error { return c.inner.CreateCategory(ctx, name, savePath) })
}

func (c *LimitedClient) EditCategory(ctx context.Context, name, savePath string) error {
	return c.do(ctx, func(ctx context.Context) error { return c.inner.EditCategory(ctx, name, savePath) })
}

func (c *LimitedClient) RemoveCategories(ctx context.Context, names []string) error {
	return c.do(ctx, func(ctx context.Context) error { return c.inner.RemoveCategories(ctx, names) })
}

func (c *LimitedClient) Tags(ctx context.Context) ([]string, error) {
	return run(c, ctx, func(ctx context.Context) ([]string, error) { return c.inner.Tags(ctx) })
}

func (c *LimitedClient) CreateTags(ctx context.Context, tags []string) error {
	return c.do(ctx, func(ctx context.Context) error { return c.inner.CreateTags(ctx, tags) })
}

func (c *LimitedClient) DeleteTags(ctx context.Context, tags []string) error {
	return c.do(ctx, func(ctx context.Context) error { return c.inner.DeleteTags(ctx, tags) })
}

func (c *LimitedClient) TransferInfo(ctx context.Context) (*TransferInfo, error) {
	return run(c, ctx, func(ctx context.Context) (*TransferInfo, error) { return c.inner.TransferInfo(ctx) })
}

func (c *LimitedClient) SpeedLimitsMode(ctx context.Context) (bool, error) {
	return run(c, ctx, func(ctx context.Context) (bool, error) { return c.inner.SpeedLimitsMode(ctx) })
}

func (c *LimitedClient) ToggleSpeedLimitsMode(ctx context.Context) error {
	return c.do(ctx, func(ctx context.Context) error { return c.inner.ToggleSpeedLimitsMode(ctx) })
}

func (c *LimitedClient) GlobalDownloadLimit(ctx context.Context) (int64, error) {
	return run(c, ctx, func(ctx context.Context) (int64, error) { return c.inner.GlobalDownloadLimit(ctx) })
}

func (c *LimitedClient) GlobalUploadLimit(ctx context.Context) (int64, error) {
	return run(c, ctx, func(ctx context.Context) (int64, error) { return c.inner.GlobalUploadLimit(ctx) })
}

func (c *LimitedClient) SetGlobalDownloadLimit(ctx context.Context, limit int64) error {
	return c.do(ctx, func(ctx context.Context) error { return c.inner.SetGlobalDownloadLimit(ctx, limit) })
}

func (c *LimitedClient) SetGlobalUploadLimit(ctx context.Context, limit int64) error {
	return c.do(ctx, func(ctx context.Context) error { return c.inner.SetGlobalUploadLimit(ctx, limit) })
}

func (c *LimitedClient) RSSItems(ctx context.Context, withData bool) (map[string]json.RawMessage, error) {
	return run(c, ctx, func(ctx context.Context) (map[string]json.RawMessage, error) { return c.inner.RSSItems(ctx, withData) })
}

func (c *LimitedClient) RSSAddFeed(ctx context.Context, url, path string) error {
	return c.do(ctx, func(ctx context.Context) error { return c.inner.RSSAddFeed(ctx, url, path) })
}

func (c *LimitedClient) RSSRemoveItem(ctx context.Context, path string) error {
	return c.do(ctx, func(ctx context.Context) error { return c.inner.RSSRemoveItem(ctx, path) })
}

func (c *LimitedClient) RSSRefreshItem(ctx context.Context, path string) error {
	return c.do(ctx, func(ctx context.Context) error { return c.inner.RSSRefreshItem(ctx, path) })
}

func (c *LimitedClient) RSSRules(ctx context.Context) (map[string]RSSRule, error) {
	return run(c, ctx, func(ctx context.Context) (map[string]RSSRule, error) { return c.inner.RSSRules(ctx) })
}

func (c *LimitedClient) RSSSetRule(ctx context.Context, name string, rule RSSRule) error {
	return c.do(ctx, func(ctx context.Context) error { return c.inner.RSSSetRule(ctx, name, rule) })
}

func (c *LimitedClient) RSSRemoveRule(ctx context.Context, name string) error {
	return c.do(ctx, func(ctx context.Context) error { return c.inner.RSSRemoveRule(ctx, name) })
}

func (c *LimitedClient) RSSMatchingArticles(ctx context.Context, ruleName string) (map[string][]string, error) {
	return run(c, ctx, func(ctx context.Context) (map[string][]string, error) {
		return c.inner.RSSMatchingArticles(ctx, ruleName)
	})
}

func (c *LimitedClient) Log(ctx context.Context, lastKnownID int64) ([]LogEntry, error) {
	return run(c, ctx, func(ctx context.Context) ([]LogEntry, error) { return c.inner.Log(ctx, lastKnownID) })
}
