package trackers

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/publicsuffix"
)

// DefaultUserAgent is sent when the account has none (a current desktop browser).
const DefaultUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/142.0.0.0 Safari/537.36"

// Body limits.
const (
	MaxPageBytes    = 12 << 20
	MaxTorrentBytes = 16 << 20
	MaxImageBytes   = 12 << 20
)

// SessionConfig configures a session.
type SessionConfig struct {
	BaseURL string
	// CookieDomain is the domain the account cookies are sent to (and its subdomains)
	CookieDomain string
	// Cookies is a Cookie header ("a=1; b=2") of a signed-in browser (cookie accounts), or the
	// cookies saved from a previous session (credentials accounts)
	Cookies   string
	UserAgent string
	Username  string
	Password  string
	// Proxy is nil for a direct connection
	Proxy *ProxyConfig
	// Interval is the pause between two background requests; interactive requests (a user
	// waiting) go first and only keep InteractiveGap between them
	Interval       time.Duration
	InteractiveGap time.Duration
	Timeout        time.Duration
	// ImageConcurrency bounds the image proxy requests in flight (they are not paced)
	ImageConcurrency int
}

// Session is a signed-in browser of one tracker account: cookie jar, User-Agent, proxy, pacing.
// Safe for concurrent use.
type Session struct {
	cfg     SessionConfig
	base    *url.URL
	client  *http.Client
	jar     *cookiejar.Jar
	pacer   *Pacer
	images  chan struct{}
	loginMu sync.Mutex
	// Driver is set by the caller: the session signs in again through it once on ErrSignedOut
	// (credentials accounts).
	Driver Driver
}

type ctxKey int

const interactiveKey ctxKey = 1

// Interactive marks ctx as a user waiting for the answer: its requests go before the
// background crawl.
func Interactive(ctx context.Context) context.Context {
	return context.WithValue(ctx, interactiveKey, true)
}

// IsInteractive reports whether ctx was marked by Interactive.
func IsInteractive(ctx context.Context) bool {
	v, _ := ctx.Value(interactiveKey).(bool)
	return v
}

// NewSession creates a session. The proxy is never bypassed: when it fails, requests fail.
func NewSession(cfg SessionConfig) (*Session, error) {
	base, err := url.Parse(strings.TrimRight(cfg.BaseURL, "/") + "/")
	if err != nil || base.Host == "" {
		return nil, fmt.Errorf("invalid tracker address")
	}
	if cfg.UserAgent == "" {
		cfg.UserAgent = DefaultUserAgent
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 30 * time.Second
	}
	if cfg.ImageConcurrency <= 0 {
		cfg.ImageConcurrency = 4
	}
	if cfg.InteractiveGap <= 0 {
		cfg.InteractiveGap = 500 * time.Millisecond
	}
	transport, err := NewTransport(cfg.Proxy, cfg.Timeout)
	if err != nil {
		return nil, err
	}
	jar, err := cookiejar.New(&cookiejar.Options{PublicSuffixList: publicsuffix.List})
	if err != nil {
		return nil, fmt.Errorf("cookie jar: %w", err)
	}
	s := &Session{
		cfg:    cfg,
		base:   base,
		jar:    jar,
		pacer:  NewPacer(cfg.Interval, cfg.InteractiveGap),
		images: make(chan struct{}, cfg.ImageConcurrency),
		client: &http.Client{Transport: transport, Jar: jar, Timeout: cfg.Timeout,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 5 {
					return errors.New("too many redirects")
				}
				return nil
			}},
	}
	s.SetCookieHeader(cfg.Cookies)
	return s, nil
}

// SetCookieHeader puts the cookies of a Cookie header in the jar, for the cookie domain and its
// subdomains.
func (s *Session) SetCookieHeader(header string) {
	cookies := ParseCookieHeader(header)
	if len(cookies) == 0 {
		return
	}
	domain := s.cfg.CookieDomain
	if domain == "" {
		domain = s.base.Hostname()
	}
	for _, c := range cookies {
		c.Domain = domain
		c.Path = "/"
		c.Secure = s.base.Scheme == "https"
	}
	s.jar.SetCookies(s.base, cookies)
}

// CookieHeader returns the cookies the session holds for the tracker (to save them).
func (s *Session) CookieHeader() string {
	cs := s.jar.Cookies(s.base)
	sort.Slice(cs, func(i, j int) bool { return cs[i].Name < cs[j].Name })
	parts := make([]string, 0, len(cs))
	for _, c := range cs {
		parts = append(parts, c.Name+"="+c.Value)
	}
	return strings.Join(parts, "; ")
}

// HasCookie reports whether the jar holds a cookie of that name for the tracker.
func (s *Session) HasCookie(name string) bool {
	for _, c := range s.jar.Cookies(s.base) {
		if c.Name == name && c.Value != "" {
			return true
		}
	}
	return false
}

// HasCookieSuffix reports whether the jar holds, for the tracker, a cookie whose name ends with
// suffix (any prefix: vBulletin forums choose their own, "bb_", "ENvbb_"...) with a value other
// than "" and "0".
func (s *Session) HasCookieSuffix(suffix string) bool {
	suffix = strings.ToLower(suffix)
	for _, c := range s.jar.Cookies(s.base) {
		if strings.HasSuffix(strings.ToLower(c.Name), suffix) && c.Value != "" && c.Value != "0" {
			return true
		}
	}
	return false
}

// Username and Password are the credentials of the account (credentials accounts).
func (s *Session) Username() string { return s.cfg.Username }
func (s *Session) Password() string { return s.cfg.Password }

// URL resolves a path of the tracker.
func (s *Session) URL(path string, query url.Values) string {
	u := s.base.ResolveReference(&url.URL{Path: strings.TrimPrefix(path, "/")})
	if len(query) > 0 {
		u.RawQuery = query.Encode()
	}
	return u.String()
}

// Response is a read answer.
type Response struct {
	Status int
	// FinalPath is the path after redirects (the login page when signed out)
	FinalPath string
	Header    http.Header
	Body      []byte
}

// Request is a request of a driver.
type Request struct {
	Method string
	Path   string
	Query  url.Values
	// Form is sent urlencoded (POST)
	Form    url.Values
	Headers map[string]string
	// MaxBytes bounds the body (MaxPageBytes by default)
	MaxBytes int64
	// NoPacing is for requests that are not pages (images)
	NoPacing bool
	// Absolute is a full URL (images on another host); Path and Query are ignored
	Absolute string
}

// Do sends a request, paced, and reads the answer. Status codes map to the errors of the
// package (429 ErrRateLimited, 404 ErrNotFound, 5xx ErrUnreachable); other codes are returned.
func (s *Session) Do(ctx context.Context, r Request) (*Response, error) {
	if !r.NoPacing {
		if err := s.pacer.Wait(ctx, IsInteractive(ctx)); err != nil {
			return nil, err
		}
	}
	method := r.Method
	if method == "" {
		method = http.MethodGet
	}
	target := r.Absolute
	if target == "" {
		target = s.URL(r.Path, r.Query)
	}
	var body io.Reader
	if r.Form != nil {
		body = strings.NewReader(r.Form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return nil, fmt.Errorf("%w: bad request", ErrUnexpected)
	}
	req.Header.Set("User-Agent", s.cfg.UserAgent)
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	if r.Form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if req.Header.Get("Accept") == "" {
		req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	}
	for k, v := range r.Headers {
		req.Header.Set(k, v)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%w: %s", ErrUnreachable, DescribeNetError(err))
	}
	defer resp.Body.Close()
	limit := r.MaxBytes
	if limit <= 0 {
		limit = MaxPageBytes
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, fmt.Errorf("%w: %s", ErrUnreachable, DescribeNetError(err))
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%w: answer too large", ErrUnexpected)
	}
	out := &Response{Status: resp.StatusCode, FinalPath: resp.Request.URL.Path, Header: resp.Header, Body: data}
	switch {
	case resp.StatusCode == http.StatusTooManyRequests:
		s.pacer.Backoff(retryAfter(resp.Header))
		return out, ErrRateLimited
	case resp.StatusCode == http.StatusNotFound:
		return out, ErrNotFound
	case resp.StatusCode >= 500:
		return out, fmt.Errorf("%w: HTTP %d", ErrUnreachable, resp.StatusCode)
	}
	return out, nil
}

// Get is Do with GET.
func (s *Session) Get(ctx context.Context, path string, query url.Values, headers map[string]string) (*Response, error) {
	return s.Do(ctx, Request{Path: path, Query: query, Headers: headers})
}

// WithLogin runs fn, and when it fails with ErrSignedOut on a credentials account, signs in
// again once (one login at a time) and runs it again.
func (s *Session) WithLogin(ctx context.Context, fn func() error) error {
	err := fn()
	if !errors.Is(err, ErrSignedOut) || s.Driver == nil || s.cfg.Username == "" || s.cfg.Password == "" {
		return err
	}
	s.loginMu.Lock()
	lerr := s.Driver.Login(ctx, s)
	s.loginMu.Unlock()
	if lerr != nil {
		return lerr
	}
	return fn()
}

// Image fetches a picture (not paced, bounded concurrency). Only http(s) URLs whose host is one
// of hosts (or a subdomain) are fetched.
func (s *Session) Image(ctx context.Context, rawURL string, hosts []string) (data []byte, contentType string, err error) {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || !HostAllowed(u.Hostname(), hosts) {
		return nil, "", fmt.Errorf("%w: image host not allowed", ErrUnsupported)
	}
	select {
	case s.images <- struct{}{}:
	case <-ctx.Done():
		return nil, "", ctx.Err()
	}
	defer func() { <-s.images }()
	resp, err := s.Do(ctx, Request{Absolute: u.String(), NoPacing: true, MaxBytes: MaxImageBytes,
		Headers: map[string]string{"Accept": "image/avif,image/webp,image/*,*/*;q=0.8", "Referer": s.base.String()}})
	if err != nil {
		return nil, "", err
	}
	if resp.Status != http.StatusOK {
		return nil, "", fmt.Errorf("%w: image HTTP %d", ErrNotFound, resp.Status)
	}
	ct := resp.Header.Get("Content-Type")
	if !strings.HasPrefix(ct, "image/") {
		ct = http.DetectContentType(resp.Body)
		if !strings.HasPrefix(ct, "image/") {
			return nil, "", fmt.Errorf("%w: not an image", ErrUnexpected)
		}
	}
	return resp.Body, ct, nil
}

// HostAllowed reports whether host is one of hosts or a subdomain of one.
func HostAllowed(host string, hosts []string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	for _, h := range hosts {
		h = strings.ToLower(h)
		if host == h || strings.HasSuffix(host, "."+h) {
			return true
		}
	}
	return false
}

// ParseCookieHeader reads "a=1; b=2" (a Cookie header, with or without the "Cookie:" prefix,
// or one cookie per line).
func ParseCookieHeader(header string) []*http.Cookie {
	header = strings.TrimSpace(header)
	if len(header) > 7 && strings.EqualFold(header[:7], "cookie:") {
		header = header[7:]
	}
	header = strings.NewReplacer("\r\n", ";", "\n", ";").Replace(header)
	var out []*http.Cookie
	seen := map[string]bool{}
	for _, part := range strings.Split(header, ";") {
		name, value, ok := strings.Cut(strings.TrimSpace(part), "=")
		name = strings.TrimSpace(name)
		if !ok || name == "" || seen[name] || strings.ContainsAny(name, " \t,") {
			continue
		}
		seen[name] = true
		out = append(out, &http.Cookie{Name: name, Value: strings.Trim(strings.TrimSpace(value), `"`)})
	}
	return out
}

// DescribeNetError describes a transport error without the URL (it may carry identifiers).
func DescribeNetError(err error) string {
	var ue *url.Error
	if errors.As(err, &ue) {
		err = ue.Err
	}
	var ne net.Error
	switch {
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &ne) && ne.Timeout():
		return "timeout"
	case errors.Is(err, os.ErrDeadlineExceeded):
		return "timeout"
	}
	var de *net.DNSError
	if errors.As(err, &de) {
		return "DNS lookup failed"
	}
	var te *tls.CertificateVerificationError
	if errors.As(err, &te) {
		return "TLS certificate refused"
	}
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "socks"):
		return "proxy error: " + trimSocks(msg)
	case strings.Contains(msg, "proxyconnect"):
		return "HTTP proxy refused the connection"
	case strings.Contains(msg, "connection refused"):
		return "connection refused"
	case strings.Contains(msg, "connection reset"):
		return "connection reset"
	case strings.Contains(msg, "tls"):
		return "TLS handshake failed"
	case strings.Contains(msg, "eof"):
		return "connection closed"
	case strings.Contains(msg, "redirect"):
		return "too many redirects"
	}
	return "connection failed"
}

func trimSocks(msg string) string {
	// "socks connect tcp 1.2.3.4:1080->host:443: unknown error general SOCKS server failure"
	if i := strings.LastIndex(msg, ": "); i >= 0 {
		return strings.TrimSpace(msg[i+2:])
	}
	return "failed"
}

func retryAfter(h http.Header) time.Duration {
	v := strings.TrimSpace(h.Get("Retry-After"))
	if v == "" {
		return 30 * time.Second
	}
	var secs int
	if _, err := fmt.Sscanf(v, "%d", &secs); err == nil && secs > 0 {
		if secs > 600 {
			secs = 600
		}
		return time.Duration(secs) * time.Second
	}
	return 30 * time.Second
}

// LooksLikeHTML reports whether body is an HTML page (a login page instead of JSON...).
func LooksLikeHTML(body []byte) bool {
	head := bytes.ToLower(bytes.TrimSpace(body[:min(len(body), 512)]))
	return bytes.HasPrefix(head, []byte("<!doctype html")) || bytes.HasPrefix(head, []byte("<html")) ||
		bytes.Contains(head, []byte("<head"))
}
