// Package qbtfake is an in-memory fake of the qBittorrent WebAPI v2 on an httptest server,
// for the unit tests of the qbittorrent client, of the core torrent services and of the
// torrent features (docs/TORRENTS.md, "Testing").
//
// It answers like qBittorrent: "Ok."/"Fails." on login, 403 without a session, 404 for an
// unknown hash on the per-torrent read endpoints, 409 for invalid arguments, torrents/start
// and stop only for WebAPI >= 2.11 (resume and pause before). sync/maindata implements the
// rid protocol: per-rid snapshots, incremental answers with only the changed fields.
//
// The fake does not parse .torrent files: a test that adds a torrent registers it itself,
// usually from the OnAdd hook (SetOnAdd) or with AddTorrent.
package qbtfake

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"goonhub/internal/infrastructure/qbittorrent"
)

// Default credentials and versions of the fake.
const (
	DefaultUsername      = "admin"
	DefaultPassword      = "adminadmin"
	DefaultWebAPIVersion = "2.11.4"
	DefaultVersion       = "v5.1.2"
	// SessionCookie is the name of the session cookie the fake sets.
	SessionCookie = "SID"
)

// maxSnapshots bounds the sync/maindata snapshots kept (older rids get a full update).
const maxSnapshots = 64

// Call is one request received by the fake (password redacted).
type Call struct {
	Endpoint string
	Form     url.Values
}

// AddCall is one torrents/add request.
type AddCall struct {
	Files []qbittorrent.AddTorrentFile
	URLs  []string
	// Form holds the other fields (savepath, category, tags, stopped, paused, autoTMM...)
	Form url.Values
}

// DeleteCall is one torrents/delete request.
type DeleteCall struct {
	Hashes      []string
	DeleteFiles bool
}

// Option configures the fake.
type Option func(*Server)

// WithCredentials sets the WebUI credentials.
func WithCredentials(username, password string) Option {
	return func(s *Server) { s.username, s.password = username, password }
}

// WithWebAPIVersion sets the WebAPI version ("2.9.3" makes it a qBittorrent 4.x: pause and
// resume instead of stop and start).
func WithWebAPIVersion(v string) Option {
	return func(s *Server) { s.webapi = v }
}

// WithVersion sets the application version (app/version).
func WithVersion(v string) Option {
	return func(s *Server) { s.version = v }
}

// WithAuthBypass disables authentication (like "bypass authentication for clients on
// localhost / whitelisted subnets").
func WithAuthBypass() Option {
	return func(s *Server) { s.bypass = true }
}

// WithQBittorrent52 answers like qBittorrent 5.2: auth/login 204 with an empty body and the
// cookie QBT_SID_<port>, 401 "Unauthorized" on bad credentials (before: 200 "Ok." with the
// cookie SID, 200 "Fails."); torrents/add a JSON summary (success_count, pending_count,
// failure_count, added_torrent_ids: empty, the fake does not parse torrents), 409 when the
// OnAdd hook fails (before: "Ok." / "Fails.").
func WithQBittorrent52() Option {
	return func(s *Server) { s.login52 = true }
}

type torrentState struct {
	info        qbittorrent.TorrentInfo
	files       []qbittorrent.TorrentFile
	trackers    []qbittorrent.Tracker
	props       qbittorrent.TorrentProperties
	pieceStates []int
	pieceHashes []string
	metainfo    []byte
}

type snapshot struct {
	torrents   map[string]map[string]json.RawMessage
	categories map[string]qbittorrent.Category
	tags       map[string]bool
	server     map[string]json.RawMessage
	trackers   map[string][]string
}

// Server is the fake. Safe for concurrent use.
type Server struct {
	t   testing.TB
	srv *httptest.Server

	mu       sync.Mutex
	username string
	password string
	webapi   string
	version  string
	bypass   bool
	login52  bool
	sessions map[string]bool
	logins   int

	torrents   map[string]*torrentState
	categories map[string]qbittorrent.Category
	tags       map[string]bool
	prefs      map[string]any
	server     qbittorrent.ServerState
	globalDl   int64
	globalUl   int64
	rssItems   map[string]any
	rssRules   map[string]qbittorrent.RSSRule
	rssMatches map[string]map[string][]string
	logs       []qbittorrent.LogEntry

	calls    []Call
	added    []AddCall
	deleted  []DeleteCall
	failNext map[string]int
	onAdd    func(AddCall) error

	delays      map[string]time.Duration
	inFlight    int
	maxInFlight int

	rid       int64
	snapshots map[int64]snapshot
}

// New starts a fake qBittorrent; it is closed at the end of the test.
func New(t testing.TB, opts ...Option) *Server {
	s := &Server{
		t:          t,
		username:   DefaultUsername,
		password:   DefaultPassword,
		webapi:     DefaultWebAPIVersion,
		version:    DefaultVersion,
		sessions:   map[string]bool{},
		torrents:   map[string]*torrentState{},
		categories: map[string]qbittorrent.Category{},
		tags:       map[string]bool{},
		prefs: map[string]any{
			"save_path":            "/downloads",
			"dht":                  false,
			"max_active_downloads": 3,
			"disk_io_type":         0,
		},
		rssItems:   map[string]any{},
		rssRules:   map[string]qbittorrent.RSSRule{},
		rssMatches: map[string]map[string][]string{},
		failNext:   map[string]int{},
		delays:     map[string]time.Duration{},
		snapshots:  map[int64]snapshot{},
	}
	s.server.ConnectionStatus = "connected"
	s.server.FreeSpaceOnDisk = 1 << 40
	for _, o := range opts {
		o(s)
	}
	s.srv = httptest.NewServer(http.HandlerFunc(s.handle))
	if t != nil {
		t.Cleanup(s.srv.Close)
	}
	return s
}

// URL is the base URL of the fake WebUI.
func (s *Server) URL() string { return s.srv.URL }

// Close stops the server (further requests fail as unreachable).
func (s *Server) Close() { s.srv.Close() }

// Logins counts the successful logins.
func (s *Server) Logins() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.logins
}

// --- test mutators ---

// AddTorrent registers a torrent (replaces one with the same hash). Hash is required; file
// indexes are set from their position when all are zero.
func (s *Server) AddTorrent(info qbittorrent.TorrentInfo, files []qbittorrent.TorrentFile, trackers []qbittorrent.Tracker) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if info.Hash == "" {
		panic("qbtfake: AddTorrent without a hash")
	}
	files = cloneFiles(files)
	for i := range files {
		files[i].Index = i
	}
	if info.State == "" {
		info.State = qbittorrent.StateStoppedDL
	}
	if info.Tags != "" {
		for _, tag := range qbittorrent.SplitTags(info.Tags) {
			s.tags[tag] = true
		}
	}
	st := &torrentState{info: info, files: files, trackers: append([]qbittorrent.Tracker(nil), trackers...)}
	st.props = qbittorrent.TorrentProperties{
		Hash: info.Hash, Name: info.Name, SavePath: info.SavePath, TotalSize: info.TotalSize,
		InfohashV1: info.InfohashV1, InfohashV2: info.InfohashV2, IsPrivate: info.Private,
		AdditionDate: info.AddedOn, CompletionDate: info.CompletionOn, Comment: info.Comment,
		HasMetadata: true,
	}
	s.torrents[info.Hash] = st
}

// UpdateTorrent changes a torrent in place (no-op for an unknown hash).
func (s *Server) UpdateTorrent(hash string, fn func(*qbittorrent.TorrentInfo)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if st, ok := s.torrents[hash]; ok {
		fn(&st.info)
	}
}

// SetFiles replaces the files of a torrent.
func (s *Server) SetFiles(hash string, files []qbittorrent.TorrentFile) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if st, ok := s.torrents[hash]; ok {
		st.files = cloneFiles(files)
	}
}

// UpdateFiles changes the files of a torrent in place.
func (s *Server) UpdateFiles(hash string, fn func([]qbittorrent.TorrentFile)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if st, ok := s.torrents[hash]; ok {
		fn(st.files)
	}
}

// SetProperties changes the torrents/properties answer of a torrent.
func (s *Server) SetProperties(hash string, fn func(*qbittorrent.TorrentProperties)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if st, ok := s.torrents[hash]; ok {
		fn(&st.props)
	}
}

// SetTrackers replaces the trackers of a torrent.
func (s *Server) SetTrackers(hash string, trackers []qbittorrent.Tracker) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if st, ok := s.torrents[hash]; ok {
		st.trackers = append([]qbittorrent.Tracker(nil), trackers...)
	}
}

// SetPieces sets the torrents/pieceStates and pieceHashes answers of a torrent.
func (s *Server) SetPieces(hash string, states []int, hashes []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if st, ok := s.torrents[hash]; ok {
		st.pieceStates = append([]int(nil), states...)
		st.pieceHashes = append([]string(nil), hashes...)
	}
}

// SetMetainfo sets what torrents/export returns for a torrent.
func (s *Server) SetMetainfo(hash string, data []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if st, ok := s.torrents[hash]; ok {
		st.metainfo = append([]byte(nil), data...)
	}
}

// RemoveTorrent removes a torrent (as if deleted from another client).
func (s *Server) RemoveTorrent(hash string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.torrents, hash)
}

// Torrent returns a copy of a torrent, false when unknown.
func (s *Server) Torrent(hash string) (qbittorrent.TorrentInfo, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, ok := s.torrents[hash]
	if !ok {
		return qbittorrent.TorrentInfo{}, false
	}
	return st.info, true
}

// Files returns a copy of the files of a torrent.
func (s *Server) Files(hash string) []qbittorrent.TorrentFile {
	s.mu.Lock()
	defer s.mu.Unlock()
	if st, ok := s.torrents[hash]; ok {
		return cloneFiles(st.files)
	}
	return nil
}

// Hashes returns the hashes of the torrents, sorted.
func (s *Server) Hashes() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, 0, len(s.torrents))
	for h := range s.torrents {
		out = append(out, h)
	}
	sort.Strings(out)
	return out
}

// SetCategory adds or replaces a category.
func (s *Server) SetCategory(name, savePath string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.categories[name] = qbittorrent.Category{Name: name, SavePath: savePath}
}

// SetServerState changes the server state (transfer info, free space...).
func (s *Server) SetServerState(fn func(*qbittorrent.ServerState)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(&s.server)
}

// SetPreference sets one preference.
func (s *Server) SetPreference(key string, value any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.prefs[key] = value
}

// Preferences returns a copy of the preferences.
func (s *Server) Preferences() map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]any, len(s.prefs))
	for k, v := range s.prefs {
		out[k] = v
	}
	return out
}

// SetRSSItems replaces the rss/items answer (a tree of folders and feeds).
func (s *Server) SetRSSItems(items map[string]any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rssItems = items
}

// RSSRules returns a copy of the RSS rules.
func (s *Server) RSSRules() map[string]qbittorrent.RSSRule {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]qbittorrent.RSSRule, len(s.rssRules))
	for k, v := range s.rssRules {
		out[k] = v
	}
	return out
}

// SetMatchingArticles sets the rss/matchingArticles answer of a rule.
func (s *Server) SetMatchingArticles(rule string, matches map[string][]string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rssMatches[rule] = matches
}

// AddLog appends a log/main entry (its ID is assigned).
func (s *Server) AddLog(entry qbittorrent.LogEntry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry.ID = int64(len(s.logs))
	s.logs = append(s.logs, entry)
}

// SetOnAdd sets the hook called for each torrents/add (outside the fake's lock: it may call
// AddTorrent). A non-nil error makes the fake answer "Fails.".
func (s *Server) SetOnAdd(fn func(AddCall) error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onAdd = fn
}

// Restart simulates a qBittorrent restart: sessions are dropped and the sync rids forgotten
// (the next maindata is a full update). Torrents are kept.
func (s *Server) Restart() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions = map[string]bool{}
	s.snapshots = map[int64]snapshot{}
	s.rid = 0
}

// ExpireSessions drops the sessions (next request answered 403).
func (s *Server) ExpireSessions() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions = map[string]bool{}
}

// SetCredentials changes the WebUI credentials (existing sessions stay valid).
func (s *Server) SetCredentials(username, password string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.username, s.password = username, password
}

// FailNext makes the next request to the endpoint ("torrents/add", "auth/login"...) answer
// the status.
func (s *Server) FailNext(endpoint string, status int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failNext[endpoint] = status
}

// SetDelay makes every request to the endpoint ("sync/maindata", "torrents/files"...; "*"
// for every endpoint) wait d before being answered (a slow qBittorrent). 0 removes it.
func (s *Server) SetDelay(endpoint string, d time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if d <= 0 {
		delete(s.delays, endpoint)
		return
	}
	s.delays[endpoint] = d
}

// MaxInFlight is the largest number of requests the fake answered at the same time.
func (s *Server) MaxInFlight() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.maxInFlight
}

// Calls returns the requests received, in order.
func (s *Server) Calls() []Call {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Call(nil), s.calls...)
}

// CallsTo returns the requests received by one endpoint.
func (s *Server) CallsTo(endpoint string) []Call {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Call
	for _, c := range s.calls {
		if c.Endpoint == endpoint {
			out = append(out, c)
		}
	}
	return out
}

// Added returns the torrents/add requests received.
func (s *Server) Added() []AddCall {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]AddCall(nil), s.added...)
}

// Deleted returns the torrents/delete requests received.
func (s *Server) Deleted() []DeleteCall {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]DeleteCall(nil), s.deleted...)
}

func cloneFiles(files []qbittorrent.TorrentFile) []qbittorrent.TorrentFile {
	out := make([]qbittorrent.TorrentFile, len(files))
	for i, f := range files {
		f.PieceRange = append([]int(nil), f.PieceRange...)
		out[i] = f
	}
	return out
}

// --- HTTP ---

func (s *Server) handle(w http.ResponseWriter, r *http.Request) {
	endpoint := strings.TrimPrefix(r.URL.Path, "/api/v2/")
	s.mu.Lock()
	s.inFlight++
	s.maxInFlight = max(s.maxInFlight, s.inFlight)
	delay := s.delays[endpoint]
	if d, ok := s.delays["*"]; ok && d > delay {
		delay = d
	}
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.inFlight--
		s.mu.Unlock()
	}()
	if delay > 0 {
		select {
		case <-time.After(delay):
		case <-r.Context().Done():
			return
		}
	}
	var add *AddCall
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		if err := r.ParseMultipartForm(64 << 20); err != nil {
			http.Error(w, "bad multipart", http.StatusBadRequest)
			return
		}
		add = &AddCall{Form: url.Values{}}
		for k, v := range r.MultipartForm.Value {
			if k == "urls" {
				for _, line := range v {
					for _, u := range strings.Split(line, "\n") {
						if u = strings.TrimSpace(u); u != "" {
							add.URLs = append(add.URLs, u)
						}
					}
				}
				continue
			}
			add.Form[k] = append([]string(nil), v...)
		}
		for _, fh := range r.MultipartForm.File["torrents"] {
			f, err := fh.Open()
			if err != nil {
				http.Error(w, "bad file", http.StatusBadRequest)
				return
			}
			data, err := io.ReadAll(f)
			_ = f.Close()
			if err != nil {
				http.Error(w, "bad file", http.StatusBadRequest)
				return
			}
			add.Files = append(add.Files, qbittorrent.AddTorrentFile{Filename: fh.Filename, Data: data})
		}
	} else if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	form := url.Values{}
	if add != nil {
		for k, v := range add.Form {
			form[k] = v
		}
		if len(add.URLs) > 0 {
			form.Set("urls", strings.Join(add.URLs, "\n"))
		}
	} else {
		for k, v := range r.Form {
			form[k] = append([]string(nil), v...)
		}
	}
	recorded := url.Values{}
	for k, v := range form {
		recorded[k] = v
	}
	if recorded.Has("password") {
		recorded.Set("password", "REDACTED")
	}

	s.mu.Lock()
	s.calls = append(s.calls, Call{Endpoint: endpoint, Form: recorded})
	if status, ok := s.failNext[endpoint]; ok {
		delete(s.failNext, endpoint)
		s.mu.Unlock()
		http.Error(w, http.StatusText(status), status)
		return
	}
	if endpoint == "auth/login" {
		s.login(w, form)
		s.mu.Unlock()
		return
	}
	if !s.bypass {
		c, err := r.Cookie(s.cookieName())
		if err != nil || !s.sessions[c.Value] {
			s.mu.Unlock()
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
	}
	if endpoint == "torrents/add" {
		if add == nil {
			add = &AddCall{Form: form}
			if u := form.Get("urls"); u != "" {
				add.URLs = strings.Split(u, "\n")
			}
		}
		s.added = append(s.added, *add)
		hook := s.onAdd
		modern52 := s.login52
		s.mu.Unlock()
		if len(add.Files) == 0 && len(add.URLs) == 0 {
			http.Error(w, "torrent file is not valid", http.StatusUnsupportedMediaType)
			return
		}
		if hook != nil {
			if err := hook(*add); err != nil {
				if modern52 {
					http.Error(w, "Conflict", http.StatusConflict)
					return
				}
				writeText(w, "Fails.")
				return
			}
		}
		if modern52 {
			writeJSON(w, map[string]any{
				"success_count": len(add.Files) + len(add.URLs), "pending_count": 0, "failure_count": 0,
				"added_torrent_ids": []string{},
			})
			return
		}
		writeText(w, "Ok.")
		return
	}
	defer s.mu.Unlock()
	s.dispatch(w, endpoint, form)
}

func (s *Server) login(w http.ResponseWriter, form url.Values) {
	if form.Get("username") != s.username || form.Get("password") != s.password {
		if s.login52 {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
		writeText(w, "Fails.")
		return
	}
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	sid := hex.EncodeToString(b)
	s.sessions[sid] = true
	s.logins++
	http.SetCookie(w, &http.Cookie{Name: s.cookieName(), Value: sid, Path: "/", HttpOnly: true})
	if s.login52 {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeText(w, "Ok.")
}

// cookieName is the session cookie: SID, or QBT_SID_<port> with WithQBittorrent52.
func (s *Server) cookieName() string {
	if !s.login52 {
		return SessionCookie
	}
	u, err := url.Parse(s.srv.URL)
	if err != nil {
		return SessionCookie
	}
	return "QBT_SID_" + u.Port()
}

func writeText(w http.ResponseWriter, text string) {
	w.Header().Set("Content-Type", "text/plain; charset=UTF-8")
	_, _ = io.WriteString(w, text)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) modern() bool {
	return qbittorrent.CompareVersions(s.webapi, "2.11.0") >= 0
}

// targets resolves the hashes parameter ("all" or a | list) to the known torrents.
func (s *Server) targets(form url.Values) []*torrentState {
	raw := form.Get("hashes")
	var out []*torrentState
	if raw == "all" {
		for _, h := range sortedKeys(s.torrents) {
			out = append(out, s.torrents[h])
		}
		return out
	}
	for _, h := range strings.Split(raw, "|") {
		if st, ok := s.torrents[strings.ToLower(strings.TrimSpace(h))]; ok {
			out = append(out, st)
		} else if st, ok := s.torrents[strings.TrimSpace(h)]; ok {
			out = append(out, st)
		}
	}
	return out
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func (s *Server) stoppedState(st *torrentState) string {
	done := st.info.Progress >= 1
	switch {
	case s.modern() && done:
		return qbittorrent.StateStoppedUP
	case s.modern():
		return qbittorrent.StateStoppedDL
	case done:
		return qbittorrent.StatePausedUP
	default:
		return qbittorrent.StatePausedDL
	}
}

func runningState(st *torrentState) string {
	if st.info.Progress >= 1 {
		return qbittorrent.StateStalledUP
	}
	return qbittorrent.StateStalledDL
}

func (s *Server) torrentByHash(w http.ResponseWriter, form url.Values) *torrentState {
	st, ok := s.torrents[strings.ToLower(form.Get("hash"))]
	if !ok {
		st, ok = s.torrents[form.Get("hash")]
	}
	if !ok {
		http.Error(w, "Not Found", http.StatusNotFound)
		return nil
	}
	return st
}

func (s *Server) dispatch(w http.ResponseWriter, endpoint string, form url.Values) {
	switch endpoint {
	case "app/version":
		writeText(w, s.version)
	case "app/webapiVersion":
		writeText(w, s.webapi)
	case "app/preferences":
		writeJSON(w, s.prefs)
	case "app/setPreferences":
		var prefs map[string]any
		if err := json.Unmarshal([]byte(form.Get("json")), &prefs); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		for k, v := range prefs {
			s.prefs[k] = v
		}
	case "app/defaultSavePath":
		p, _ := s.prefs["save_path"].(string)
		writeText(w, p)
	case "sync/maindata":
		rid, _ := strconv.ParseInt(form.Get("rid"), 10, 64)
		writeJSON(w, s.mainData(rid))
	case "torrents/info":
		s.info(w, form)
	case "torrents/properties":
		if st := s.torrentByHash(w, form); st != nil {
			p := st.props
			p.TotalUploaded, p.TotalDownloaded = st.info.Uploaded, st.info.Downloaded
			p.ShareRatio, p.SeedingTime = st.info.Ratio, st.info.SeedingTime
			p.UpSpeed, p.DlSpeed, p.Eta = st.info.UpSpeed, st.info.DlSpeed, st.info.Eta
			writeJSON(w, p)
		}
	case "torrents/files":
		if st := s.torrentByHash(w, form); st != nil {
			writeJSON(w, st.files)
		}
	case "torrents/trackers":
		if st := s.torrentByHash(w, form); st != nil {
			out := st.trackers
			if out == nil {
				out = []qbittorrent.Tracker{}
			}
			writeJSON(w, out)
		}
	case "torrents/pieceStates":
		if st := s.torrentByHash(w, form); st != nil {
			out := st.pieceStates
			if out == nil {
				out = []int{}
			}
			writeJSON(w, out)
		}
	case "torrents/pieceHashes":
		if st := s.torrentByHash(w, form); st != nil {
			out := st.pieceHashes
			if out == nil {
				out = []string{}
			}
			writeJSON(w, out)
		}
	case "torrents/export":
		if st := s.torrentByHash(w, form); st != nil {
			if st.metainfo == nil {
				http.Error(w, "no metadata", http.StatusConflict)
				return
			}
			w.Header().Set("Content-Type", "application/x-bittorrent")
			_, _ = w.Write(st.metainfo)
		}
	case "torrents/filePrio":
		s.filePrio(w, form)
	case "torrents/start", "torrents/stop":
		if !s.modern() {
			http.Error(w, "Not Found", http.StatusNotFound)
			return
		}
		s.startStop(form, endpoint == "torrents/start")
	case "torrents/resume", "torrents/pause":
		if s.modern() {
			http.Error(w, "Not Found", http.StatusNotFound)
			return
		}
		s.startStop(form, endpoint == "torrents/resume")
	case "torrents/recheck", "torrents/reannounce":
		// recorded only
	case "torrents/delete":
		var hashes []string
		for _, st := range s.targets(form) {
			hashes = append(hashes, st.info.Hash)
			delete(s.torrents, st.info.Hash)
		}
		s.deleted = append(s.deleted, DeleteCall{Hashes: hashes, DeleteFiles: form.Get("deleteFiles") == "true"})
	case "torrents/setCategory":
		cat := form.Get("category")
		if _, ok := s.categories[cat]; cat != "" && !ok {
			http.Error(w, "Incorrect category name", http.StatusConflict)
			return
		}
		for _, st := range s.targets(form) {
			st.info.Category = cat
		}
	case "torrents/addTags", "torrents/removeTags":
		tags := qbittorrent.SplitTags(form.Get("tags"))
		for _, st := range s.targets(form) {
			st.info.Tags = editTags(st.info.Tags, tags, endpoint == "torrents/addTags")
		}
		if endpoint == "torrents/addTags" {
			for _, t := range tags {
				s.tags[t] = true
			}
		}
	case "torrents/setShareLimits":
		ratio, err1 := strconv.ParseFloat(form.Get("ratioLimit"), 64)
		seed, err2 := strconv.ParseInt(form.Get("seedingTimeLimit"), 10, 64)
		if err1 != nil || err2 != nil {
			http.Error(w, "Bad Request", http.StatusBadRequest)
			return
		}
		inactive, _ := strconv.ParseInt(form.Get("inactiveSeedingTimeLimit"), 10, 64)
		for _, st := range s.targets(form) {
			st.info.RatioLimit, st.info.SeedingTimeLimit, st.info.InactiveSeedingTimeLimit = ratio, seed, inactive
		}
	case "torrents/setDownloadLimit", "torrents/setUploadLimit":
		limit, _ := strconv.ParseInt(form.Get("limit"), 10, 64)
		for _, st := range s.targets(form) {
			if endpoint == "torrents/setDownloadLimit" {
				st.info.DlLimit = limit
			} else {
				st.info.UpLimit = limit
			}
		}
	case "torrents/toggleSequentialDownload":
		for _, st := range s.targets(form) {
			st.info.SeqDl = !st.info.SeqDl
		}
	case "torrents/toggleFirstLastPiecePrio":
		for _, st := range s.targets(form) {
			st.info.FLPiecePrio = !st.info.FLPiecePrio
		}
	case "torrents/renameFile", "torrents/renameFolder":
		s.rename(w, form, endpoint == "torrents/renameFolder")
	case "torrents/categories":
		writeJSON(w, s.categories)
	case "torrents/createCategory", "torrents/editCategory":
		name := form.Get("category")
		if strings.TrimSpace(name) == "" {
			http.Error(w, "Category name cannot be empty", http.StatusBadRequest)
			return
		}
		_, exists := s.categories[name]
		if endpoint == "torrents/createCategory" && exists || endpoint == "torrents/editCategory" && !exists {
			http.Error(w, "Conflict", http.StatusConflict)
			return
		}
		s.categories[name] = qbittorrent.Category{Name: name, SavePath: form.Get("savePath")}
	case "torrents/removeCategories":
		for _, name := range strings.Split(form.Get("categories"), "\n") {
			delete(s.categories, name)
			for _, st := range s.torrents {
				if st.info.Category == name {
					st.info.Category = ""
				}
			}
		}
	case "torrents/tags":
		writeJSON(w, sortedKeys(s.tags))
	case "torrents/createTags":
		for _, t := range qbittorrent.SplitTags(form.Get("tags")) {
			s.tags[t] = true
		}
	case "torrents/deleteTags":
		tags := qbittorrent.SplitTags(form.Get("tags"))
		for _, t := range tags {
			delete(s.tags, t)
		}
		for _, st := range s.torrents {
			st.info.Tags = editTags(st.info.Tags, tags, false)
		}
	case "transfer/info":
		writeJSON(w, s.server.TransferInfo)
	case "transfer/speedLimitsMode":
		if s.server.UseAltSpeedLimits {
			writeText(w, "1")
		} else {
			writeText(w, "0")
		}
	case "transfer/toggleSpeedLimitsMode":
		s.server.UseAltSpeedLimits = !s.server.UseAltSpeedLimits
	case "transfer/downloadLimit":
		writeText(w, strconv.FormatInt(s.globalDl, 10))
	case "transfer/uploadLimit":
		writeText(w, strconv.FormatInt(s.globalUl, 10))
	case "transfer/setDownloadLimit":
		s.globalDl, _ = strconv.ParseInt(form.Get("limit"), 10, 64)
		s.server.DlRateLimit = s.globalDl
	case "transfer/setUploadLimit":
		s.globalUl, _ = strconv.ParseInt(form.Get("limit"), 10, 64)
		s.server.UpRateLimit = s.globalUl
	case "rss/items":
		if form.Get("withData") == "true" {
			writeJSON(w, s.rssItems)
		} else {
			writeJSON(w, rssWithoutData(s.rssItems))
		}
	case "rss/addFeed":
		path := form.Get("path")
		if path == "" {
			path = form.Get("url")
		}
		if _, ok := s.rssItems[path]; ok {
			http.Error(w, "Conflict", http.StatusConflict)
			return
		}
		s.rssItems[path] = map[string]any{"uid": path, "url": form.Get("url")}
	case "rss/removeItem":
		if _, ok := s.rssItems[form.Get("path")]; !ok {
			http.Error(w, "Conflict", http.StatusConflict)
			return
		}
		delete(s.rssItems, form.Get("path"))
	case "rss/refreshItem":
		// recorded only
	case "rss/rules":
		writeJSON(w, s.rssRules)
	case "rss/setRule":
		var rule qbittorrent.RSSRule
		if err := json.Unmarshal([]byte(form.Get("ruleDef")), &rule); err != nil {
			http.Error(w, "bad rule", http.StatusBadRequest)
			return
		}
		s.rssRules[form.Get("ruleName")] = rule
	case "rss/removeRule":
		delete(s.rssRules, form.Get("ruleName"))
	case "rss/matchingArticles":
		out := s.rssMatches[form.Get("ruleName")]
		if out == nil {
			out = map[string][]string{}
		}
		writeJSON(w, out)
	case "log/main":
		last, err := strconv.ParseInt(form.Get("last_known_id"), 10, 64)
		if err != nil {
			last = -1
		}
		out := []qbittorrent.LogEntry{}
		for _, e := range s.logs {
			if e.ID > last {
				out = append(out, e)
			}
		}
		writeJSON(w, out)
	default:
		http.Error(w, "Not Found", http.StatusNotFound)
	}
}

// rssWithoutData is the rss/items tree as qBittorrent answers it with withData=false: the
// feeds with their uid and url only.
func rssWithoutData(items map[string]any) map[string]any {
	out := make(map[string]any, len(items))
	for name, v := range items {
		obj, ok := v.(map[string]any)
		if !ok {
			continue
		}
		if _, feed := obj["url"]; feed {
			out[name] = map[string]any{"uid": obj["uid"], "url": obj["url"]}
			continue
		}
		out[name] = rssWithoutData(obj)
	}
	return out
}

func editTags(current string, tags []string, add bool) string {
	have := qbittorrent.SplitTags(current)
	set := map[string]bool{}
	for _, t := range have {
		set[t] = true
	}
	for _, t := range tags {
		if add {
			set[t] = true
		} else {
			delete(set, t)
		}
	}
	return strings.Join(sortedKeys(set), ", ")
}

func (s *Server) info(w http.ResponseWriter, form url.Values) {
	var hashes map[string]bool
	if raw := form.Get("hashes"); raw != "" {
		hashes = map[string]bool{}
		for _, h := range strings.Split(raw, "|") {
			hashes[strings.ToLower(h)] = true
		}
	}
	out := []qbittorrent.TorrentInfo{}
	for _, h := range sortedKeys(s.torrents) {
		st := s.torrents[h]
		if hashes != nil && !hashes[strings.ToLower(h)] {
			continue
		}
		if form.Has("category") && st.info.Category != form.Get("category") {
			continue
		}
		if form.Has("tag") {
			tag := form.Get("tag")
			tags := qbittorrent.SplitTags(st.info.Tags)
			if tag == "" && len(tags) > 0 || tag != "" && !contains(tags, tag) {
				continue
			}
		}
		if !matchesFilter(st.info, form.Get("filter")) {
			continue
		}
		out = append(out, st.info)
	}
	if offset, _ := strconv.Atoi(form.Get("offset")); offset > 0 {
		if offset > len(out) {
			offset = len(out)
		}
		out = out[offset:]
	}
	if limit, _ := strconv.Atoi(form.Get("limit")); limit > 0 && limit < len(out) {
		out = out[:limit]
	}
	writeJSON(w, out)
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func matchesFilter(t qbittorrent.TorrentInfo, filter string) bool {
	stopped := strings.HasPrefix(t.State, "stopped") || strings.HasPrefix(t.State, "paused")
	switch filter {
	case "", "all":
		return true
	case "completed", "seeding":
		return t.Progress >= 1 && (filter == "completed" || !stopped)
	case "downloading":
		return t.Progress < 1 && !stopped
	case "stopped", "paused":
		return stopped
	case "running", "resumed":
		return !stopped
	case "errored":
		return t.State == qbittorrent.StateError || t.State == qbittorrent.StateMissingFiles
	}
	return true
}

func (s *Server) filePrio(w http.ResponseWriter, form url.Values) {
	st := s.torrentByHash(w, form)
	if st == nil {
		return
	}
	prio, err := strconv.Atoi(form.Get("priority"))
	if err != nil || (prio != 0 && prio != 1 && prio != 6 && prio != 7) {
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}
	var ids []int
	for _, raw := range strings.Split(form.Get("id"), "|") {
		id, err := strconv.Atoi(raw)
		if err != nil || id < 0 || id >= len(st.files) {
			http.Error(w, "File IDs must be integers", http.StatusConflict)
			return
		}
		ids = append(ids, id)
	}
	for _, id := range ids {
		st.files[id].Priority = prio
	}
}

func (s *Server) startStop(form url.Values, start bool) {
	for _, st := range s.targets(form) {
		if start {
			st.info.State = runningState(st)
		} else {
			st.info.State = s.stoppedState(st)
		}
	}
}

func (s *Server) rename(w http.ResponseWriter, form url.Values, folder bool) {
	st := s.torrentByHash(w, form)
	if st == nil {
		return
	}
	oldPath, newPath := form.Get("oldPath"), form.Get("newPath")
	if oldPath == "" || newPath == "" {
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}
	renamed := false
	for i, f := range st.files {
		switch {
		case !folder && f.Name == oldPath:
			st.files[i].Name = newPath
			renamed = true
		case folder && strings.HasPrefix(f.Name, oldPath+"/"):
			st.files[i].Name = newPath + strings.TrimPrefix(f.Name, oldPath)
			renamed = true
		}
	}
	if !renamed {
		http.Error(w, "Invalid path", http.StatusConflict)
	}
}

// --- sync/maindata ---

func rawFields(v any) map[string]json.RawMessage {
	data, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	var out map[string]json.RawMessage
	if err := json.Unmarshal(data, &out); err != nil {
		panic(err)
	}
	return out
}

func (s *Server) currentSnapshot() snapshot {
	snap := snapshot{
		torrents:   map[string]map[string]json.RawMessage{},
		categories: map[string]qbittorrent.Category{},
		tags:       map[string]bool{},
		trackers:   map[string][]string{},
	}
	for h, st := range s.torrents {
		fields := rawFields(st.info)
		delete(fields, "hash")
		snap.torrents[h] = fields
		for _, tr := range st.trackers {
			snap.trackers[tr.URL] = append(snap.trackers[tr.URL], h)
		}
	}
	for _, hashes := range snap.trackers {
		sort.Strings(hashes)
	}
	for k, v := range s.categories {
		snap.categories[k] = v
	}
	for k := range s.tags {
		snap.tags[k] = true
	}
	snap.server = rawFields(s.server)
	return snap
}

func (s *Server) mainData(rid int64) map[string]any {
	cur := s.currentSnapshot()
	prev, known := s.snapshots[rid]
	s.rid++
	s.snapshots[s.rid] = cur
	delete(s.snapshots, s.rid-maxSnapshots)

	out := map[string]any{"rid": s.rid}
	if rid == 0 || !known {
		out["full_update"] = true
		out["torrents"] = cur.torrents
		out["categories"] = cur.categories
		out["tags"] = sortedKeys(cur.tags)
		out["server_state"] = cur.server
		out["trackers"] = cur.trackers
		return out
	}

	torrents := map[string]map[string]json.RawMessage{}
	for h, fields := range cur.torrents {
		old, existed := prev.torrents[h]
		if !existed {
			torrents[h] = fields
			continue
		}
		if diff := diffFields(old, fields); len(diff) > 0 {
			torrents[h] = diff
		}
	}
	if len(torrents) > 0 {
		out["torrents"] = torrents
	}
	var removed []string
	for h := range prev.torrents {
		if _, ok := cur.torrents[h]; !ok {
			removed = append(removed, h)
		}
	}
	if len(removed) > 0 {
		sort.Strings(removed)
		out["torrents_removed"] = removed
	}

	cats := map[string]qbittorrent.Category{}
	for k, v := range cur.categories {
		if old, ok := prev.categories[k]; !ok || old != v {
			cats[k] = v
		}
	}
	if len(cats) > 0 {
		out["categories"] = cats
	}
	var catsRemoved []string
	for k := range prev.categories {
		if _, ok := cur.categories[k]; !ok {
			catsRemoved = append(catsRemoved, k)
		}
	}
	if len(catsRemoved) > 0 {
		sort.Strings(catsRemoved)
		out["categories_removed"] = catsRemoved
	}

	var tags, tagsRemoved []string
	for k := range cur.tags {
		if !prev.tags[k] {
			tags = append(tags, k)
		}
	}
	for k := range prev.tags {
		if !cur.tags[k] {
			tagsRemoved = append(tagsRemoved, k)
		}
	}
	if len(tags) > 0 {
		sort.Strings(tags)
		out["tags"] = tags
	}
	if len(tagsRemoved) > 0 {
		sort.Strings(tagsRemoved)
		out["tags_removed"] = tagsRemoved
	}

	if diff := diffFields(prev.server, cur.server); len(diff) > 0 {
		out["server_state"] = diff
	}

	trackers := map[string][]string{}
	for u, hashes := range cur.trackers {
		if old, ok := prev.trackers[u]; !ok || strings.Join(old, "|") != strings.Join(hashes, "|") {
			trackers[u] = hashes
		}
	}
	if len(trackers) > 0 {
		out["trackers"] = trackers
	}
	var trackersRemoved []string
	for u := range prev.trackers {
		if _, ok := cur.trackers[u]; !ok {
			trackersRemoved = append(trackersRemoved, u)
		}
	}
	if len(trackersRemoved) > 0 {
		sort.Strings(trackersRemoved)
		out["trackers_removed"] = trackersRemoved
	}
	return out
}

func diffFields(old, cur map[string]json.RawMessage) map[string]json.RawMessage {
	diff := map[string]json.RawMessage{}
	for k, v := range cur {
		if o, ok := old[k]; !ok || string(o) != string(v) {
			diff[k] = v
		}
	}
	return diff
}
