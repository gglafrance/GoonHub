package core

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"

	"go.uber.org/zap"
)

func writeWebhookTestImage(t *testing.T, path string, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFileWebhookImageSource(t *testing.T) {
	thumbs, actors, studios := t.TempDir(), t.TempDir(), t.TempDir()
	writeWebhookTestImage(t, filepath.Join(thumbs, "7_thumb_sm.webp"), "small")
	writeWebhookTestImage(t, filepath.Join(thumbs, "7_thumb_lg.webp"), "large")
	writeWebhookTestImage(t, filepath.Join(thumbs, "8_thumb_sm.webp"), "only small")
	writeWebhookTestImage(t, filepath.Join(actors, "jane.JPEG"), "jane")
	writeWebhookTestImage(t, filepath.Join(studios, "logo.png"), strings.Repeat("x", 50))
	writeWebhookTestImage(t, filepath.Join(studios, "notes.txt"), "text")
	src := &FileWebhookImageSource{
		ThumbnailDir: thumbs, ActorImageDir: actors, StudioLogoDir: studios, MaxBytes: 20,
		ActorImage: func(id string) (string, error) {
			switch id {
			case "1":
				return "/actor-images/jane.JPEG", nil
			case "2":
				return "https://cdn.example/jane.jpg", nil
			case "3":
				return "/actor-images/../secret.jpg", nil
			}
			return "", errors.New("not found")
		},
		StudioLogo: func(id string) (string, error) {
			if id == "txt" {
				return "/studio-logos/notes.txt", nil
			}
			return "/studio-logos/logo.png", nil
		},
	}
	ctx := context.Background()
	load := func(kind, id string, large bool) (*WebhookImageFile, error) {
		return src.Load(ctx, WebhookImage{Kind: kind, ID: id}, large)
	}

	if f, err := load(WebhookImageScene, "7", false); err != nil || string(f.Data) != "small" || f.ContentType != "image/webp" || f.Ext != ".webp" {
		t.Fatalf("small thumbnail %+v %v", f, err)
	}
	if f, err := load(WebhookImageScene, "7", true); err != nil || string(f.Data) != "large" {
		t.Fatalf("large thumbnail %+v %v", f, err)
	}
	if f, err := load(WebhookImageScene, "8", true); err != nil || string(f.Data) != "only small" {
		t.Fatalf("large falls back to small: %+v %v", f, err)
	}
	if f, err := load(WebhookImageActor, "1", false); err != nil || string(f.Data) != "jane" || f.ContentType != "image/jpeg" || f.Ext != ".jpg" {
		t.Fatalf("actor file %+v %v", f, err)
	}
	if f, err := load(WebhookImageActor, "2", false); err != nil || f.URL != "https://cdn.example/jane.jpg" || f.Data != nil {
		t.Fatalf("external actor image %+v %v", f, err)
	}
	missing := map[string][2]string{
		"scene without thumbnail": {WebhookImageScene, "9"},
		"scene id not a number":   {WebhookImageScene, "../7"},
		"path out of the dir":     {WebhookImageActor, "3"},
		"unknown actor":           {WebhookImageActor, "4"},
		"logo over MaxBytes":      {WebhookImageStudio, "1"},
		"not an image":            {WebhookImageStudio, "txt"},
		"unknown kind":            {"user", "1"},
	}
	for name, c := range missing {
		if f, err := load(c[0], c[1], false); !errors.Is(err, errWebhookImageMissing) || f != nil {
			t.Errorf("%s: %+v %v", name, f, err)
		}
	}
}

func TestWebhookImageSlots(t *testing.T) {
	ev := WebhookEvent{Items: []WebhookItem{
		{Title: "a", Image: sceneImage("1")}, {Title: "b"}, {Title: "c", Image: sceneImage("3")},
		{Title: "d", Image: sceneImage("4")}, {Title: "e", Image: sceneImage("5")}, {Title: "f", Image: sceneImage("6")},
	}}
	if s := webhookImageSlots(ev, WebhookImagesOff); s != nil {
		t.Fatalf("off: %+v", s)
	}
	if s := webhookImageSlots(ev, WebhookImagesThumbnail); len(s) != 1 || s[0].Item != 0 || s[0].Image.ID != "1" {
		t.Fatalf("thumbnail: %+v", s)
	}
	s := webhookImageSlots(ev, WebhookImagesLarge)
	if len(s) != webhookLargeImages || s[1].Item != 2 || s[3].Image.ID != "5" {
		t.Fatalf("large: %+v", s)
	}
	ev.Image = &WebhookImage{Kind: WebhookImageActor, ID: "9"}
	if s := webhookImageSlots(ev, WebhookImagesThumbnail); len(s) != 1 || s[0].Item != -1 || s[0].Image.Kind != WebhookImageActor {
		t.Fatalf("event image first: %+v", s)
	}
	if auditResourceImage("scene", "1,2") != nil || auditResourceImage("playlist", "3") != nil || sceneImage("0") != nil {
		t.Fatal("no image expected")
	}
	if img := auditResourceImage("studio", "abc-uuid"); img == nil || img.Kind != WebhookImageStudio {
		t.Fatalf("studio image %+v", img)
	}
}

func TestFormatDiscordLargeImages(t *testing.T) {
	ev := WebhookEvent{Type: WebhookEventScenesAdded, Count: 3, Items: []WebhookItem{
		{Title: "One", Path: "/watch/1"}, {Title: "Two", Path: "/watch/2"}, {Title: "Three", Path: "/watch/3"},
	}}
	opts := webhookDiscordFormat{BaseURL: "https://hub.example", ImageMode: WebhookImagesLarge, Images: []webhookEmbedImage{
		{Item: 0, URL: "attachment://scene-1.webp"}, {Item: 2, URL: "attachment://scene-2.webp"},
	}}
	p := formatDiscord(ev, nil, opts)
	if len(p.Embeds) != 2 {
		t.Fatalf("embeds %+v", p.Embeds)
	}
	if e := p.Embeds[0]; e.Image == nil || e.Image.URL != "attachment://scene-1.webp" || e.Thumbnail != nil {
		t.Fatalf("main embed %+v", e)
	}
	if e := p.Embeds[1]; e.Title != "Three" || e.URL != "https://hub.example/watch/3" || e.Image == nil || e.Image.URL != "attachment://scene-2.webp" || e.Color != p.Embeds[0].Color {
		t.Fatalf("item embed %+v", e)
	}
	// Thumbnail mode: only the first image, on the right
	opts.ImageMode = WebhookImagesThumbnail
	p = formatDiscord(ev, nil, opts)
	if len(p.Embeds) != 1 || p.Embeds[0].Thumbnail == nil || p.Embeds[0].Image != nil {
		t.Fatalf("thumbnail mode %+v", p.Embeds)
	}
	stripped := withoutAttachedImages(formatDiscord(ev, nil, webhookDiscordFormat{ImageMode: WebhookImagesLarge, Images: []webhookEmbedImage{
		{Item: 0, URL: "https://cdn.example/a.jpg"}, {Item: 1, URL: "attachment://scene-1.webp"},
	}}))
	if len(stripped.Embeds) != 1 || stripped.Embeds[0].Image == nil || stripped.Embeds[0].Image.URL != "https://cdn.example/a.jpg" {
		t.Fatalf("without attached images %+v", stripped.Embeds)
	}
}

func TestEncodeDiscordMessage(t *testing.T) {
	p := DiscordPayload{Embeds: []DiscordEmbed{{Title: "t", Image: &DiscordEmbedImage{URL: "attachment://scene-1.webp"}}}}
	body, ct, err := encodeDiscordMessage(p, nil)
	if err != nil || ct != "application/json" || strings.Contains(string(body), "attachments") {
		t.Fatalf("json body %s %s %v", body, ct, err)
	}
	files := []webhookAttachment{{Name: "scene-1.webp", ContentType: "image/webp", Data: []byte("img")}}
	body, ct, err = encodeDiscordMessage(p, files)
	if err != nil {
		t.Fatal(err)
	}
	payload, got := readDiscordMultipart(t, ct, body)
	if len(payload.Attachments) != 1 || payload.Attachments[0].Filename != "scene-1.webp" || payload.Embeds[0].Title != "t" {
		t.Fatalf("payload_json %+v", payload)
	}
	if string(got["files[0]"]) != "img" {
		t.Fatalf("files %v", got)
	}
}

// readDiscordMultipart decodes a multipart message: payload_json and the files by field.
func readDiscordMultipart(t *testing.T, contentType string, body []byte) (DiscordPayload, map[string][]byte) {
	t.Helper()
	mt, params, err := mime.ParseMediaType(contentType)
	if err != nil || mt != "multipart/form-data" {
		t.Fatalf("content type %q %v", contentType, err)
	}
	mr := multipart.NewReader(strings.NewReader(string(body)), params["boundary"])
	var payload DiscordPayload
	files := map[string][]byte{}
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(part)
		if part.FormName() == "payload_json" {
			if err := json.Unmarshal(b, &payload); err != nil {
				t.Fatal(err)
			}
			continue
		}
		files[part.FormName()] = b
	}
	return payload, files
}

type fakeImageSource struct{ sample uint }

func (f fakeImageSource) Load(_ context.Context, img WebhookImage, large bool) (*WebhookImageFile, error) {
	if img.ID == "404" {
		return nil, errWebhookImageMissing
	}
	size := "sm"
	if large {
		size = "lg"
	}
	return &WebhookImageFile{Data: []byte(img.ID + "-" + size), ContentType: "image/webp", Ext: ".webp"}, nil
}

func (f fakeImageSource) SampleScene(context.Context) (uint, error) { return f.sample, nil }

func TestWebhookDeliveryWithImages(t *testing.T) {
	type request struct {
		payload DiscordPayload
		files   map[string][]byte
		json    bool
	}
	var mu sync.Mutex
	var got []request
	tooLarge := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		req := request{}
		if strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			req.json = true
			_ = json.Unmarshal(b, &req.payload)
		} else {
			req.payload, req.files = readDiscordMultipart(t, r.Header.Get("Content-Type"), b)
		}
		mu.Lock()
		got = append(got, req)
		reject := tooLarge && !req.json
		mu.Unlock()
		if reject {
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	// the handler runs on the server's goroutines: read and reset under the lock
	take := func() []request {
		mu.Lock()
		defer mu.Unlock()
		out := got
		got = nil
		return out
	}
	setTooLarge := func(v bool) {
		mu.Lock()
		tooLarge = v
		mu.Unlock()
	}

	cfg := testWebhookConfig()
	cfg.IncludeImages = true
	hook := data.Webhook{ID: 1, URL: srv.URL, Enabled: true, Events: data.WebhookEventList{WebhookEventScenesAdded}, ImageMode: WebhookImagesLarge}
	repo := newFakeWebhookRepo(hook)
	s := NewWebhookService(repo, cfg, nil, nil, zap.NewNop())
	s.SetImageSource(fakeImageSource{sample: 42})
	ev := WebhookEvent{Type: WebhookEventScenesAdded, Count: 3, Items: []WebhookItem{
		{Title: "One", Image: sceneImage("1")}, {Title: "Gone", Image: sceneImage("404")}, {Title: "Three", Image: sceneImage("3")},
	}}
	s.deliver(context.Background(), &hook, &webhookQueue{}, ev)
	reqs := take()
	if len(reqs) != 1 || reqs[0].json {
		t.Fatalf("requests %+v", reqs)
	}
	r := reqs[0]
	if len(r.files) != 2 || string(r.files["files[0]"]) != "1-lg" || string(r.files["files[1]"]) != "3-lg" {
		t.Fatalf("files %v", r.files)
	}
	if len(r.payload.Embeds) != 2 || r.payload.Embeds[0].Image.URL != "attachment://scene-1.webp" ||
		r.payload.Embeds[1].Title != "Three" || r.payload.Embeds[1].Image.URL != "attachment://scene-2.webp" {
		t.Fatalf("embeds %+v", r.payload.Embeds)
	}

	// Server switch off: a plain JSON message
	s.cfg.IncludeImages = false
	s.deliver(context.Background(), &hook, &webhookQueue{}, ev)
	if reqs := take(); len(reqs) != 1 || !reqs[0].json || reqs[0].payload.Embeds[0].Image != nil {
		t.Fatalf("images sent with include_images off: %+v", reqs)
	}

	// Discord refuses the files (413): sent again without them
	s.cfg.IncludeImages = true
	setTooLarge(true)
	s.deliver(context.Background(), &hook, &webhookQueue{}, ev)
	if reqs := take(); len(reqs) != 2 || reqs[0].json || !reqs[1].json || len(reqs[1].payload.Embeds) != 1 || reqs[1].payload.Embeds[0].Image != nil {
		t.Fatalf("413 fallback %+v", reqs)
	}
	if n := repo.deliveryCount(); n != 3 || repo.deliveries[2].Status != data.WebhookDeliverySuccess {
		t.Fatalf("deliveries %+v", repo.deliveries)
	}

	// The test message shows the newest scene's thumbnail
	setTooLarge(false)
	res, err := s.Test(context.Background(), 1)
	if reqs := take(); err != nil || !res.OK || len(reqs) != 1 || string(reqs[0].files["files[0]"]) != "42-lg" {
		t.Fatalf("test message %+v %v %+v", res, err, reqs)
	}
}

func TestWebhookImageModeInputAndPreview(t *testing.T) {
	cfg := testWebhookConfig()
	cfg.IncludeImages = true
	s := NewWebhookService(newFakeWebhookRepo(), cfg, nil, nil, zap.NewNop())
	in := WebhookInput{Name: "a", URL: validURL(), Events: []string{WebhookEventScanStarted}}
	if err := s.validateInput(&in, true); err != nil || in.ImageMode != WebhookImagesOff {
		t.Fatalf("default mode %q %v", in.ImageMode, err)
	}
	in.ImageMode = "huge"
	if err := s.validateInput(&in, true); !apperrors.IsValidation(err) {
		t.Fatalf("bad mode: %v", err)
	}
	p, err := s.Preview(WebhookPreviewInput{EventType: WebhookEventScenesAdded, ImageMode: WebhookImagesLarge})
	if err != nil || len(p.Embeds) != 3 || p.Embeds[0].Image == nil || !strings.HasPrefix(p.Embeds[0].Image.URL, "attachment://") {
		t.Fatalf("large preview %+v %v", p, err)
	}
	p, err = s.Preview(WebhookPreviewInput{EventType: WebhookEventScenesAdded, ImageMode: WebhookImagesThumbnail})
	if err != nil || len(p.Embeds) != 1 || p.Embeds[0].Thumbnail == nil {
		t.Fatalf("thumbnail preview %+v %v", p, err)
	}
	p, err = s.Preview(WebhookPreviewInput{EventType: WebhookEventScanStarted, ImageMode: WebhookImagesLarge})
	if err != nil || len(p.Embeds) != 1 || p.Embeds[0].Image != nil {
		t.Fatalf("event without image %+v %v", p, err)
	}
}
