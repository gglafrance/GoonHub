package qbittorrent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/textproto"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"
)

// maxResponseBody bounds what the client reads from one answer (a full sync/maindata of a few
// thousand torrents is a few MB).
const maxResponseBody = 256 << 20

// startStopMinVersion is the first WebAPI version with torrents/start|stop (qBittorrent 5.0).
const startStopMinVersion = "2.11.0"

// exportMinVersion is the first WebAPI version with torrents/export.
const exportMinVersion = "2.8.14"

// HTTPClient implements Client over HTTP. Every request is a POST (accepted by every
// endpoint, and required by the action endpoints since qBittorrent 5).
type HTTPClient struct {
	cfg    Config
	base   string
	hc     *http.Client
	logger *zap.Logger

	// loginMu serializes logins; gen counts the successful logins so that requests that got
	// a 403 with an older session trigger a single re-login.
	loginMu sync.Mutex
	gen     uint64
	genMu   sync.RWMutex

	verMu  sync.Mutex
	webapi string
}

var _ Client = (*HTTPClient)(nil)

// Option configures an HTTPClient.
type Option func(*HTTPClient)

// WithHTTPClient replaces the underlying http.Client (tests). A cookie jar is added when it
// has none.
func WithHTTPClient(hc *http.Client) Option {
	return func(c *HTTPClient) { c.hc = hc }
}

// WithLogger sets the logger (debug messages only; never credentials nor URLs with
// passkeys).
func WithLogger(l *zap.Logger) Option {
	return func(c *HTTPClient) {
		if l != nil {
			c.logger = l
		}
	}
}

// NewHTTPClient creates a client. No request is made until the first call (lazy login).
func NewHTTPClient(cfg Config, opts ...Option) *HTTPClient {
	if cfg.Timeout <= 0 {
		cfg.Timeout = DefaultTimeout
	}
	c := &HTTPClient{
		cfg:    cfg,
		base:   strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/"),
		logger: zap.NewNop(),
	}
	for _, o := range opts {
		o(c)
	}
	if c.hc == nil {
		c.hc = &http.Client{}
	} else {
		clone := *c.hc
		c.hc = &clone
	}
	if c.hc.Jar == nil {
		jar, _ := cookiejar.New(nil) // never fails with nil options
		c.hc.Jar = jar
	}
	// Never follow redirects: the WebUI does not redirect API calls, and a redirect could
	// leak the form (credentials) to another host.
	c.hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return c
}

// NewFactory returns a Factory creating HTTPClients.
func NewFactory() Factory {
	return func(cfg Config) Client { return NewHTTPClient(cfg) }
}

// body builds a request body; called again when the request is retried.
type body func() (io.Reader, string, error)

func formBody(v url.Values) body {
	return func() (io.Reader, string, error) {
		return strings.NewReader(v.Encode()), "application/x-www-form-urlencoded", nil
	}
}

func (c *HTTPClient) currentGen() uint64 {
	c.genMu.RLock()
	defer c.genMu.RUnlock()
	return c.gen
}

// ensureSession logs in when no session was opened yet.
func (c *HTTPClient) ensureSession(ctx context.Context) error {
	if c.currentGen() > 0 {
		return nil
	}
	return c.relogin(ctx, 0)
}

// relogin logs in again unless another request already did since the session seen (gen).
func (c *HTTPClient) relogin(ctx context.Context, seen uint64) error {
	c.loginMu.Lock()
	defer c.loginMu.Unlock()
	if c.currentGen() != seen {
		return nil
	}
	return c.loginLocked(ctx)
}

// Login opens a session.
func (c *HTTPClient) Login(ctx context.Context) error {
	c.loginMu.Lock()
	defer c.loginMu.Unlock()
	return c.loginLocked(ctx)
}

func (c *HTTPClient) loginLocked(ctx context.Context) error {
	form := url.Values{"username": {c.cfg.Username}, "password": {c.cfg.Password}}
	status, respBody, err := c.send(ctx, "auth/login", formBody(form), c.cfg.Timeout)
	if err != nil {
		return err
	}
	switch {
	case status == http.StatusForbidden:
		return ErrBanned
	case status == http.StatusUnauthorized:
		return ErrUnauthorized
	case status < 200 || status > 299:
		return &APIError{Status: status, Endpoint: "auth/login", Body: truncateBody(respBody)}
	}
	if strings.TrimSpace(string(respBody)) == "Fails." {
		return ErrUnauthorized
	}
	c.genMu.Lock()
	c.gen++
	c.genMu.Unlock()
	c.verMu.Lock()
	c.webapi = ""
	c.verMu.Unlock()
	c.logger.Debug("qBittorrent session opened")
	return nil
}

// send performs one request without session handling.
func (c *HTTPClient) send(ctx context.Context, endpoint string, b body, timeout time.Duration) (int, []byte, error) {
	if c.base == "" {
		return 0, nil, &unreachableError{endpoint: endpoint, cause: errors.New("no base URL configured")}
	}
	rd, contentType, err := b()
	if err != nil {
		return 0, nil, fmt.Errorf("qbittorrent: %s: build request: %w", endpoint, err)
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/api/v2/"+endpoint, rd)
	if err != nil {
		return 0, nil, fmt.Errorf("qbittorrent: %s: invalid base URL", endpoint)
	}
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Referer", c.base)
	req.Header.Set("Origin", c.base)
	resp, err := c.hc.Do(req)
	if err != nil {
		return 0, nil, &unreachableError{endpoint: endpoint, cause: stripURL(err)}
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBody))
	if err != nil {
		return 0, nil, &unreachableError{endpoint: endpoint, cause: stripURL(err)}
	}
	return resp.StatusCode, data, nil
}

// stripURL drops the URL of a *url.Error (it could carry user info).
func stripURL(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}

// call performs an API request with session handling: lazy login, one re-login and retry on
// 403. Non-2xx answers become typed errors.
func (c *HTTPClient) call(ctx context.Context, endpoint string, b body, timeout time.Duration) ([]byte, error) {
	if err := c.ensureSession(ctx); err != nil {
		return nil, err
	}
	gen := c.currentGen()
	status, data, err := c.send(ctx, endpoint, b, timeout)
	if err != nil {
		return nil, err
	}
	if status == http.StatusForbidden {
		c.logger.Debug("qBittorrent session expired, logging in again", zap.String("endpoint", endpoint))
		if err := c.relogin(ctx, gen); err != nil {
			return nil, err
		}
		status, data, err = c.send(ctx, endpoint, b, timeout)
		if err != nil {
			return nil, err
		}
	}
	if status < 200 || status > 299 {
		return nil, &APIError{Status: status, Endpoint: endpoint, Body: truncateBody(data)}
	}
	return data, nil
}

func (c *HTTPClient) post(ctx context.Context, endpoint string, form url.Values) ([]byte, error) {
	if form == nil {
		form = url.Values{}
	}
	return c.call(ctx, endpoint, formBody(form), c.cfg.Timeout)
}

func (c *HTTPClient) postJSON(ctx context.Context, endpoint string, form url.Values, out any) error {
	return c.postJSONTimeout(ctx, endpoint, form, c.cfg.Timeout, out)
}

// slowTimeout is the timeout of the large answers (SlowTimeout, or the configured timeout
// when longer).
func (c *HTTPClient) slowTimeout() time.Duration {
	return max(c.cfg.Timeout, SlowTimeout)
}

func (c *HTTPClient) postJSONTimeout(ctx context.Context, endpoint string, form url.Values, timeout time.Duration, out any) error {
	if form == nil {
		form = url.Values{}
	}
	data, err := c.call(ctx, endpoint, formBody(form), timeout)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("qbittorrent: %s: decode answer: %w", endpoint, err)
	}
	return nil
}

func joinHashes(hashes []string) string { return strings.Join(hashes, "|") }

func boolStr(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

// --- App ---

func (c *HTTPClient) Version(ctx context.Context) (string, error) {
	data, err := c.post(ctx, "app/version", nil)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(data)), nil
}

func (c *HTTPClient) WebAPIVersion(ctx context.Context) (string, error) {
	c.verMu.Lock()
	v := c.webapi
	c.verMu.Unlock()
	if v != "" {
		return v, nil
	}
	data, err := c.post(ctx, "app/webapiVersion", nil)
	if err != nil {
		return "", err
	}
	v = strings.TrimSpace(string(data))
	c.verMu.Lock()
	c.webapi = v
	c.verMu.Unlock()
	return v, nil
}

// apiAtLeast reports whether the server's WebAPI version is >= min.
func (c *HTTPClient) apiAtLeast(ctx context.Context, min string) (bool, error) {
	v, err := c.WebAPIVersion(ctx)
	if err != nil {
		return false, err
	}
	return CompareVersions(v, min) >= 0, nil
}

// CompareVersions compares dotted numeric versions ("2.11.4" vs "2.9.3"): -1, 0 or 1. A
// leading "v" and non numeric suffixes are ignored.
func CompareVersions(a, b string) int {
	pa, pb := versionParts(a), versionParts(b)
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y int
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

func versionParts(v string) []int {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	var out []int
	for _, p := range strings.Split(v, ".") {
		end := 0
		for end < len(p) && p[end] >= '0' && p[end] <= '9' {
			end++
		}
		n, _ := strconv.Atoi(p[:end])
		out = append(out, n)
	}
	return out
}

func (c *HTTPClient) Preferences(ctx context.Context) (map[string]json.RawMessage, error) {
	out := map[string]json.RawMessage{}
	if err := c.postJSON(ctx, "app/preferences", nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *HTTPClient) SetPreferences(ctx context.Context, prefs map[string]any) error {
	if len(prefs) == 0 {
		return nil
	}
	raw, err := json.Marshal(prefs)
	if err != nil {
		return fmt.Errorf("qbittorrent: encode preferences: %w", err)
	}
	_, err = c.post(ctx, "app/setPreferences", url.Values{"json": {string(raw)}})
	return err
}

func (c *HTTPClient) DefaultSavePath(ctx context.Context) (string, error) {
	data, err := c.post(ctx, "app/defaultSavePath", nil)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(data)), nil
}

// --- Sync ---

func (c *HTTPClient) MainData(ctx context.Context, rid int64) (*MainData, error) {
	var md MainData
	if err := c.postJSONTimeout(ctx, "sync/maindata", url.Values{"rid": {strconv.FormatInt(rid, 10)}}, c.slowTimeout(), &md); err != nil {
		return nil, err
	}
	return &md, nil
}

// --- Torrents ---

func (c *HTTPClient) Torrents(ctx context.Context, f TorrentFilter) ([]TorrentInfo, error) {
	form := url.Values{}
	if f.Filter != "" {
		form.Set("filter", f.Filter)
	}
	if f.Category != nil {
		form.Set("category", *f.Category)
	}
	if f.Tag != nil {
		form.Set("tag", *f.Tag)
	}
	if len(f.Hashes) > 0 {
		form.Set("hashes", joinHashes(f.Hashes))
	}
	if f.Sort != "" {
		form.Set("sort", f.Sort)
	}
	if f.Reverse {
		form.Set("reverse", "true")
	}
	if f.Limit > 0 {
		form.Set("limit", strconv.Itoa(f.Limit))
	}
	if f.Offset != 0 {
		form.Set("offset", strconv.Itoa(f.Offset))
	}
	out := []TorrentInfo{}
	if err := c.postJSON(ctx, "torrents/info", form, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *HTTPClient) Properties(ctx context.Context, hash string) (*TorrentProperties, error) {
	var p TorrentProperties
	if err := c.postJSON(ctx, "torrents/properties", url.Values{"hash": {hash}}, &p); err != nil {
		return nil, err
	}
	if p.Hash == "" {
		p.Hash = hash
	}
	return &p, nil
}

func (c *HTTPClient) Files(ctx context.Context, hash string) ([]TorrentFile, error) {
	out := []TorrentFile{}
	if err := c.postJSONTimeout(ctx, "torrents/files", url.Values{"hash": {hash}}, c.slowTimeout(), &out); err != nil {
		return nil, err
	}
	// WebAPI < 2.8.2 had no index field: the position is the index.
	for i := range out {
		if i > 0 && out[i].Index == 0 {
			out[i].Index = i
		}
	}
	return out, nil
}

func (c *HTTPClient) Trackers(ctx context.Context, hash string) ([]Tracker, error) {
	out := []Tracker{}
	if err := c.postJSON(ctx, "torrents/trackers", url.Values{"hash": {hash}}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *HTTPClient) PieceStates(ctx context.Context, hash string) ([]int, error) {
	out := []int{}
	if err := c.postJSON(ctx, "torrents/pieceStates", url.Values{"hash": {hash}}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *HTTPClient) PieceHashes(ctx context.Context, hash string) ([]string, error) {
	out := []string{}
	if err := c.postJSON(ctx, "torrents/pieceHashes", url.Values{"hash": {hash}}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// addFields returns the form fields of torrents/add (autoTMM is always false).
func addFields(req AddRequest) [][2]string {
	f := [][2]string{{"autoTMM", "false"}}
	add := func(k, v string) { f = append(f, [2]string{k, v}) }
	if len(req.URLs) > 0 {
		add("urls", strings.Join(req.URLs, "\n"))
	}
	if req.SavePath != "" {
		add("savepath", req.SavePath)
	}
	if req.DownloadPath != "" {
		add("downloadPath", req.DownloadPath)
	}
	if req.UseDownloadPath != nil {
		add("useDownloadPath", boolStr(*req.UseDownloadPath))
	}
	if req.Category != "" {
		add("category", req.Category)
	}
	if len(req.Tags) > 0 {
		add("tags", strings.Join(req.Tags, ","))
	}
	add("skip_checking", boolStr(req.SkipChecking))
	add("stopped", boolStr(req.Stopped))
	add("paused", boolStr(req.Stopped))
	if req.StopCondition != "" {
		add("stopCondition", req.StopCondition)
	}
	if req.ContentLayout != "" {
		add("contentLayout", req.ContentLayout)
	}
	if req.Rename != "" {
		add("rename", req.Rename)
	}
	if req.UpLimit > 0 {
		add("upLimit", strconv.FormatInt(req.UpLimit, 10))
	}
	if req.DlLimit > 0 {
		add("dlLimit", strconv.FormatInt(req.DlLimit, 10))
	}
	if req.RatioLimit != nil {
		add("ratioLimit", strconv.FormatFloat(*req.RatioLimit, 'f', -1, 64))
	}
	if req.SeedingTimeLimit != nil {
		add("seedingTimeLimit", strconv.FormatInt(*req.SeedingTimeLimit, 10))
	}
	if req.SequentialDownload {
		add("sequentialDownload", "true")
	}
	if req.FirstLastPiecePrio {
		add("firstLastPiecePrio", "true")
	}
	if req.AddToTopOfQueue {
		add("addToTopOfQueue", "true")
	}
	return f
}

// AddResult is the answer of torrents/add on qBittorrent 5.2+ (WebAPI 2.15): counts and the
// ids of the torrents added (magnets without metadata are pending, without id). Older versions
// answer "Ok.": only Answered false is set.
type AddResult struct {
	Answered        bool     `json:"-"`
	SuccessCount    int      `json:"success_count"`
	FailureCount    int      `json:"failure_count"`
	PendingCount    int      `json:"pending_count"`
	AddedTorrentIDs []string `json:"added_torrent_ids"`
}

func (c *HTTPClient) Add(ctx context.Context, req AddRequest) error {
	_, err := c.AddTorrents(ctx, req)
	return err
}

// AddTorrents is Add returning the detailed answer of qBittorrent 5.2+ (not part of the Client
// interface).
func (c *HTTPClient) AddTorrents(ctx context.Context, req AddRequest) (*AddResult, error) {
	if len(req.Files) == 0 && len(req.URLs) == 0 {
		return nil, fmt.Errorf("qbittorrent: torrents/add: nothing to add")
	}
	fields := addFields(req)
	build := func() (io.Reader, string, error) {
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		for _, f := range req.Files {
			name := f.Filename
			if name == "" {
				name = "upload.torrent"
			}
			h := make(textproto.MIMEHeader)
			h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="torrents"; filename="%s"`, escapeQuotes(name)))
			h.Set("Content-Type", "application/x-bittorrent")
			part, err := w.CreatePart(h)
			if err != nil {
				return nil, "", err
			}
			if _, err := part.Write(f.Data); err != nil {
				return nil, "", err
			}
		}
		for _, kv := range fields {
			if err := w.WriteField(kv[0], kv[1]); err != nil {
				return nil, "", err
			}
		}
		if err := w.Close(); err != nil {
			return nil, "", err
		}
		return &buf, w.FormDataContentType(), nil
	}
	data, err := c.call(ctx, "torrents/add", build, UploadTimeout)
	if err != nil {
		return nil, err
	}
	text := strings.TrimSpace(string(data))
	if text == "Fails." {
		return nil, ErrConflict
	}
	res := &AddResult{}
	if strings.HasPrefix(text, "{") {
		if err := json.Unmarshal(data, res); err != nil {
			return nil, fmt.Errorf("qbittorrent: torrents/add: decode answer: %w", err)
		}
		res.Answered = true
		if res.SuccessCount == 0 && res.PendingCount == 0 && res.FailureCount > 0 {
			return res, ErrConflict
		}
	}
	return res, nil
}

var quoteEscaper = strings.NewReplacer("\\", "\\\\", `"`, "\\\"", "\r", "", "\n", "")

func escapeQuotes(s string) string { return quoteEscaper.Replace(s) }

func (c *HTTPClient) SetFilePriority(ctx context.Context, hash string, indexes []int, priority int) error {
	if len(indexes) == 0 {
		return nil
	}
	ids := make([]string, len(indexes))
	for i, idx := range indexes {
		ids[i] = strconv.Itoa(idx)
	}
	_, err := c.post(ctx, "torrents/filePrio", url.Values{
		"hash": {hash}, "id": {strings.Join(ids, "|")}, "priority": {strconv.Itoa(priority)},
	})
	return err
}

func (c *HTTPClient) hashesAction(ctx context.Context, endpoint string, hashes []string, extra url.Values) error {
	if len(hashes) == 0 {
		return nil
	}
	form := url.Values{"hashes": {joinHashes(hashes)}}
	for k, v := range extra {
		form[k] = v
	}
	_, err := c.post(ctx, endpoint, form)
	return err
}

func (c *HTTPClient) Start(ctx context.Context, hashes []string) error {
	if len(hashes) == 0 {
		return nil
	}
	modern, err := c.apiAtLeast(ctx, startStopMinVersion)
	if err != nil {
		return err
	}
	if modern {
		return c.hashesAction(ctx, "torrents/start", hashes, nil)
	}
	return c.hashesAction(ctx, "torrents/resume", hashes, nil)
}

func (c *HTTPClient) Stop(ctx context.Context, hashes []string) error {
	if len(hashes) == 0 {
		return nil
	}
	modern, err := c.apiAtLeast(ctx, startStopMinVersion)
	if err != nil {
		return err
	}
	if modern {
		return c.hashesAction(ctx, "torrents/stop", hashes, nil)
	}
	return c.hashesAction(ctx, "torrents/pause", hashes, nil)
}

func (c *HTTPClient) Recheck(ctx context.Context, hashes []string) error {
	return c.hashesAction(ctx, "torrents/recheck", hashes, nil)
}

func (c *HTTPClient) Reannounce(ctx context.Context, hashes []string) error {
	return c.hashesAction(ctx, "torrents/reannounce", hashes, nil)
}

func (c *HTTPClient) Delete(ctx context.Context, hashes []string, deleteFiles bool) error {
	return c.hashesAction(ctx, "torrents/delete", hashes, url.Values{"deleteFiles": {boolStr(deleteFiles)}})
}

func (c *HTTPClient) SetCategory(ctx context.Context, hashes []string, category string) error {
	return c.hashesAction(ctx, "torrents/setCategory", hashes, url.Values{"category": {category}})
}

func (c *HTTPClient) AddTags(ctx context.Context, hashes []string, tags []string) error {
	if len(tags) == 0 {
		return nil
	}
	return c.hashesAction(ctx, "torrents/addTags", hashes, url.Values{"tags": {strings.Join(tags, ",")}})
}

func (c *HTTPClient) RemoveTags(ctx context.Context, hashes []string, tags []string) error {
	if len(tags) == 0 {
		return nil
	}
	return c.hashesAction(ctx, "torrents/removeTags", hashes, url.Values{"tags": {strings.Join(tags, ",")}})
}

// ShareLimitActionDefault is the shareLimitAction sent by SetShareLimits: the action of the
// global settings when a limit is reached. qBittorrent 5.2 (WebAPI 2.15) requires the
// parameter; older versions ignore it. GoonHub never sends "RemoveWithContent" (it deletes
// files).
const ShareLimitActionDefault = "Default"

func (c *HTTPClient) SetShareLimits(ctx context.Context, hashes []string, ratioLimit float64, seedingTimeLimit, inactiveSeedingTimeLimit int64) error {
	return c.hashesAction(ctx, "torrents/setShareLimits", hashes, url.Values{
		"ratioLimit":               {strconv.FormatFloat(ratioLimit, 'f', -1, 64)},
		"seedingTimeLimit":         {strconv.FormatInt(seedingTimeLimit, 10)},
		"inactiveSeedingTimeLimit": {strconv.FormatInt(inactiveSeedingTimeLimit, 10)},
		"shareLimitAction":         {ShareLimitActionDefault},
	})
}

func (c *HTTPClient) SetDownloadLimit(ctx context.Context, hashes []string, limit int64) error {
	return c.hashesAction(ctx, "torrents/setDownloadLimit", hashes, url.Values{"limit": {strconv.FormatInt(limit, 10)}})
}

func (c *HTTPClient) SetUploadLimit(ctx context.Context, hashes []string, limit int64) error {
	return c.hashesAction(ctx, "torrents/setUploadLimit", hashes, url.Values{"limit": {strconv.FormatInt(limit, 10)}})
}

func (c *HTTPClient) ToggleSequentialDownload(ctx context.Context, hashes []string) error {
	return c.hashesAction(ctx, "torrents/toggleSequentialDownload", hashes, nil)
}

func (c *HTTPClient) ToggleFirstLastPiecePrio(ctx context.Context, hashes []string) error {
	return c.hashesAction(ctx, "torrents/toggleFirstLastPiecePrio", hashes, nil)
}

func (c *HTTPClient) RenameFile(ctx context.Context, hash, oldPath, newPath string) error {
	_, err := c.post(ctx, "torrents/renameFile", url.Values{"hash": {hash}, "oldPath": {oldPath}, "newPath": {newPath}})
	return err
}

func (c *HTTPClient) RenameFolder(ctx context.Context, hash, oldPath, newPath string) error {
	_, err := c.post(ctx, "torrents/renameFolder", url.Values{"hash": {hash}, "oldPath": {oldPath}, "newPath": {newPath}})
	return err
}

func (c *HTTPClient) ExportTorrent(ctx context.Context, hash string) ([]byte, error) {
	ok, err := c.apiAtLeast(ctx, exportMinVersion)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrUnsupported
	}
	return c.call(ctx, "torrents/export", formBody(url.Values{"hash": {hash}}), c.slowTimeout())
}

// --- Categories and tags ---

func (c *HTTPClient) Categories(ctx context.Context) (map[string]Category, error) {
	out := map[string]Category{}
	if err := c.postJSON(ctx, "torrents/categories", nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *HTTPClient) CreateCategory(ctx context.Context, name, savePath string) error {
	_, err := c.post(ctx, "torrents/createCategory", url.Values{"category": {name}, "savePath": {savePath}})
	return err
}

func (c *HTTPClient) EditCategory(ctx context.Context, name, savePath string) error {
	_, err := c.post(ctx, "torrents/editCategory", url.Values{"category": {name}, "savePath": {savePath}})
	return err
}

func (c *HTTPClient) RemoveCategories(ctx context.Context, names []string) error {
	if len(names) == 0 {
		return nil
	}
	_, err := c.post(ctx, "torrents/removeCategories", url.Values{"categories": {strings.Join(names, "\n")}})
	return err
}

func (c *HTTPClient) Tags(ctx context.Context) ([]string, error) {
	out := []string{}
	if err := c.postJSON(ctx, "torrents/tags", nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *HTTPClient) CreateTags(ctx context.Context, tags []string) error {
	if len(tags) == 0 {
		return nil
	}
	_, err := c.post(ctx, "torrents/createTags", url.Values{"tags": {strings.Join(tags, ",")}})
	return err
}

func (c *HTTPClient) DeleteTags(ctx context.Context, tags []string) error {
	if len(tags) == 0 {
		return nil
	}
	_, err := c.post(ctx, "torrents/deleteTags", url.Values{"tags": {strings.Join(tags, ",")}})
	return err
}

// --- Transfer ---

func (c *HTTPClient) TransferInfo(ctx context.Context) (*TransferInfo, error) {
	var t TransferInfo
	if err := c.postJSON(ctx, "transfer/info", nil, &t); err != nil {
		return nil, err
	}
	return &t, nil
}

func (c *HTTPClient) SpeedLimitsMode(ctx context.Context) (bool, error) {
	data, err := c.post(ctx, "transfer/speedLimitsMode", nil)
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(string(data)) == "1", nil
}

func (c *HTTPClient) ToggleSpeedLimitsMode(ctx context.Context) error {
	_, err := c.post(ctx, "transfer/toggleSpeedLimitsMode", nil)
	return err
}

func (c *HTTPClient) number(ctx context.Context, endpoint string) (int64, error) {
	data, err := c.post(ctx, endpoint, nil)
	if err != nil {
		return 0, err
	}
	n, err := strconv.ParseInt(strings.TrimSpace(string(data)), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("qbittorrent: %s: decode answer: %w", endpoint, err)
	}
	return n, nil
}

func (c *HTTPClient) GlobalDownloadLimit(ctx context.Context) (int64, error) {
	return c.number(ctx, "transfer/downloadLimit")
}

func (c *HTTPClient) GlobalUploadLimit(ctx context.Context) (int64, error) {
	return c.number(ctx, "transfer/uploadLimit")
}

func (c *HTTPClient) SetGlobalDownloadLimit(ctx context.Context, limit int64) error {
	_, err := c.post(ctx, "transfer/setDownloadLimit", url.Values{"limit": {strconv.FormatInt(limit, 10)}})
	return err
}

func (c *HTTPClient) SetGlobalUploadLimit(ctx context.Context, limit int64) error {
	_, err := c.post(ctx, "transfer/setUploadLimit", url.Values{"limit": {strconv.FormatInt(limit, 10)}})
	return err
}

// --- RSS ---

func (c *HTTPClient) RSSItems(ctx context.Context, withData bool) (map[string]json.RawMessage, error) {
	out := map[string]json.RawMessage{}
	if err := c.postJSONTimeout(ctx, "rss/items", url.Values{"withData": {boolStr(withData)}}, c.slowTimeout(), &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *HTTPClient) RSSAddFeed(ctx context.Context, feedURL, path string) error {
	_, err := c.post(ctx, "rss/addFeed", url.Values{"url": {feedURL}, "path": {path}})
	return err
}

func (c *HTTPClient) RSSRemoveItem(ctx context.Context, path string) error {
	_, err := c.post(ctx, "rss/removeItem", url.Values{"path": {path}})
	return err
}

func (c *HTTPClient) RSSRefreshItem(ctx context.Context, path string) error {
	_, err := c.post(ctx, "rss/refreshItem", url.Values{"itemPath": {path}})
	return err
}

func (c *HTTPClient) RSSRules(ctx context.Context) (map[string]RSSRule, error) {
	out := map[string]RSSRule{}
	if err := c.postJSON(ctx, "rss/rules", nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *HTTPClient) RSSSetRule(ctx context.Context, name string, rule RSSRule) error {
	def, err := json.Marshal(rule)
	if err != nil {
		return fmt.Errorf("qbittorrent: encode RSS rule: %w", err)
	}
	_, err = c.post(ctx, "rss/setRule", url.Values{"ruleName": {name}, "ruleDef": {string(def)}})
	return err
}

func (c *HTTPClient) RSSRemoveRule(ctx context.Context, name string) error {
	_, err := c.post(ctx, "rss/removeRule", url.Values{"ruleName": {name}})
	return err
}

func (c *HTTPClient) RSSMatchingArticles(ctx context.Context, ruleName string) (map[string][]string, error) {
	out := map[string][]string{}
	if err := c.postJSON(ctx, "rss/matchingArticles", url.Values{"ruleName": {ruleName}}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// --- Log ---

func (c *HTTPClient) Log(ctx context.Context, lastKnownID int64) ([]LogEntry, error) {
	out := []LogEntry{}
	err := c.postJSON(ctx, "log/main", url.Values{
		"normal": {"true"}, "info": {"true"}, "warning": {"true"}, "critical": {"true"},
		"last_known_id": {strconv.FormatInt(lastKnownID, 10)},
	}, &out)
	if err != nil {
		return nil, err
	}
	return out, nil
}
