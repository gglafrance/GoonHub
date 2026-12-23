package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/textproto"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"goonhub/internal/scenethumb"
)

// Image modes of a webhook (data.Webhook.ImageMode): no image, a small thumbnail on the right
// of the embed, or a large image under it (several for a digest).
const (
	WebhookImagesOff       = "off"
	WebhookImagesThumbnail = "thumbnail"
	WebhookImagesLarge     = "large"
)

// ValidWebhookImageMode reports whether m is an image mode.
func ValidWebhookImageMode(m string) bool {
	return m == WebhookImagesOff || m == WebhookImagesThumbnail || m == WebhookImagesLarge
}

// Kinds of the images an event can show.
const (
	WebhookImageScene  = "scene"  // the scene thumbnail (cover)
	WebhookImageActor  = "actor"  // the actor picture
	WebhookImageStudio = "studio" // the studio logo
)

// webhookLargeImages is how many images a large mode message shows at most (the first one in
// the main embed, the others in their own embeds).
const webhookLargeImages = 4

// WebhookImage points to the image of an event or of a digest item. It is resolved to a file
// when the message is sent (the file is attached to the message: Discord never fetches
// anything from GoonHub, so it works behind a login).
type WebhookImage struct {
	Kind string `json:"kind"`
	// ID is the resource ID (a number, or a UUID for actors and studios)
	ID string `json:"id"`
}

func sceneImage(id string) *WebhookImage {
	if id == "" || id == "0" {
		return nil
	}
	return &WebhookImage{Kind: WebhookImageScene, ID: id}
}

// auditResourceImage is the image of an audited resource (scene, actor, studio), nil for the
// others and for bulk entries.
func auditResourceImage(resourceType, resourceID string) *WebhookImage {
	if resourceID == "" || strings.Contains(resourceID, ",") {
		return nil
	}
	switch resourceType {
	case "scene":
		return sceneImage(resourceID)
	case "actor":
		return &WebhookImage{Kind: WebhookImageActor, ID: resourceID}
	case "studio":
		return &WebhookImage{Kind: WebhookImageStudio, ID: resourceID}
	}
	return nil
}

// WebhookImageFile is a loaded image: its bytes to attach, or the https URL of an external
// image (an actor picture from a metadata site) that Discord fetches itself.
type WebhookImageFile struct {
	Data        []byte
	ContentType string
	Ext         string
	URL         string
}

// WebhookImageSource loads the image of a reference (large: the biggest size there is).
type WebhookImageSource interface {
	Load(ctx context.Context, img WebhookImage, large bool) (*WebhookImageFile, error)
	// SampleScene returns a scene that has a thumbnail (the test message), 0 if none
	SampleScene(ctx context.Context) (uint, error)
}

// errWebhookImageMissing: the resource has no image (or its file is gone).
var errWebhookImageMissing = errors.New("no image")

// FileWebhookImageSource reads the images from GoonHub's own directories (thumbnails, actor
// pictures, studio logos): read only, never a media file.
type FileWebhookImageSource struct {
	ThumbnailDir  string
	ActorImageDir string
	StudioLogoDir string
	// MaxBytes skips bigger files (0 = no limit)
	MaxBytes int64
	// ActorImage and StudioLogo return the stored image URL of an actor or studio by ID or UUID
	ActorImage  func(id string) (string, error)
	StudioLogo  func(id string) (string, error)
	LatestScene func(ctx context.Context) (uint, error)
}

func (s *FileWebhookImageSource) SampleScene(ctx context.Context) (uint, error) {
	if s.LatestScene == nil {
		return 0, nil
	}
	return s.LatestScene(ctx)
}

func (s *FileWebhookImageSource) Load(ctx context.Context, img WebhookImage, large bool) (*WebhookImageFile, error) {
	switch img.Kind {
	case WebhookImageScene:
		if _, err := strconv.ParseUint(img.ID, 10, 64); err != nil || s.ThumbnailDir == "" {
			return nil, errWebhookImageMissing
		}
		sizes := []string{"sm", "lg"}
		if large {
			sizes = []string{"lg", "sm"}
		}
		for _, size := range sizes {
			path := scenethumb.Path(s.ThumbnailDir, img.ID, size)
			f, err := s.readFile(path)
			if size == scenethumb.Small && errors.Is(err, errWebhookImageMissing) {
				if ok, _ := scenethumb.AdoptLegacy(s.ThumbnailDir, img.ID); ok {
					f, err = s.readFile(path)
				}
			}
			if err == nil {
				return f, nil
			}
			if !errors.Is(err, errWebhookImageMissing) {
				return nil, err
			}
		}
		return nil, errWebhookImageMissing
	case WebhookImageActor:
		if s.ActorImage == nil {
			return nil, errWebhookImageMissing
		}
		u, err := s.ActorImage(img.ID)
		if err != nil {
			return nil, errWebhookImageMissing
		}
		return s.storedImage(u, "/actor-images/", s.ActorImageDir)
	case WebhookImageStudio:
		if s.StudioLogo == nil {
			return nil, errWebhookImageMissing
		}
		u, err := s.StudioLogo(img.ID)
		if err != nil {
			return nil, errWebhookImageMissing
		}
		return s.storedImage(u, "/studio-logos/", s.StudioLogoDir)
	}
	return nil, errWebhookImageMissing
}

// storedImage resolves an image URL as stored on an actor or studio: an app path under
// prefix (a file of dir) or an external https URL.
func (s *FileWebhookImageSource) storedImage(u, prefix, dir string) (*WebhookImageFile, error) {
	u = strings.TrimSpace(u)
	switch {
	case strings.HasPrefix(u, "https://") && len(u) <= 2000:
		return &WebhookImageFile{URL: u}, nil
	case strings.HasPrefix(u, prefix) && dir != "":
		name, _, _ := strings.Cut(strings.TrimPrefix(u, prefix), "?")
		if name == "" || name != filepath.Base(name) || strings.HasPrefix(name, ".") {
			return nil, errWebhookImageMissing
		}
		return s.readFile(filepath.Join(dir, name))
	}
	return nil, errWebhookImageMissing
}

// webhookImageTypes are the image formats Discord shows in an embed.
var webhookImageTypes = map[string]string{
	".webp": "image/webp",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".png":  "image/png",
	".gif":  "image/gif",
}

func (s *FileWebhookImageSource) readFile(path string) (*WebhookImageFile, error) {
	ext := strings.ToLower(filepath.Ext(path))
	ct, ok := webhookImageTypes[ext]
	if !ok {
		return nil, errWebhookImageMissing
	}
	fi, err := os.Stat(path)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() == 0 {
		return nil, errWebhookImageMissing
	}
	if s.MaxBytes > 0 && fi.Size() > s.MaxBytes {
		return nil, errWebhookImageMissing
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read a webhook image: %w", err)
	}
	if ext == ".jpeg" {
		ext = ".jpg"
	}
	return &WebhookImageFile{Data: b, ContentType: ct, Ext: ext}, nil
}

// webhookImageSlot is an image of a message: the event's own (item -1) or a digest item's.
type webhookImageSlot struct {
	Item  int
	Image WebhookImage
}

// webhookImageSlots picks the images of an event for a mode: the event image or the first
// item with one for a thumbnail; for a large image, that one and the next items' images.
func webhookImageSlots(ev WebhookEvent, mode string) []webhookImageSlot {
	if mode != WebhookImagesThumbnail && mode != WebhookImagesLarge {
		return nil
	}
	limit := 1
	if mode == WebhookImagesLarge {
		limit = webhookLargeImages
	}
	var out []webhookImageSlot
	if ev.Image != nil {
		out = append(out, webhookImageSlot{Item: -1, Image: *ev.Image})
	}
	for i, it := range ev.Items {
		if len(out) >= limit {
			break
		}
		if it.Image != nil {
			out = append(out, webhookImageSlot{Item: i, Image: *it.Image})
		}
	}
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

// webhookEmbedImage is an image placed in a message: "attachment://<name>" or an https URL.
type webhookEmbedImage struct {
	Item int
	URL  string
}

// webhookAttachment is a file sent with a message.
type webhookAttachment struct {
	Name        string
	ContentType string
	Data        []byte
}

// loadWebhookImages resolves the image slots of a message (missing images are skipped, the
// attached files stay under maxTotal bytes).
func loadWebhookImages(ctx context.Context, src WebhookImageSource, slots []webhookImageSlot, large bool, maxTotal int64) ([]webhookEmbedImage, []webhookAttachment) {
	if src == nil || len(slots) == 0 {
		return nil, nil
	}
	var images []webhookEmbedImage
	var files []webhookAttachment
	var total int64
	for _, slot := range slots {
		f, err := src.Load(ctx, slot.Image, large)
		if err != nil || f == nil {
			continue
		}
		if f.URL != "" {
			images = append(images, webhookEmbedImage{Item: slot.Item, URL: f.URL})
			continue
		}
		if maxTotal > 0 && total+int64(len(f.Data)) > maxTotal {
			continue
		}
		total += int64(len(f.Data))
		name := fmt.Sprintf("%s-%d%s", slot.Image.Kind, len(files)+1, f.Ext)
		files = append(files, webhookAttachment{Name: name, ContentType: f.ContentType, Data: f.Data})
		images = append(images, webhookEmbedImage{Item: slot.Item, URL: "attachment://" + name})
	}
	return images, files
}

// DiscordAttachment declares a file of a multipart message.
type DiscordAttachment struct {
	ID       int    `json:"id"`
	Filename string `json:"filename"`
}

// encodeDiscordMessage returns the request body of a message: JSON, or multipart/form-data
// (payload_json and files[n]) when files are attached.
func encodeDiscordMessage(payload DiscordPayload, files []webhookAttachment) ([]byte, string, error) {
	if len(files) == 0 {
		payload.Attachments = nil
		body, err := json.Marshal(payload)
		return body, "application/json", err
	}
	payload.Attachments = make([]DiscordAttachment, len(files))
	for i, f := range files {
		payload.Attachments[i] = DiscordAttachment{ID: i, Filename: f.Name}
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, "", err
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", `form-data; name="payload_json"`)
	h.Set("Content-Type", "application/json")
	part, err := mw.CreatePart(h)
	if err != nil {
		return nil, "", err
	}
	if _, err := part.Write(raw); err != nil {
		return nil, "", err
	}
	for i, f := range files {
		h := textproto.MIMEHeader{}
		h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="files[%d]"; filename="%s"`, i, f.Name))
		h.Set("Content-Type", f.ContentType)
		part, err := mw.CreatePart(h)
		if err != nil {
			return nil, "", err
		}
		if _, err := io.Copy(part, bytes.NewReader(f.Data)); err != nil {
			return nil, "", err
		}
	}
	if err := mw.Close(); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), mw.FormDataContentType(), nil
}
