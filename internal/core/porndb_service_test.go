package core

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

// pornDBTransport answers the requests of the service without any network, by path and query.
type pornDBTransport struct {
	t       *testing.T
	answers map[string]pornDBAnswer
}

type pornDBAnswer struct {
	status int
	body   string
	err    error // the request fails
	cut    bool  // the body cannot be read
}

type cutBody struct{}

func (cutBody) Read([]byte) (int, error) { return 0, errors.New("connection cut") }
func (cutBody) Close() error             { return nil }

func (p *pornDBTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Method != http.MethodGet || req.URL.Host != "api.theporndb.net" || req.URL.Scheme != "https" ||
		req.Header.Get("Authorization") != "Bearer key" || req.Header.Get("Accept") != "application/json" {
		p.t.Errorf("unexpected request: %s %s %v", req.Method, req.URL, req.Header)
	}
	a, ok := p.answers[req.URL.RequestURI()]
	if !ok {
		p.t.Errorf("unexpected request URI %q", req.URL.RequestURI())
	}
	if a.err != nil {
		return nil, a.err
	}
	resp := &http.Response{StatusCode: a.status, Header: http.Header{}, Request: req, Body: io.NopCloser(strings.NewReader(a.body))}
	if a.cut {
		resp.Body = cutBody{}
	}
	return resp, nil
}

func newTestPornDBService(t *testing.T, answers map[string]pornDBAnswer) (*PornDBService, *observer.ObservedLogs) {
	t.Helper()
	logs, seen := observer.New(zap.InfoLevel)
	s := NewPornDBService("key", zap.New(logs))
	s.client = &http.Client{Transport: &pornDBTransport{t: t, answers: answers}}
	return s, seen
}

func wantJSON(t *testing.T, name string, got any, want string) {
	t.Helper()
	b, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != want {
		t.Errorf("%s:\n got %s\nwant %s", name, b, want)
	}
}

func TestPornDBService_NotConfigured(t *testing.T) {
	s := NewPornDBService("", zap.NewNop())
	for name, call := range pornDBCalls(s) {
		if err := call(); err == nil || err.Error() != "PornDB API key is not configured" {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// pornDBCalls are the calls making one request each (the query or ID is "a b" or "x1").
func pornDBCalls(s *PornDBService) map[string]func() error {
	return map[string]func() error{
		"/performers?q=a+b":   func() error { _, err := s.SearchPerformers("a b"); return err },
		"/performers/x1":      func() error { _, err := s.GetPerformerDetails("x1"); return err },
		"/performer-sites/x1": func() error { _, err := s.GetPerformerSiteDetails("x1"); return err },
		"/scenes?parse=a+b":   func() error { _, err := s.SearchScenes(SceneSearchOptions{Title: "a b"}); return err },
		"/scenes/x1":          func() error { _, err := s.GetSceneDetails("x1"); return err },
		"/sites?q=a+b":        func() error { _, err := s.SearchSites("a b"); return err },
		"/sites/x1":           func() error { _, err := s.GetSiteDetails("x1"); return err },
	}
}

func TestPornDBService_Failures(t *testing.T) {
	warnings := map[string]string{
		"/performers?q=a+b":   "PornDB performers search failed",
		"/performers/x1":      "PornDB get performer failed",
		"/performer-sites/x1": "PornDB get performer-site failed",
		"/scenes?parse=a+b":   "PornDB scene search failed",
		"/scenes/x1":          "PornDB get scene failed",
		"/sites?q=a+b":        "PornDB site search failed",
		"/sites/x1":           "PornDB get site failed",
	}
	for uri, warning := range warnings {
		detail := !strings.Contains(uri, "?")
		for _, c := range []struct {
			name   string
			answer pornDBAnswer
			want   string
		}{
			{"status", pornDBAnswer{status: 503, body: "busy"}, "PornDB API returned status 503"},
			{"request", pornDBAnswer{err: errors.New("no route")}, `failed to execute request: Get "https://api.theporndb.net` + uri + `": no route`},
			{"json", pornDBAnswer{status: 200, body: `[`}, "failed to decode response: unexpected "},
			{"cut", pornDBAnswer{status: 200, cut: true}, map[bool]string{
				true:  "failed to read response body: connection cut",
				false: "failed to decode response: connection cut",
			}[detail]},
		} {
			s, logs := newTestPornDBService(t, map[string]pornDBAnswer{uri: c.answer})
			err := pornDBCalls(s)[uri]()
			if err == nil || !strings.HasPrefix(err.Error(), c.want) {
				t.Errorf("%s %s: error %v, want %q", uri, c.name, err, c.want)
			}
			entries := logs.All()
			if c.name != "status" {
				if len(entries) != 0 {
					t.Errorf("%s %s: unexpected logs %v", uri, c.name, entries)
				}
				continue
			}
			fields := map[string]any{"status": int64(503), "body": "busy"}
			if detail {
				fields["id"] = "x1"
			}
			if len(entries) != 1 || entries[0].Message != warning || !reflect.DeepEqual(entries[0].ContextMap(), fields) {
				t.Errorf("%s: logs %v, want %q %v", uri, entries, warning, fields)
			}
		}
	}
}

func TestPornDBService_SearchPerformers(t *testing.T) {
	const performers = `{"data":[{"id":"1","slug":"ann","name":"Ann"},{"id":"1","name":"Twice"},{"id":"2","name":"Bob","image":"b.jpg"}]}`
	const sites = `{"data":[{"id":"2","name":"Other"},{"id":"3","name":"Cy","thumbnail":"t.jpg","bio":"hi"},{"id":"4","name":"Di","image":"i.jpg","thumbnail":"t.jpg"}]}`
	s, _ := newTestPornDBService(t, map[string]pornDBAnswer{
		"/performers?q=a+b":      {status: 200, body: performers},
		"/performer-sites?q=a+b": {status: 200, body: sites},
	})
	got, err := s.SearchPerformers("a b")
	if err != nil {
		t.Fatal(err)
	}
	wantJSON(t, "merged", got, `[{"id":"1","slug":"ann","name":"Ann"},{"id":"2","slug":"","name":"Bob","image":"b.jpg"},`+
		`{"id":"3","slug":"","name":"Cy","image":"t.jpg","bio":"hi"},{"id":"4","slug":"","name":"Di","image":"i.jpg"}]`)

	// The performer sites are optional: their failure keeps the performers, not deduplicated
	s, logs := newTestPornDBService(t, map[string]pornDBAnswer{
		"/performers?q=a+b":      {status: 200, body: performers},
		"/performer-sites?q=a+b": {status: 500, body: "oops"},
	})
	got, err = s.SearchPerformers("a b")
	if err != nil || len(got) != 3 {
		t.Fatalf("without the sites: %v %v", got, err)
	}
	var messages []string
	for _, e := range logs.All() {
		messages = append(messages, e.Message)
	}
	if want := []string{"PornDB performer-sites search failed", "failed to search performer-sites, continuing with performers only"}; !reflect.DeepEqual(messages, want) {
		t.Fatalf("logs: %q", messages)
	}
}

func TestPornDBService_Details(t *testing.T) {
	s, _ := newTestPornDBService(t, map[string]pornDBAnswer{
		"/performers/x1": {status: 200, body: `{"data":{"id":"x1","slug":"ann","name":"Ann","image":"i.jpg","bio":"b","aliases":["A"],"extras":{
			"gender":"Female","birthday":"1990-01-02","deathday":"2020-01-02","birthplace":"Paris","astrology":"Leo","ethnicity":"e","nationality":"FR",
			"hair_colour":"Red","eye_colour":"Blue","weight":"50kg","height":"160cm","measurements":"m","cupsize":"B","tattoos":"t","piercings":"p",
			"career_start_year":2010,"career_end_year":2015,"fake_boobs":true,"same_sex_only":false}}}`},
		"/performers/x2": {status: 200, body: `{"data":{"id":"x2","slug":"bob","name":"Bob"}}`},
		"/performer-sites/x1": {status: 200, body: `{"data":{"id":"x1","name":"Ann","thumbnail":"t.jpg","aliases":["A"],"extra":{
			"gender":"Female","birthday":"1990-01-02","birthplace":"Paris","astrology":"Leo","ethnicity":"e","nationality":"FR",
			"haircolor":"Red","eye_colour":"Blue","weight":"unknown","height":"5 ft","measurements":"m","cupsize":"B","tattoos":"t","piercings":"p","fakeboobs":false}}}`},
		"/scenes/x1": {status: 200, body: `{"data":{"id":"x1","title":"T","description":"d","date":"2020-01-02","duration":60,"image":"i.jpg","poster":"p.jpg",
			"background":{"large":"bg.jpg"},"site":{"name":"S","url":"u"},"performers":[{"id":"1","name":"Ann","image":"a.jpg"}],"tags":[{"id":4,"name":"Kiss"}],
			"markers":[{"id":5,"title":"Start","start_time":3,"end_time":9,"created_at":"c"}]}}`},
		"/scenes?":  {status: 200, body: `{"data":[{"id":"x2","title":"U","image":"i.jpg","background":{"small":"s.jpg"}}]}`},
		"/scenes":   {status: 200, body: `{"data":[]}`},
		"/sites/x1": {status: 200, body: `{"data":{"id":7,"uuid":"u","name":"Site","short_name":"s","url":"l","bio":"b","rating":4.5,"logo":"lo","favicon":"f","poster":"p","network":{"id":8,"name":"Net"},"parent":{"id":9,"name":"Par"}}}`},
		"/sites?q=": {status: 200, body: `{"data":[{"id":7,"name":"Site"}]}`},
	})
	check := func(name string, got any, err error, want string) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		wantJSON(t, name, got, want)
	}
	performer, err := s.GetPerformerDetails("x1")
	check("performer", performer, err, `{"id":"x1","slug":"ann","name":"Ann","image":"i.jpg","bio":"b","aliases":["A"],"gender":"Female","birthday":"1990-01-02","deathday":"2020-01-02",`+
		`"birthplace":"Paris","astrology":"Leo","ethnicity":"e","nationality":"FR","hair_colour":"Red","eye_colour":"Blue","height":160,"weight":50,"measurements":"m","cupsize":"B",`+
		`"tattoos":"t","piercings":"p","career_start_year":2010,"career_end_year":2015,"fake_boobs":true,"same_sex_only":false}`)
	performer, err = s.GetPerformerDetails("x2")
	check("performer without extras", performer, err, `{"id":"x2","slug":"bob","name":"Bob"}`)
	performer, err = s.GetPerformerSiteDetails("x1")
	check("performer site", performer, err, `{"id":"x1","slug":"","name":"Ann","image":"t.jpg","aliases":["A"],"gender":"Female","birthday":"1990-01-02",`+
		`"birthplace":"Paris","astrology":"Leo","ethnicity":"e","nationality":"FR","hair_colour":"Red","eye_colour":"Blue","height":5,"measurements":"m","cupsize":"B",`+
		`"tattoos":"t","piercings":"p","fake_boobs":false}`)
	scene, err := s.GetSceneDetails("x1")
	check("scene", scene, err, `{"id":"x1","title":"T","description":"d","date":"2020-01-02","duration":60,"image":"bg.jpg","poster":"p.jpg","site":{"name":"S","url":"u"},`+
		`"performers":[{"id":"1","name":"Ann","image":"a.jpg"}],"tags":[{"id":4,"name":"Kiss"}],"markers":[{"id":5,"title":"Start","start_time":3,"end_time":9,"created_at":"c"}]}`)
	scenes, err := s.SearchScenes(SceneSearchOptions{})
	check("scenes", scenes, err, `[{"id":"x2","title":"U","image":"i.jpg"}]`)
	site, err := s.GetSiteDetails("x1")
	check("site", site, err, `{"id":"7","uuid":"u","name":"Site","short_name":"s","url":"l","description":"b","rating":4.5,"logo":"lo","favicon":"f","poster":"p",`+
		`"network":"Net","parent":"Par","network_id":"8","parent_id":"9"}`)
	sites, err := s.SearchSites("")
	check("sites", sites, err, `[{"id":"7","name":"Site"}]`)
}
