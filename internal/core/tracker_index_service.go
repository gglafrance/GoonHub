package core

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
	"goonhub/internal/infrastructure/trackers"
	"goonhub/internal/infrastructure/trackers/gaytor"
	"goonhub/internal/infrastructure/trackers/gaytorrents"
	"goonhub/internal/lifecycle"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// TrackerIndexService links the user's accounts on private trackers, indexes their torrents
// locally (or searches them live when the index of an account is off), and serves the search,
// the details, the pictures (proxied, never stored) and the .torrent files (docs/TRACKER_INDEX.md).
type TrackerIndexService struct {
	repo      data.TrackerIndexRepository
	torrents  data.TorrentRepository
	add       *TorrentAddService
	lifecycle *lifecycle.Manager
	logger    *zap.Logger
	drivers   map[string]trackers.Driver
	imageKey  []byte

	mu       sync.Mutex
	sessions map[uint]*trackerSession
	workers  map[uint]*crawlWorker
	started  bool
	baseCtx  context.Context

	clientMatch *trackerClientMatcher
	facets      *facetCache
	webhooks    *WebhookService
}

// trackerSession is the live session of an account (rebuilt when its settings change).
type trackerSession struct {
	account data.TrackerAccount
	driver  trackers.Driver
	session *trackers.Session
	// cookies last saved (credentials accounts save the session they got)
	savedCookies string
}

// TrackerDrivers are the supported trackers.
func TrackerDrivers() []trackers.Driver {
	return []trackers.Driver{gaytor.New(), gaytorrents.New()}
}

// NewTrackerIndexService creates the service; Start runs the crawl.
func NewTrackerIndexService(repo data.TrackerIndexRepository, torrents data.TorrentRepository, add *TorrentAddService,
	integration *TorrentIntegration, logger *zap.Logger) *TrackerIndexService {
	if logger == nil {
		logger = zap.NewNop()
	}
	lc := lifecycle.NewManager(logger)
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		panic(fmt.Sprintf("tracker index: random key: %v", err))
	}
	s := &TrackerIndexService{repo: repo, torrents: torrents, add: add, lifecycle: lc, imageKey: key,
		logger:   logger.With(zap.String("component", "tracker_index")),
		drivers:  map[string]trackers.Driver{},
		sessions: map[uint]*trackerSession{}, workers: map[uint]*crawlWorker{},
		facets: newFacetCache(10 * time.Minute)}
	for _, d := range TrackerDrivers() {
		s.drivers[d.Info().ID] = d
	}
	// short cache: a torrent added from the search shows as "in qBittorrent" at once
	s.clientMatch = newTrackerClientMatcher(torrents, 15*time.Second)
	if integration != nil {
		s.clientMatch.live = func(dbID uint) (float64, string, int64, bool) {
			snap := integration.Snapshot()
			if snap == nil {
				return 0, "", 0, false
			}
			lt, ok := snap.ByDBID(dbID)
			if !ok || lt == nil {
				return 0, "", 0, false
			}
			return lt.Info.Progress, lt.Info.State, lt.Info.DlSpeed, true
		}
	}
	return s
}

// Start starts the crawl of the enabled accounts (called once at startup).
func (s *TrackerIndexService) Start() {
	s.mu.Lock()
	if s.started {
		s.mu.Unlock()
		return
	}
	s.started = true
	s.mu.Unlock()
	start := func(ctx context.Context) {
		s.mu.Lock()
		s.baseCtx = ctx
		s.mu.Unlock()
		s.reloadAll()
		go s.wishlistLoop(ctx)
		<-ctx.Done()
		s.stopAll()
	}
	if s.lifecycle != nil {
		s.lifecycle.GoWithContext(context.Background(), "tracker_index", start)
	} else {
		go start(context.Background())
	}
}

// --- views ---

// TrackerProxyView is a proxy as the API shows it (password write-only).
type TrackerProxyView struct {
	ID          uint      `json:"id"`
	Name        string    `json:"name"`
	Scheme      string    `json:"scheme"`
	Host        string    `json:"host"`
	Port        int       `json:"port"`
	Username    string    `json:"username"`
	HasPassword bool      `json:"has_password"`
	UsedBy      []string  `json:"used_by"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// TrackerAccountView is an account as the API shows it (user name, password and cookies
// write-only).
type TrackerAccountView struct {
	Tracker           string                  `json:"tracker"`
	Info              trackers.DriverInfo     `json:"info"`
	Configured        bool                    `json:"configured"`
	ID                uint                    `json:"id,omitempty"`
	Enabled           bool                    `json:"enabled"`
	AuthKind          string                  `json:"auth_kind"`
	HasUsername       bool                    `json:"has_username"`
	HasPassword       bool                    `json:"has_password"`
	HasCookies        bool                    `json:"has_cookies"`
	UserAgent         string                  `json:"user_agent"`
	ProxyID           *uint                   `json:"proxy_id"`
	IndexEnabled      bool                    `json:"index_enabled"`
	RequestIntervalMS int                     `json:"request_interval_ms"`
	RefreshMinutes    int                     `json:"refresh_minutes"`
	DetailsMode       string                  `json:"details_mode"`
	ResyncDays        int                     `json:"resync_days"`
	AccountName       string                  `json:"account_name"`
	Status            string                  `json:"status"`
	LastError         string                  `json:"last_error"`
	LastCheckAt       *time.Time              `json:"last_check_at"`
	Crawl             *TrackerCrawlView       `json:"crawl,omitempty"`
	Stats             *data.TrackerIndexStats `json:"stats,omitempty"`
}

// TrackerCrawlView is the progress of the crawl of an account.
type TrackerCrawlView struct {
	Running            bool       `json:"running"`
	Activity           string     `json:"activity"`
	Paused             bool       `json:"paused"`
	BackfillDone       bool       `json:"backfill_done"`
	BackfillPages      int        `json:"backfill_pages"`
	BackfillStartedAt  *time.Time `json:"backfill_started_at"`
	BackfillFinishedAt *time.Time `json:"backfill_finished_at"`
	RemoteTotal        int        `json:"remote_total"`
	LastRefreshAt      *time.Time `json:"last_refresh_at"`
	LastRefreshNew     int        `json:"last_refresh_new"`
	NextRefreshAt      *time.Time `json:"next_refresh_at"`
	LastError          string     `json:"last_error"`
	LastErrorAt        *time.Time `json:"last_error_at"`
}

func (s *TrackerIndexService) driver(tracker string) (trackers.Driver, error) {
	d, ok := s.drivers[tracker]
	if !ok {
		return nil, apperrors.NewNotFoundError("tracker", tracker)
	}
	return d, nil
}

func defaultTrackerAccount(tracker string, info trackers.DriverInfo) data.TrackerAccount {
	return data.TrackerAccount{Tracker: tracker, AuthKind: string(info.Auth[0]), IndexEnabled: true,
		RequestIntervalMS: 3000, RefreshMinutes: 30, DetailsMode: "new", ResyncDays: 14}
}

// Accounts lists every supported tracker with its account (configured or not).
func (s *TrackerIndexService) Accounts(ctx context.Context) ([]TrackerAccountView, error) {
	accounts, err := s.repo.ListAccounts()
	if err != nil {
		return nil, apperrors.NewInternalError("failed to list the tracker accounts", err)
	}
	byTracker := map[string]data.TrackerAccount{}
	for _, a := range accounts {
		byTracker[a.Tracker] = a
	}
	ids := make([]string, 0, len(s.drivers))
	for id := range s.drivers {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := make([]TrackerAccountView, 0, len(ids))
	for _, id := range ids {
		info := s.drivers[id].Info()
		a, ok := byTracker[id]
		if !ok {
			a = defaultTrackerAccount(id, info)
		}
		v := s.accountView(a, info, ok)
		out = append(out, v)
	}
	return out, nil
}

func (s *TrackerIndexService) accountView(a data.TrackerAccount, info trackers.DriverInfo, configured bool) TrackerAccountView {
	v := TrackerAccountView{Tracker: a.Tracker, Info: info, Configured: configured, ID: a.ID, Enabled: a.Enabled,
		AuthKind: a.AuthKind, HasUsername: a.Username != "", HasPassword: a.Password != "", HasCookies: a.Cookies != "",
		UserAgent: a.UserAgent, ProxyID: a.ProxyID, IndexEnabled: a.IndexEnabled, RequestIntervalMS: a.RequestIntervalMS,
		RefreshMinutes: a.RefreshMinutes, DetailsMode: a.DetailsMode, ResyncDays: a.ResyncDays, AccountName: a.AccountName,
		Status: a.Status, LastError: a.LastError, LastCheckAt: a.LastCheckAt}
	if !configured {
		return v
	}
	if st, err := s.repo.GetCrawlState(a.ID); err == nil {
		cv := &TrackerCrawlView{Paused: st.Paused, BackfillDone: st.BackfillDone, BackfillPages: st.BackfillPages,
			BackfillStartedAt: st.BackfillStartedAt, BackfillFinishedAt: st.BackfillFinishedAt, RemoteTotal: st.RemoteTotal,
			LastRefreshAt: st.LastRefreshAt, LastRefreshNew: st.LastRefreshNew, LastError: st.LastError, LastErrorAt: st.LastErrorAt}
		if st.LastRefreshAt != nil {
			next := st.LastRefreshAt.Add(time.Duration(a.RefreshMinutes) * time.Minute)
			cv.NextRefreshAt = &next
		}
		s.mu.Lock()
		if w := s.workers[a.ID]; w != nil {
			cv.Running = true
			cv.Activity = w.activity()
		}
		s.mu.Unlock()
		v.Crawl = cv
	}
	if a.IndexEnabled {
		if stats, err := s.repo.IndexStats(a.ID); err == nil {
			v.Stats = stats
		}
	}
	return v
}

// TrackerAccountInput is PUT /admin/torrents/indexer/accounts/:tracker. User name, password and
// cookies: nil keeps them, "" clears them.
type TrackerAccountInput struct {
	Enabled           bool    `json:"enabled"`
	AuthKind          string  `json:"auth_kind"`
	Username          *string `json:"username"`
	Password          *string `json:"password"`
	Cookies           *string `json:"cookies"`
	UserAgent         string  `json:"user_agent"`
	ProxyID           *uint   `json:"proxy_id"`
	IndexEnabled      bool    `json:"index_enabled"`
	RequestIntervalMS int     `json:"request_interval_ms"`
	RefreshMinutes    int     `json:"refresh_minutes"`
	DetailsMode       string  `json:"details_mode"`
	ResyncDays        int     `json:"resync_days"`
}

func (s *TrackerIndexService) applyInput(a *data.TrackerAccount, info trackers.DriverInfo, in TrackerAccountInput) error {
	kindOK := false
	for _, k := range info.Auth {
		if string(k) == in.AuthKind {
			kindOK = true
		}
	}
	if !kindOK {
		return apperrors.NewValidationError("this tracker does not support this sign-in method")
	}
	if in.RequestIntervalMS < 1000 || in.RequestIntervalMS > 600000 {
		return apperrors.NewValidationError("the pause between requests must be between 1 and 600 seconds")
	}
	if in.RefreshMinutes < 5 || in.RefreshMinutes > 10080 {
		return apperrors.NewValidationError("the refresh interval must be between 5 minutes and 7 days")
	}
	if in.DetailsMode != "off" && in.DetailsMode != "new" && in.DetailsMode != "all" {
		return apperrors.NewValidationError("details must be off, new or all")
	}
	if in.ResyncDays < 0 || in.ResyncDays > 365 {
		return apperrors.NewValidationError("the full re-read must be between 0 (never) and 365 days")
	}
	if len(in.UserAgent) > 500 || in.Username != nil && len(*in.Username) > 200 {
		return apperrors.NewValidationError("value too long")
	}
	if in.ProxyID != nil {
		if _, err := s.repo.GetProxy(*in.ProxyID); err != nil {
			return apperrors.NewValidationError("unknown proxy")
		}
	}
	a.Enabled, a.AuthKind = in.Enabled, in.AuthKind
	if in.Username != nil {
		if u := strings.TrimSpace(*in.Username); u != a.Username {
			a.Username = u
			if a.AuthKind == string(trackers.AuthCredentials) {
				// another user: the saved session belongs to the old one
				a.Cookies = ""
			}
		}
	}
	a.UserAgent, a.ProxyID, a.IndexEnabled = strings.TrimSpace(in.UserAgent), in.ProxyID, in.IndexEnabled
	a.RequestIntervalMS, a.RefreshMinutes, a.DetailsMode, a.ResyncDays = in.RequestIntervalMS, in.RefreshMinutes, in.DetailsMode, in.ResyncDays
	if in.Password != nil {
		if len(*in.Password) > 500 {
			return apperrors.NewValidationError("password too long")
		}
		a.Password = *in.Password
		if a.AuthKind == string(trackers.AuthCredentials) {
			// a new password: the saved session belongs to the old one
			a.Cookies = ""
		}
	}
	if in.Cookies != nil {
		if len(*in.Cookies) > 16000 {
			return apperrors.NewValidationError("cookies too long")
		}
		a.Cookies = strings.TrimSpace(*in.Cookies)
	}
	if a.Enabled {
		switch a.AuthKind {
		case string(trackers.AuthCookie):
			if a.Cookies == "" {
				return apperrors.NewValidationError("paste the cookies of a signed-in browser before enabling the account")
			}
			if a.UserAgent == "" {
				return apperrors.NewValidationError("give the User-Agent of the browser the cookies come from")
			}
		case string(trackers.AuthCredentials):
			if a.Username == "" || a.Password == "" {
				return apperrors.NewValidationError("the user name and the password are needed before enabling the account")
			}
		}
	}
	return nil
}

// SaveAccount creates or updates the account of a tracker and restarts its crawl.
func (s *TrackerIndexService) SaveAccount(ctx context.Context, userID uint, tracker string, in TrackerAccountInput) (*TrackerAccountView, error) {
	d, err := s.driver(tracker)
	if err != nil {
		return nil, err
	}
	info := d.Info()
	a, err := s.repo.GetAccountByTracker(tracker)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the account", err)
	}
	if a == nil {
		def := defaultTrackerAccount(tracker, info)
		a = &def
	}
	if err := s.applyInput(a, info, in); err != nil {
		return nil, err
	}
	if userID != 0 {
		a.UpdatedBy = &userID
	}
	a.Status, a.LastError = "", ""
	if err := s.repo.SaveAccount(a); err != nil {
		return nil, apperrors.NewInternalError("failed to save the account", err)
	}
	s.reload(a.ID)
	v := s.accountView(*a, info, true)
	s.logger.Info("tracker account saved", zap.String("tracker", tracker), zap.Uint("user_id", userID),
		zap.Bool("enabled", a.Enabled), zap.Bool("index", a.IndexEnabled))
	return &v, nil
}

// TrackerTestResult is the outcome of a sign-in check.
type TrackerTestResult struct {
	OK      bool                    `json:"ok"`
	Error   string                  `json:"error,omitempty"`
	Code    string                  `json:"code,omitempty"`
	Account *trackers.AccountStatus `json:"account,omitempty"`
	// Total is the number of torrents the first list page says the tracker has
	Total     int   `json:"total"`
	LatencyMS int64 `json:"latency_ms"`
}

// TestAccount signs in with the given settings (the stored secrets when omitted) and reads
// the first page of the list. Nothing is saved, except the status of a stored account tested
// with its own settings.
func (s *TrackerIndexService) TestAccount(ctx context.Context, tracker string, in TrackerAccountInput) (*TrackerTestResult, error) {
	d, err := s.driver(tracker)
	if err != nil {
		return nil, err
	}
	stored, err := s.repo.GetAccountByTracker(tracker)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the account", err)
	}
	a := defaultTrackerAccount(tracker, d.Info())
	if stored != nil {
		a = *stored
	}
	in.Enabled = false // the checks of an enabled account do not apply to a test
	if err := s.applyInput(&a, d.Info(), in); err != nil {
		return nil, err
	}
	if a.AuthKind == string(trackers.AuthCookie) && a.UserAgent == "" {
		// a session used with another User-Agent than its browser's may be closed by the tracker
		return nil, apperrors.NewValidationError("give the User-Agent of the browser the cookies come from before testing")
	}
	sess, err := s.newSession(a, d)
	if err != nil {
		return &TrackerTestResult{Error: err.Error(), Code: "config"}, nil
	}
	ctx = trackers.Interactive(ctx)
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	start := time.Now()
	res := &TrackerTestResult{}
	if a.AuthKind == string(trackers.AuthCredentials) {
		// a test always signs in with the given credentials
		if err := d.Login(ctx, sess); err != nil {
			res.Error, res.Code = trackerErrorMessage(err), trackerErrorCode(err)
			return res, nil
		}
	}
	st, err := d.Verify(ctx, sess)
	if err != nil {
		res.Error, res.Code = trackerErrorMessage(err), trackerErrorCode(err)
		return res, nil
	}
	res.Account = st
	if page, err := d.List(ctx, sess, trackers.ListRequest{}); err != nil {
		res.Error, res.Code = trackerErrorMessage(err), trackerErrorCode(err)
		return res, nil
	} else {
		res.Total = page.Total
	}
	res.OK = true
	res.LatencyMS = time.Since(start).Milliseconds()
	if stored != nil && in.Password == nil && in.Cookies == nil {
		_ = s.repo.UpdateAccountStatus(stored.ID, "ok", st.Username, "", time.Now())
	}
	return res, nil
}

// trackerErrorCode maps the driver errors to API codes.
func trackerErrorCode(err error) string {
	switch {
	case errors.Is(err, trackers.ErrSignedOut):
		return "signed_out"
	case errors.Is(err, trackers.ErrBadCredentials):
		return "bad_credentials"
	case errors.Is(err, trackers.ErrRateLimited):
		return "rate_limited"
	case errors.Is(err, trackers.ErrUnreachable):
		return "unreachable"
	case errors.Is(err, trackers.ErrNotFound):
		return "not_found"
	case errors.Is(err, trackers.ErrQuota):
		return "quota"
	case errors.Is(err, trackers.ErrUnexpected):
		return "unexpected"
	}
	return "error"
}

func trackerErrorMessage(err error) string {
	switch {
	case errors.Is(err, trackers.ErrSignedOut):
		return "Not signed in: the cookies expired or the session was closed. Sign in again in a browser and paste its cookies."
	case errors.Is(err, context.DeadlineExceeded):
		return "The tracker did not answer in time."
	}
	return err.Error()
}

// trackerAppError maps a driver error to an API error (502 for the tracker's failures).
func trackerAppError(err error) error {
	if err == nil {
		return nil
	}
	var ae apperrors.AppError
	if errors.As(err, &ae) {
		return err
	}
	switch {
	case errors.Is(err, trackers.ErrNotFound):
		return apperrors.NewNotFoundError("torrent on the tracker", "")
	case errors.Is(err, trackers.ErrQuota):
		return apperrors.NewTorrentError("TRACKER_QUOTA", http.StatusConflict, "the download quota of the tracker account is used up for today", err)
	case errors.Is(err, context.Canceled):
		return err
	}
	status := http.StatusBadGateway
	if errors.Is(err, trackers.ErrRateLimited) {
		status = http.StatusTooManyRequests
	}
	return apperrors.NewTorrentError("TRACKER_"+strings.ToUpper(trackerErrorCode(err)), status, trackerErrorMessage(err), err)
}

// --- proxies ---

// TrackerProxyInput is the body of a proxy create/update (password nil = keep).
type TrackerProxyInput struct {
	Name     string  `json:"name"`
	Scheme   string  `json:"scheme"`
	Host     string  `json:"host"`
	Port     int     `json:"port"`
	Username string  `json:"username"`
	Password *string `json:"password"`
}

// Proxies lists the proxies.
func (s *TrackerIndexService) Proxies(ctx context.Context) ([]TrackerProxyView, error) {
	proxies, err := s.repo.ListProxies()
	if err != nil {
		return nil, apperrors.NewInternalError("failed to list the proxies", err)
	}
	accounts, _ := s.repo.ListAccounts()
	out := make([]TrackerProxyView, 0, len(proxies))
	for _, p := range proxies {
		v := TrackerProxyView{ID: p.ID, Name: p.Name, Scheme: p.Scheme, Host: p.Host, Port: p.Port, Username: p.Username,
			HasPassword: p.Password != "", UsedBy: []string{}, UpdatedAt: p.UpdatedAt}
		for _, a := range accounts {
			if a.ProxyID != nil && *a.ProxyID == p.ID {
				v.UsedBy = append(v.UsedBy, a.Tracker)
			}
		}
		out = append(out, v)
	}
	return out, nil
}

func proxyConfig(p *data.TrackerProxy) *trackers.ProxyConfig {
	if p == nil {
		return nil
	}
	return &trackers.ProxyConfig{Scheme: p.Scheme, Host: p.Host, Port: p.Port, Username: p.Username, Password: p.Password}
}

// SaveProxy creates (id 0) or updates a proxy; the accounts using it reconnect through it.
func (s *TrackerIndexService) SaveProxy(ctx context.Context, id uint, in TrackerProxyInput) (*TrackerProxyView, error) {
	p := &data.TrackerProxy{}
	if id != 0 {
		got, err := s.repo.GetProxy(id)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperrors.NewNotFoundError("proxy", id)
		}
		if err != nil {
			return nil, apperrors.NewInternalError("failed to read the proxy", err)
		}
		p = got
	}
	p.Name, p.Scheme, p.Host, p.Port, p.Username = strings.TrimSpace(in.Name), strings.ToLower(strings.TrimSpace(in.Scheme)),
		strings.TrimSpace(in.Host), in.Port, strings.TrimSpace(in.Username)
	if in.Password != nil {
		p.Password = *in.Password
	}
	if p.Name == "" || len(p.Name) > 100 {
		return nil, apperrors.NewValidationError("the proxy needs a name (100 characters at most)")
	}
	if err := proxyConfig(p).Validate(); err != nil {
		return nil, apperrors.NewValidationError(err.Error())
	}
	if err := s.repo.SaveProxy(p); err != nil {
		if strings.Contains(err.Error(), "idx_tracker_proxies_name") {
			return nil, apperrors.NewConflictError("tracker index", "a proxy already has this name")
		}
		return nil, apperrors.NewInternalError("failed to save the proxy", err)
	}
	s.reloadUsersOfProxy(p.ID)
	views, err := s.Proxies(ctx)
	if err != nil {
		return nil, err
	}
	for _, v := range views {
		if v.ID == p.ID {
			return &v, nil
		}
	}
	return nil, apperrors.NewInternalError("proxy not found after save", nil)
}

// DeleteProxy deletes a proxy no account uses (409 otherwise).
func (s *TrackerIndexService) DeleteProxy(ctx context.Context, id uint) error {
	err := s.repo.DeleteProxy(id)
	switch {
	case errors.Is(err, data.ErrTrackerProxyInUse):
		return apperrors.NewConflictError("tracker index", "a tracker account uses this proxy: choose another connection for it first")
	case errors.Is(err, gorm.ErrRecordNotFound):
		return apperrors.NewNotFoundError("proxy", id)
	case err != nil:
		return apperrors.NewInternalError("failed to delete the proxy", err)
	}
	return nil
}

// TestProxy opens an address echo service through a proxy (stored one by id, or the given
// settings; an omitted password keeps the stored one) and tells the exit address.
func (s *TrackerIndexService) TestProxy(ctx context.Context, id uint, in *TrackerProxyInput) (*trackers.ProxyTestResult, error) {
	var p data.TrackerProxy
	if id != 0 {
		got, err := s.repo.GetProxy(id)
		if err != nil {
			return nil, apperrors.NewNotFoundError("proxy", id)
		}
		p = *got
	}
	if in != nil {
		p.Scheme, p.Host, p.Port, p.Username = strings.ToLower(strings.TrimSpace(in.Scheme)), strings.TrimSpace(in.Host), in.Port, strings.TrimSpace(in.Username)
		if in.Password != nil {
			p.Password = *in.Password
		}
	}
	if err := proxyConfig(&p).Validate(); err != nil {
		return nil, apperrors.NewValidationError(err.Error())
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	res := trackers.TestProxy(ctx, proxyConfig(&p), "")
	return &res, nil
}

// --- exclusions ---

// TrackerExclusionView is an exclusion rule.
type TrackerExclusionView struct {
	ID        uint      `json:"id"`
	Tracker   string    `json:"tracker"`
	Field     string    `json:"field"`
	Value     string    `json:"value"`
	Scope     string    `json:"scope"`
	CreatedAt time.Time `json:"created_at"`
}

// TrackerExclusionInput is the body of POST exclusions ("" tracker: every tracker).
type TrackerExclusionInput struct {
	Tracker string `json:"tracker"`
	Field   string `json:"field"`
	Value   string `json:"value"`
	Scope   string `json:"scope"`
	// DryRun only counts the indexed torrents the rule matches
	DryRun bool `json:"dry_run"`
}

// Exclusions lists the rules.
func (s *TrackerIndexService) Exclusions(ctx context.Context) ([]TrackerExclusionView, error) {
	rules, err := s.repo.ListExclusions()
	if err != nil {
		return nil, apperrors.NewInternalError("failed to list the exclusions", err)
	}
	names := s.accountTrackers()
	out := make([]TrackerExclusionView, 0, len(rules))
	for _, r := range rules {
		v := TrackerExclusionView{ID: r.ID, Field: r.Field, Value: r.Value, Scope: r.Scope, CreatedAt: r.CreatedAt}
		if r.AccountID != nil {
			v.Tracker = names[*r.AccountID]
		}
		out = append(out, v)
	}
	return out, nil
}

func (s *TrackerIndexService) accountTrackers() map[uint]string {
	out := map[uint]string{}
	accounts, _ := s.repo.ListAccounts()
	for _, a := range accounts {
		out[a.ID] = a.Tracker
	}
	return out
}

// TrackerExclusionResult is the answer of POST exclusions.
type TrackerExclusionResult struct {
	Rule *TrackerExclusionView `json:"rule,omitempty"`
	// Matching is the number of indexed torrents the rule matches
	Matching int64 `json:"matching"`
	// Excluded is the number of torrents an index rule removed from the index
	Excluded int64 `json:"excluded"`
}

// AddExclusion adds a rule (dry_run: only counts). An index rule removes the matching torrents
// from the index at once (tombstones).
func (s *TrackerIndexService) AddExclusion(ctx context.Context, userID uint, in TrackerExclusionInput) (*TrackerExclusionResult, error) {
	rule := data.TrackerExclusion{Field: in.Field, Value: strings.ToLower(strings.TrimSpace(in.Value)), Scope: in.Scope}
	if userID != 0 {
		rule.CreatedBy = &userID
	}
	switch rule.Field {
	case data.TrackerExcludeTag, data.TrackerExcludeCategory, data.TrackerExcludeKeyword, data.TrackerExcludeUploader:
	default:
		return nil, apperrors.NewValidationError("field must be tag, category, keyword or uploader")
	}
	if rule.Scope == "" {
		rule.Scope = data.TrackerScopeSearch
	}
	if rule.Scope != data.TrackerScopeSearch && rule.Scope != data.TrackerScopeIndex {
		return nil, apperrors.NewValidationError("scope must be search or index")
	}
	if rule.Value == "" || len(rule.Value) > 200 {
		return nil, apperrors.NewValidationError("the value must have 1 to 200 characters")
	}
	if in.Tracker != "" {
		a, err := s.repo.GetAccountByTracker(in.Tracker)
		if err != nil {
			return nil, apperrors.NewInternalError("failed to read the account", err)
		}
		if a == nil {
			return nil, apperrors.NewValidationError("this tracker has no account yet")
		}
		rule.AccountID = &a.ID
	}
	matching, err := s.repo.CountMatching(rule)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to count the matching torrents", err)
	}
	res := &TrackerExclusionResult{Matching: matching}
	if in.DryRun {
		return res, nil
	}
	if err := s.repo.CreateExclusion(&rule); err != nil {
		if strings.Contains(err.Error(), "idx_tracker_exclusions_rule") {
			return nil, apperrors.NewConflictError("tracker index", "this rule already exists")
		}
		return nil, apperrors.NewInternalError("failed to save the rule", err)
	}
	if rule.Scope == data.TrackerScopeIndex {
		rules, err := s.repo.ListExclusions()
		if err == nil {
			res.Excluded, _, err = s.repo.ApplyIndexExclusions(rules)
		}
		if err != nil {
			return nil, apperrors.NewInternalError("failed to apply the rule", err)
		}
	}
	s.facets.clear()
	view := TrackerExclusionView{ID: rule.ID, Tracker: in.Tracker, Field: rule.Field, Value: rule.Value, Scope: rule.Scope, CreatedAt: rule.CreatedAt}
	res.Rule = &view
	return res, nil
}

// DeleteExclusion removes a rule; torrents an index rule excluded come back (their details are
// read again by the crawl).
func (s *TrackerIndexService) DeleteExclusion(ctx context.Context, id uint) (int64, error) {
	if err := s.repo.DeleteExclusion(id); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return 0, apperrors.NewNotFoundError("exclusion", id)
		}
		return 0, apperrors.NewInternalError("failed to delete the rule", err)
	}
	rules, err := s.repo.ListExclusions()
	if err != nil {
		return 0, apperrors.NewInternalError("failed to list the rules", err)
	}
	_, revived, err := s.repo.ApplyIndexExclusions(rules)
	if err != nil {
		return 0, apperrors.NewInternalError("failed to apply the rules", err)
	}
	s.facets.clear()
	s.wakeAll()
	return revived, nil
}

// --- sessions ---

func (s *TrackerIndexService) newSession(a data.TrackerAccount, d trackers.Driver) (*trackers.Session, error) {
	var proxy *trackers.ProxyConfig
	if a.ProxyID != nil {
		p, err := s.repo.GetProxy(*a.ProxyID)
		if err != nil {
			return nil, fmt.Errorf("the proxy of the account is missing")
		}
		proxy = proxyConfig(p)
	}
	info := d.Info()
	sess, err := trackers.NewSession(trackers.SessionConfig{
		BaseURL: info.BaseURL, CookieDomain: cookieDomain(info.BaseURL), Cookies: a.Cookies, UserAgent: a.UserAgent,
		Username: a.Username, Password: a.Password, Proxy: proxy,
		Interval: time.Duration(a.RequestIntervalMS) * time.Millisecond, InteractiveGap: 700 * time.Millisecond,
	})
	if err != nil {
		return nil, err
	}
	if a.AuthKind == string(trackers.AuthCredentials) {
		sess.Driver = d
	}
	return sess, nil
}

// cookieDomain is the registrable part of the tracker host ("www.gaytor.rent" -> "gaytor.rent").
func cookieDomain(baseURL string) string {
	host := strings.TrimPrefix(strings.TrimPrefix(baseURL, "https://"), "http://")
	host = strings.SplitN(host, "/", 2)[0]
	return strings.TrimPrefix(host, "www.")
}

// sessionFor returns the live session of an enabled account (built on first use).
func (s *TrackerIndexService) sessionFor(accountID uint) (*trackerSession, error) {
	s.mu.Lock()
	ts := s.sessions[accountID]
	s.mu.Unlock()
	if ts != nil {
		return ts, nil
	}
	a, err := s.repo.GetAccount(accountID)
	if err != nil {
		return nil, apperrors.NewNotFoundError("tracker account", accountID)
	}
	if !a.Enabled {
		return nil, apperrors.NewConflictError("tracker index", "this tracker account is disabled")
	}
	d, err := s.driver(a.Tracker)
	if err != nil {
		return nil, err
	}
	sess, err := s.newSession(*a, d)
	if err != nil {
		return nil, apperrors.NewValidationError(err.Error())
	}
	ts = &trackerSession{account: *a, driver: d, session: sess, savedCookies: a.Cookies}
	s.mu.Lock()
	if existing := s.sessions[accountID]; existing != nil {
		ts = existing
	} else {
		s.sessions[accountID] = ts
	}
	s.mu.Unlock()
	return ts, nil
}

// saveCookies stores the cookies of a credentials session when they changed (a new login).
func (s *TrackerIndexService) saveCookies(ts *trackerSession) {
	if ts.account.AuthKind != string(trackers.AuthCredentials) {
		return
	}
	c := ts.session.CookieHeader()
	s.mu.Lock()
	changed := c != ts.savedCookies
	if changed {
		ts.savedCookies = c
	}
	s.mu.Unlock()
	if changed {
		if err := s.repo.UpdateAccountCookies(ts.account.ID, c); err != nil {
			s.logger.Warn("failed to save the tracker session", zap.String("tracker", ts.account.Tracker), zap.Error(err))
		}
	}
}

// noteFailure records a sign-in failure on the account (the settings page shows it).
func (s *TrackerIndexService) noteResult(ts *trackerSession, err error) {
	now := time.Now()
	switch {
	case err == nil:
		if ts.account.Status != "ok" {
			ts.account.Status = "ok"
			_ = s.repo.UpdateAccountStatus(ts.account.ID, "ok", "", "", now)
		}
	case errors.Is(err, trackers.ErrSignedOut), errors.Is(err, trackers.ErrBadCredentials):
		ts.account.Status = "signed_out"
		_ = s.repo.UpdateAccountStatus(ts.account.ID, "signed_out", "", trackerErrorMessage(err), now)
	}
}

// --- image proxy ---

// imageSig signs an image address for an account: the proxy only fetches what the server
// itself gave out (a GET with the account cookies on any tracker page could change something).
func (s *TrackerIndexService) imageSig(tracker, rawURL string) string {
	m := hmac.New(sha256.New, s.imageKey)
	m.Write([]byte(tracker + "\n" + rawURL))
	return fmt.Sprintf("%x", m.Sum(nil)[:16])
}

// --- facet cache ---

type facetCache struct {
	mu      sync.Mutex
	ttl     time.Duration
	entries map[string]facetEntry
}

type facetEntry struct {
	at    time.Time
	value any
}

func newFacetCache(ttl time.Duration) *facetCache {
	return &facetCache{ttl: ttl, entries: map[string]facetEntry{}}
}

func (c *facetCache) get(key string) (any, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[key]
	if !ok || time.Since(e.at) > c.ttl {
		return nil, false
	}
	return e.value, true
}

func (c *facetCache) put(key string, v any) {
	c.mu.Lock()
	c.entries[key] = facetEntry{at: time.Now(), value: v}
	c.mu.Unlock()
}

func (c *facetCache) clear() {
	c.mu.Lock()
	c.entries = map[string]facetEntry{}
	c.mu.Unlock()
}
