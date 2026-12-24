package core

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"goonhub/internal/data"
)

const testWebhookToken = "abcdefghijklmnopqrstuvwxyz0123456789ABCD"

func TestValidateDiscordWebhookURL(t *testing.T) {
	hosts := []string{"discord.com", "discordapp.com"}
	ok := map[string]string{
		"https://discord.com/api/webhooks/123456789012/" + testWebhookToken:             "https://discord.com/api/webhooks/123456789012/" + testWebhookToken,
		" https://DISCORDAPP.com/api/v10/webhooks/123456789012/" + testWebhookToken:     "https://discordapp.com/api/v10/webhooks/123456789012/" + testWebhookToken,
		"https://discord.com/api/webhooks/123456789012/" + testWebhookToken + "?wait=1": "https://discord.com/api/webhooks/123456789012/" + testWebhookToken,
	}
	for in, want := range ok {
		got, err := ValidateDiscordWebhookURL(in, hosts)
		if err != nil || got != want {
			t.Errorf("%q: %q, %v", in, got, err)
		}
	}
	for _, bad := range []string{
		"http://discord.com/api/webhooks/123456789012/" + testWebhookToken,
		"https://evil.com/api/webhooks/123456789012/" + testWebhookToken,
		"https://discord.com.evil.com/api/webhooks/123456789012/" + testWebhookToken,
		"https://discord.com/api/webhooks/abc/" + testWebhookToken,
		"https://discord.com/api/webhooks/123456789012/short",
		"https://user:pw@discord.com/api/webhooks/123456789012/" + testWebhookToken,
		"https://discord.com:8443/api/webhooks/123456789012/" + testWebhookToken,
		"https://discord.com/api/webhooks/123456789012/" + testWebhookToken + "/github",
		"not a url",
	} {
		if _, err := ValidateDiscordWebhookURL(bad, hosts); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestMaskWebhookURL(t *testing.T) {
	masked := MaskWebhookURL("https://discord.com/api/webhooks/123456789012/" + testWebhookToken)
	if strings.Contains(masked, testWebhookToken[:10]) || !strings.HasSuffix(masked, "ABCD") || !strings.Contains(masked, "123456789012") {
		t.Fatalf("masked %q", masked)
	}
	if m := MaskWebhookURL("::bad"); strings.Contains(m, "bad") {
		t.Fatalf("masked bad %q", m)
	}
}

func TestNormalizeDiscordMention(t *testing.T) {
	ok := map[string]string{
		"":                  "",
		"@here":             "@here",
		" @everyone ":       "@everyone",
		"<@&123456789012>":  "<@&123456789012>",
		"<@!123456789012>":  "<@123456789012>",
		"<@123456789012>":   "<@123456789012>",
		"role:123456789012": "<@&123456789012>",
		"user:123456789012": "<@123456789012>",
	}
	for in, want := range ok {
		got, err := NormalizeDiscordMention(in)
		if err != nil || got != want {
			t.Errorf("%q: %q, %v", in, got, err)
		}
	}
	for _, bad := range []string{"@admins", "<@&abc>", "role:", "hello <@123456789012>"} {
		if _, err := NormalizeDiscordMention(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	am := discordAllowedMentions("<@&123456789012>")
	if len(am.Roles) != 1 || am.Roles[0] != "123456789012" || len(am.Parse) != 0 {
		t.Fatalf("role allowed mentions %+v", am)
	}
	if am := discordAllowedMentions("@here"); len(am.Parse) != 1 || am.Parse[0] != "everyone" {
		t.Fatalf("here allowed mentions %+v", am)
	}
}

func TestFormatDiscordEmbed(t *testing.T) {
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	ev := WebhookEvent{
		Type: WebhookEventScenesAdded, Count: 12, At: at, Path: "/search",
		Items: []WebhookItem{
			{Title: "One *bold*", Path: "/watch/1", Image: sceneImage("1")},
			{Title: "Two", Path: "/watch/2"}, {Title: "Three"}, {Title: "Four"}, {Title: "Five"}, {Title: "Six"},
		},
	}
	w := &data.Webhook{Username: "GoonHub bot", Mention: "<@&123456789012>"}
	p := formatDiscord(ev, w, webhookDiscordFormat{BaseURL: "https://hub.example/", ImageMode: WebhookImagesThumbnail,
		Images: []webhookEmbedImage{{Item: 0, URL: "attachment://scene-1.webp"}}})
	if len(p.Embeds) != 1 {
		t.Fatalf("embeds %d", len(p.Embeds))
	}
	e := p.Embeds[0]
	if e.Title != "12 new scenes" || e.Color != discordColors[WebhookSeveritySuccess] || e.URL != "https://hub.example/search" {
		t.Fatalf("embed head %+v", e)
	}
	if !strings.Contains(e.Description, `• [One \*bold\*](https://hub.example/watch/1)`) || !strings.Contains(e.Description, "• Three") ||
		strings.Contains(e.Description, "Six") || !strings.Contains(e.Description, "…and 7 more") {
		t.Fatalf("digest lines %q", e.Description)
	}
	if e.Thumbnail == nil || e.Thumbnail.URL != "attachment://scene-1.webp" || e.Image != nil {
		t.Fatalf("thumbnail %+v", e.Thumbnail)
	}
	if e.Timestamp != "2026-12-01T10:00:00Z" || e.Footer == nil || !strings.Contains(e.Footer.Text, "New scenes") {
		t.Fatalf("timestamp/footer %+v", e)
	}
	if p.Content != "<@&123456789012>" || len(p.AllowedMentions.Roles) != 1 || p.Username != "GoonHub bot" {
		t.Fatalf("mention/username %+v", p)
	}

	// No public base URL nor image: no links nor thumbnail
	p = formatDiscord(ev, nil, webhookDiscordFormat{ImageMode: WebhookImagesThumbnail})
	if e := p.Embeds[0]; e.URL != "" || e.Thumbnail != nil || strings.Contains(e.Description, "](") {
		t.Fatalf("links without base URL: %+v", e)
	}
	if p.Content != "" || p.AllowedMentions.Parse == nil {
		t.Fatalf("no mention: %+v", p)
	}
	raw, _ := json.Marshal(p)
	if !strings.Contains(string(raw), `"allowed_mentions":{"parse":[]}`) {
		t.Fatalf("pings not disabled: %s", raw)
	}
}

func TestFormatDiscordLimits(t *testing.T) {
	fields := make([]WebhookField, 40)
	for i := range fields {
		fields[i] = WebhookField{Name: "n", Value: strings.Repeat("v", 2000), Inline: true}
	}
	ev := WebhookEvent{Type: WebhookEventAuditAction, Severity: "critical", Title: strings.Repeat("t", 400), Description: strings.Repeat("d", 5000), Fields: fields}
	e := formatDiscord(ev, nil, webhookDiscordFormat{}).Embeds[0]
	if len([]rune(e.Title)) > discordTitleMax || len(e.Fields) > discordFieldsMax {
		t.Fatalf("title %d, fields %d", len([]rune(e.Title)), len(e.Fields))
	}
	total := len([]rune(e.Title)) + len([]rune(e.Description)) + len([]rune(e.Footer.Text))
	for _, f := range e.Fields {
		if len([]rune(f.Value)) > discordFieldValueMax {
			t.Fatalf("field value %d", len([]rune(f.Value)))
		}
		total += len([]rune(f.Name)) + len([]rune(f.Value))
	}
	if total > discordEmbedTotalMax {
		t.Fatalf("embed total %d", total)
	}
	if e.Color != discordColors[WebhookSeverityCritical] {
		t.Fatalf("color %x", e.Color)
	}
}

// fastSender is a sender whose waits are recorded, not slept.
func fastSender(maxAttempts int) (*discordSender, *[]time.Duration) {
	s := newDiscordSender(2*time.Second, maxAttempts, time.Second, time.Minute)
	var waits []time.Duration
	s.sleep = func(ctx context.Context, d time.Duration) bool {
		waits = append(waits, d)
		return ctx.Err() == nil
	}
	return s, &waits
}

func TestDiscordSenderRateLimitThenSuccess(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("request %s %s", r.Method, r.Header.Get("Content-Type"))
		}
		if calls.Add(1) == 1 {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"message":"You are being rate limited.","retry_after":1.5,"global":false}`))
			return
		}
		w.Header().Set("X-RateLimit-Remaining", "0")
		w.Header().Set("X-RateLimit-Reset-After", "2")
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	s, waits := fastSender(3)
	rs := &webhookRateState{}
	res := s.send(context.Background(), srv.URL, []byte(`{}`), "application/json", rs)
	if !res.OK || res.Attempts != 1 || calls.Load() != 2 {
		t.Fatalf("result %+v, calls %d", res, calls.Load())
	}
	if len(*waits) != 1 || (*waits)[0] < 1400*time.Millisecond || (*waits)[0] > 1500*time.Millisecond {
		t.Fatalf("rate limit wait %v", *waits)
	}
	// the empty bucket delays the next call
	if until := time.Until(rs.notBefore); until < time.Second || until > 2*time.Second {
		t.Fatalf("bucket reset not honored: %v", until)
	}
}

func TestDiscordSenderRetriesServerErrors(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) < 3 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	s, waits := fastSender(5)
	res := s.send(context.Background(), srv.URL, []byte(`{}`), "application/json", &webhookRateState{})
	if !res.OK || res.Attempts != 3 {
		t.Fatalf("result %+v", res)
	}
	if len(*waits) != 2 || (*waits)[0] != time.Second || (*waits)[1] != 2*time.Second {
		t.Fatalf("backoff %v", *waits)
	}

	// attempts exhausted
	calls.Store(-10)
	s, _ = fastSender(2)
	res = s.send(context.Background(), srv.URL, []byte(`{}`), "application/json", &webhookRateState{})
	if res.OK || res.Attempts != 2 || res.HTTPStatus != http.StatusBadGateway {
		t.Fatalf("exhausted %+v", res)
	}
}

func TestDiscordSenderGoneAndClientErrors(t *testing.T) {
	status := http.StatusNotFound
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"message":"Cannot send an empty message","code":50006}`))
	}))
	defer srv.Close()
	s, _ := fastSender(5)
	res := s.send(context.Background(), srv.URL, []byte(`{}`), "application/json", &webhookRateState{})
	if res.OK || !res.Gone || calls.Load() != 1 {
		t.Fatalf("404: %+v, calls %d", res, calls.Load())
	}
	status = http.StatusBadRequest
	res = s.send(context.Background(), srv.URL, []byte(`{}`), "application/json", &webhookRateState{})
	if res.OK || res.Gone || calls.Load() != 2 || !strings.Contains(res.Error, "Cannot send an empty message") {
		t.Fatalf("400: %+v", res)
	}
}

func TestDiscordSenderErrorsHideTheURL(t *testing.T) {
	s, _ := fastSender(1)
	url := "http://127.0.0.1:1/api/webhooks/123456789012/" + testWebhookToken
	res := s.send(context.Background(), url, []byte(`{}`), "application/json", &webhookRateState{})
	if res.OK || res.Error == "" || strings.Contains(res.Error, testWebhookToken) || strings.Contains(res.Error, "webhooks/") {
		t.Fatalf("error leaks the URL: %q", res.Error)
	}
}

func TestDiscordSenderStopsWhenCancelled(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	s := newDiscordSender(time.Second, 5, time.Hour, time.Hour)
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(50 * time.Millisecond)
		cancel()
	}()
	done := make(chan webhookDeliveryResult)
	go func() { done <- s.send(ctx, srv.URL, []byte(`{}`), "application/json", &webhookRateState{}) }()
	select {
	case res := <-done:
		if res.OK || res.Attempts != 1 {
			t.Fatalf("cancelled %+v", res)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("send did not stop on cancel")
	}
}
