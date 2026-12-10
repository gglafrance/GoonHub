package trackers

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestParseSize(t *testing.T) {
	cases := map[string]int64{
		"1.50 GB":             1610612736,
		"4.97 GiB":            5336496865,
		"228.62 MiB":          239725445,
		"1,612,924,116 bytes": 1612924116,
		"(1,612,924,116 B)":   1612924116,
		"1,5 GB":              1610612736,
		"102.1 KiB":           104550,
		"N/A":                 0,
		"700 B":               700,
		"2 TB":                2199023255552,
	}
	for in, want := range cases {
		if got := ParseSize(in); got != want {
			t.Errorf("ParseSize(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestParseInt(t *testing.T) {
	cases := map[string]int{"82|": 82, "1×": 1, "1,234 times": 1234, "N/A": 0, "2 0": 2, "0.2500": 0}
	for in, want := range cases {
		if got := ParseInt(in); got != want {
			t.Errorf("ParseInt(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestPlainText(t *testing.T) {
	in := "[color=#232323]Big[/color] <b>bold</b><br>line 2 &amp; more[url=http://x]link[/url]<br><br><br>end"
	if got := PlainText(in); got != "Big bold\nline 2 & morelink\n\nend" {
		t.Fatalf("PlainText = %q", got)
	}
}

func TestParseCookieHeader(t *testing.T) {
	cs := ParseCookieHeader("Cookie: a=1; b=\"2\"; a=3;  ; c")
	if len(cs) != 2 || cs[0].Name != "a" || cs[0].Value != "1" || cs[1].Value != "2" {
		t.Fatalf("cookies = %+v", cs)
	}
}

func TestHostAllowed(t *testing.T) {
	if !HostAllowed("static.gaytor.rent", []string{"gaytor.rent"}) || !HostAllowed("gaytor.rent", []string{"gaytor.rent"}) {
		t.Fatal("subdomain refused")
	}
	if HostAllowed("evilgaytor.rent", []string{"gaytor.rent"}) || HostAllowed("127.0.0.1", []string{"gaytor.rent"}) {
		t.Fatal("foreign host allowed")
	}
}

func TestPacerSpacesBackgroundAndLetsInteractiveFirst(t *testing.T) {
	now := time.Unix(1000, 0)
	var mu sync.Mutex
	var slept []time.Duration
	p := NewPacer(3*time.Second, 500*time.Millisecond)
	p.now = func() time.Time { return now }
	p.sleep = func(_ context.Context, d time.Duration) error {
		mu.Lock()
		slept = append(slept, d)
		mu.Unlock()
		return nil
	}
	ctx := context.Background()
	_ = p.Wait(ctx, false) // t=0
	_ = p.Wait(ctx, false) // waits 3 s
	_ = p.Wait(ctx, true)  // interactive: only the gap after the last one (t=3.5)
	_ = p.Wait(ctx, false) // background: 3 s after the interactive one (t=6.5)
	want := []time.Duration{3 * time.Second, 3500 * time.Millisecond, 6500 * time.Millisecond}
	if len(slept) != len(want) {
		t.Fatalf("slept = %v", slept)
	}
	for i := range want {
		if slept[i] != want[i] {
			t.Fatalf("slept = %v, want %v", slept, want)
		}
	}
}

func TestSessionMapsStatusesAndHidesURLs(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/slow":
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
		case "/down":
			w.WriteHeader(http.StatusBadGateway)
		case "/img.jpg":
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write([]byte{0xff, 0xd8, 0xff})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	s, err := NewSession(SessionConfig{BaseURL: srv.URL, Interval: time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := s.Get(ctx, "slow", nil, nil); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("429 err = %v", err)
	}
	if _, err := s.Get(ctx, "down", nil, nil); !errors.Is(err, ErrUnreachable) {
		t.Fatalf("502 err = %v", err)
	}
	if _, err := s.Get(ctx, "missing", nil, nil); !errors.Is(err, ErrNotFound) {
		t.Fatalf("404 err = %v", err)
	}
	host, _, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	if _, _, err := s.Image(ctx, srv.URL+"/img.jpg", []string{"example.org"}); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("foreign image err = %v", err)
	}
	data, ct, err := s.Image(ctx, srv.URL+"/img.jpg", []string{host})
	if err != nil || ct != "image/jpeg" || len(data) != 3 {
		t.Fatalf("image = %v %q %v", data, ct, err)
	}
	// a connection failure does not reveal the address or the query
	dead, _ := NewSession(SessionConfig{BaseURL: "http://127.0.0.1:1", Interval: time.Millisecond, Timeout: 2 * time.Second})
	_, err = dead.Get(ctx, "x", map[string][]string{"passkey": {"SECRET"}}, nil)
	if !errors.Is(err, ErrUnreachable) || strings.Contains(err.Error(), "SECRET") || strings.Contains(err.Error(), "127.0.0.1") {
		t.Fatalf("dead err = %v", err)
	}
}

func TestProxyValidate(t *testing.T) {
	if err := (ProxyConfig{Scheme: "socks5h", Host: "proxy", Port: 1080}).Validate(); err != nil {
		t.Fatal(err)
	}
	for _, p := range []ProxyConfig{{Scheme: "ftp", Host: "h", Port: 1}, {Scheme: "socks5", Host: "", Port: 1}, {Scheme: "http", Host: "h", Port: 0}, {Scheme: "http", Host: "a@b", Port: 1}} {
		if p.Validate() == nil {
			t.Fatalf("accepted %+v", p)
		}
	}
	tr, err := NewTransport(&ProxyConfig{Scheme: "http", Host: "proxy", Port: 3128, Username: "u", Password: "p"}, time.Second)
	if err != nil || tr.Proxy == nil {
		t.Fatalf("http proxy transport = %v", err)
	}
	direct, _ := NewTransport(nil, time.Second)
	if direct.Proxy != nil {
		t.Fatal("direct transport uses the environment proxy")
	}
}
