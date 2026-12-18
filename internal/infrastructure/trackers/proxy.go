package trackers

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/proxy"
)

// ProxyConfig is an outgoing proxy. Schemes: socks5h (the proxy resolves the names: no DNS
// request leaves without it), socks5 (GoonHub resolves the names itself), http, https.
type ProxyConfig struct {
	Scheme   string
	Host     string
	Port     int
	Username string
	Password string
}

// ProxySchemes are the accepted schemes.
var ProxySchemes = []string{"socks5h", "socks5", "http", "https"}

// Validate checks the scheme, host and port.
func (p ProxyConfig) Validate() error {
	ok := false
	for _, s := range ProxySchemes {
		if p.Scheme == s {
			ok = true
		}
	}
	if !ok {
		return fmt.Errorf("proxy type must be one of %s", strings.Join(ProxySchemes, ", "))
	}
	if strings.TrimSpace(p.Host) == "" || strings.ContainsAny(p.Host, "/@ ") {
		return fmt.Errorf("invalid proxy host")
	}
	if p.Port < 1 || p.Port > 65535 {
		return fmt.Errorf("invalid proxy port")
	}
	return nil
}

// Address is host:port.
func (p ProxyConfig) Address() string {
	return net.JoinHostPort(strings.TrimSpace(p.Host), strconv.Itoa(p.Port))
}

// NewTransport builds the HTTP transport: direct when p is nil, else through the proxy only
// (never a direct fallback; NO_PROXY and HTTP_PROXY of the environment are ignored).
func NewTransport(p *ProxyConfig, timeout time.Duration) (*http.Transport, error) {
	dialer := &net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}
	t := &http.Transport{
		Proxy:                 nil,
		DialContext:           dialer.DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          16,
		MaxIdleConnsPerHost:   8,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: timeout,
	}
	if p == nil {
		return t, nil
	}
	if err := p.Validate(); err != nil {
		return nil, err
	}
	switch p.Scheme {
	case "http", "https":
		u := &url.URL{Scheme: p.Scheme, Host: p.Address()}
		if p.Username != "" {
			u.User = url.UserPassword(p.Username, p.Password)
		}
		t.Proxy = http.ProxyURL(u)
	case "socks5", "socks5h":
		var auth *proxy.Auth
		if p.Username != "" {
			auth = &proxy.Auth{User: p.Username, Password: p.Password}
		}
		sd, err := proxy.SOCKS5("tcp", p.Address(), auth, dialer)
		if err != nil {
			return nil, fmt.Errorf("SOCKS proxy: %w", err)
		}
		cd, ok := sd.(proxy.ContextDialer)
		if !ok {
			return nil, fmt.Errorf("SOCKS proxy: no context dialer")
		}
		if p.Scheme == "socks5h" {
			// the host name goes to the proxy, which resolves it
			t.DialContext = cd.DialContext
		} else {
			t.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
				host, port, err := net.SplitHostPort(addr)
				if err != nil {
					return nil, err
				}
				if net.ParseIP(host) == nil {
					ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
					if err != nil {
						return nil, err
					}
					if len(ips) == 0 {
						return nil, &net.DNSError{Err: "no address", Name: host}
					}
					host = ips[0].IP.String()
				}
				return cd.DialContext(ctx, network, net.JoinHostPort(host, port))
			}
		}
	}
	return t, nil
}

// ProxyTestResult is what a proxy test tells.
type ProxyTestResult struct {
	OK        bool   `json:"ok"`
	Error     string `json:"error,omitempty"`
	LatencyMS int64  `json:"latency_ms"`
	// ExitIP is the address the target saw (when the echo service answered)
	ExitIP string `json:"exit_ip,omitempty"`
}

// TestProxy opens a page through the proxy (target: an address echo service by default) and
// tells the exit address.
func TestProxy(ctx context.Context, p *ProxyConfig, target string) ProxyTestResult {
	t, err := NewTransport(p, 20*time.Second)
	if err != nil {
		return ProxyTestResult{Error: err.Error()}
	}
	defer t.CloseIdleConnections()
	if target == "" {
		target = "https://api.ipify.org"
	}
	client := &http.Client{Transport: t, Timeout: 25 * time.Second}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return ProxyTestResult{Error: "invalid test address"}
	}
	req.Header.Set("User-Agent", DefaultUserAgent)
	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return ProxyTestResult{Error: DescribeNetError(err)}
	}
	defer resp.Body.Close()
	buf := make([]byte, 64)
	n, _ := resp.Body.Read(buf)
	res := ProxyTestResult{OK: resp.StatusCode < 500, LatencyMS: time.Since(start).Milliseconds()}
	if ip := strings.TrimSpace(string(buf[:n])); net.ParseIP(ip) != nil {
		res.ExitIP = ip
	}
	if !res.OK {
		res.Error = fmt.Sprintf("HTTP %d", resp.StatusCode)
	}
	return res
}
