package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
)

// Discord limits of a message (https://discord.com/developers/docs/resources/message#embed-object-embed-limits).
const (
	discordTitleMax       = 256
	discordDescriptionMax = 4096
	discordFieldsMax      = 25
	discordFieldNameMax   = 256
	discordFieldValueMax  = 1024
	discordFooterMax      = 2048
	discordEmbedTotalMax  = 6000
	discordUsernameMax    = 80
	// digest lines listed before "and N more"
	discordDigestLines = 5
)

// Embed colors per severity (Deep Space palette).
var discordColors = map[string]int{
	WebhookSeverityInfo:     0x6B7280,
	WebhookSeveritySuccess:  0x10B981,
	WebhookSeverityNotice:   0x38BDF8,
	WebhookSeverityWarning:  0xF59E0B,
	WebhookSeverityCritical: 0xFF4D4D,
}

// DiscordPayload is the JSON body of a Discord webhook call.
type DiscordPayload struct {
	Content         string                 `json:"content,omitempty"`
	Username        string                 `json:"username,omitempty"`
	AvatarURL       string                 `json:"avatar_url,omitempty"`
	AllowedMentions DiscordAllowedMentions `json:"allowed_mentions"`
	Embeds          []DiscordEmbed         `json:"embeds"`
	// Attachments declares the files of a multipart message (images attached to the embeds)
	Attachments []DiscordAttachment `json:"attachments,omitempty"`
}

// DiscordAllowedMentions limits the pings to the configured mention.
type DiscordAllowedMentions struct {
	Parse []string `json:"parse"`
	Roles []string `json:"roles,omitempty"`
	Users []string `json:"users,omitempty"`
}

// DiscordEmbed is a rich embed.
type DiscordEmbed struct {
	Title       string              `json:"title,omitempty"`
	Description string              `json:"description,omitempty"`
	URL         string              `json:"url,omitempty"`
	Color       int                 `json:"color"`
	Fields      []DiscordEmbedField `json:"fields,omitempty"`
	Timestamp   string              `json:"timestamp,omitempty"`
	Footer      *DiscordEmbedFooter `json:"footer,omitempty"`
	Thumbnail   *DiscordEmbedImage  `json:"thumbnail,omitempty"`
	Image       *DiscordEmbedImage  `json:"image,omitempty"`
}

// DiscordEmbedField is a field of an embed.
type DiscordEmbedField struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Inline bool   `json:"inline"`
}

// DiscordEmbedFooter is the footer of an embed.
type DiscordEmbedFooter struct {
	Text string `json:"text"`
}

// DiscordEmbedImage is an image of an embed.
type DiscordEmbedImage struct {
	URL string `json:"url"`
}

// cutText shortens s to max runes with an ellipsis.
func cutText(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	return string(r[:max-1]) + "…"
}

// escapeDiscordMarkdown keeps names from being read as markdown or links.
func escapeDiscordMarkdown(s string) string {
	return strings.NewReplacer(`\`, `\\`, `*`, `\*`, `_`, `\_`, "`", "\\`", `~`, `\~`, `|`, `\|`, `>`, `\>`, `[`, `\[`, `]`, `\]`, `@`, "@\u200b").Replace(s)
}

// webhookLink joins the public base URL and an app path ("" when either is missing).
func webhookLink(baseURL, path string) string {
	if baseURL == "" || path == "" || !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") {
		return ""
	}
	return strings.TrimRight(baseURL, "/") + path
}

// webhookDiscordFormat holds what formatting needs besides the event.
type webhookDiscordFormat struct {
	BaseURL string
	// ImageMode is the webhook's image mode (thumbnail or large) and Images the images
	// placed in the message (attachments or external URLs, from webhookImageSlots)
	ImageMode string
	Images    []webhookEmbedImage
}

// FormatDiscord builds the message of an event for a webhook (its username, avatar and
// mention): one embed with the severity color, fields, timestamp, footer, the images and,
// with a public base URL, the link to the GoonHub page. In large mode the images of the
// other digest items follow in their own small embeds (titled with the item).
func formatDiscord(ev WebhookEvent, w *data.Webhook, opts webhookDiscordFormat) DiscordPayload {
	typ, known := LookupWebhookEvent(ev.Type)
	severity := ev.Severity
	if severity == "" && known {
		severity = typ.Severity
	}
	color, ok := discordColors[severity]
	if !ok {
		color = discordColors[WebhookSeverityInfo]
	}
	title := ev.Title
	if title == "" && known && typ.digestTitle != nil {
		title = typ.digestTitle(max(ev.Count, 1))
	}
	if title == "" && known {
		title = typ.Label
	}

	description := ev.Description
	if len(ev.Items) > 0 {
		var lines []string
		shown := 0
		for _, it := range ev.Items {
			if shown == discordDigestLines {
				break
			}
			name := escapeDiscordMarkdown(cutText(it.Title, 120))
			if link := webhookLink(opts.BaseURL, it.Path); link != "" {
				lines = append(lines, fmt.Sprintf("• [%s](%s)", name, link))
			} else {
				lines = append(lines, "• "+name)
			}
			shown++
		}
		if rest := max(ev.Count, len(ev.Items)) - shown; rest > 0 && len(ev.Items) > 0 {
			lines = append(lines, fmt.Sprintf("…and %d more", rest))
		}
		if description != "" {
			description += "\n\n"
		}
		description += strings.Join(lines, "\n")
	}

	embed := DiscordEmbed{
		Title:       cutText(title, discordTitleMax),
		Description: cutText(description, discordDescriptionMax),
		URL:         webhookLink(opts.BaseURL, ev.Path),
		Color:       color,
	}
	for i, f := range ev.Fields {
		if i == discordFieldsMax {
			break
		}
		if f.Name == "" || f.Value == "" {
			continue
		}
		embed.Fields = append(embed.Fields, DiscordEmbedField{
			Name: cutText(f.Name, discordFieldNameMax), Value: cutText(f.Value, discordFieldValueMax), Inline: f.Inline,
		})
	}
	at := ev.At
	if at.IsZero() {
		at = time.Now()
	}
	embed.Timestamp = at.UTC().Format(time.RFC3339)
	footer := "GoonHub"
	if known {
		footer += " · " + typ.Label
	}
	embed.Footer = &DiscordEmbedFooter{Text: cutText(footer, discordFooterMax)}
	var extra []DiscordEmbed
	for i, img := range opts.Images {
		if i == 0 {
			if opts.ImageMode == WebhookImagesLarge {
				embed.Image = &DiscordEmbedImage{URL: img.URL}
			} else {
				embed.Thumbnail = &DiscordEmbedImage{URL: img.URL}
			}
			continue
		}
		if opts.ImageMode != WebhookImagesLarge {
			break
		}
		e := DiscordEmbed{Color: color, Image: &DiscordEmbedImage{URL: img.URL}}
		if img.Item >= 0 && img.Item < len(ev.Items) {
			e.Title = cutText(ev.Items[img.Item].Title, 120)
			e.URL = webhookLink(opts.BaseURL, ev.Items[img.Item].Path)
		}
		extra = append(extra, e)
	}
	budget := discordEmbedTotalMax
	for _, e := range extra {
		budget -= utf8.RuneCountInString(e.Title)
	}
	fitDiscordEmbed(&embed, budget)

	payload := DiscordPayload{
		AllowedMentions: DiscordAllowedMentions{Parse: []string{}},
		Embeds:          append([]DiscordEmbed{embed}, extra...),
	}
	if w != nil {
		payload.Username = cutText(w.Username, discordUsernameMax)
		payload.AvatarURL = w.AvatarURL
		if w.Mention != "" {
			payload.Content = w.Mention
			payload.AllowedMentions = discordAllowedMentions(w.Mention)
		}
	}
	return payload
}

// fitDiscordEmbed keeps the embed under limit characters (Discord's total size less what the
// other embeds of the message use): fields dropped from the end, then the description
// shortened.
func fitDiscordEmbed(e *DiscordEmbed, limit int) {
	size := func() int {
		n := utf8.RuneCountInString(e.Title) + utf8.RuneCountInString(e.Description)
		if e.Footer != nil {
			n += utf8.RuneCountInString(e.Footer.Text)
		}
		for _, f := range e.Fields {
			n += utf8.RuneCountInString(f.Name) + utf8.RuneCountInString(f.Value)
		}
		return n
	}
	for size() > limit && len(e.Fields) > 0 {
		e.Fields = e.Fields[:len(e.Fields)-1]
	}
	if over := size() - limit; over > 0 {
		keep := utf8.RuneCountInString(e.Description) - over - 1
		if keep < 0 {
			keep = 0
		}
		e.Description = cutText(e.Description, keep+1)
	}
}

var (
	discordRoleMention = regexp.MustCompile(`^<@&(\d{5,25})>$`)
	discordUserMention = regexp.MustCompile(`^<@!?(\d{5,25})>$`)
	discordSnowflake   = regexp.MustCompile(`^\d{5,25}$`)
)

// NormalizeDiscordMention checks a mention and returns it in Discord syntax: "<@&id>" (role),
// "<@id>" (user), "@here" or "@everyone". "role:<id>" and "user:<id>" are accepted too.
func NormalizeDiscordMention(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	switch {
	case s == "", s == "@here", s == "@everyone":
		return s, nil
	case discordRoleMention.MatchString(s):
		return s, nil
	case discordUserMention.MatchString(s):
		return "<@" + discordUserMention.FindStringSubmatch(s)[1] + ">", nil
	}
	if id, ok := strings.CutPrefix(s, "role:"); ok && discordSnowflake.MatchString(id) {
		return "<@&" + id + ">", nil
	}
	if id, ok := strings.CutPrefix(s, "user:"); ok && discordSnowflake.MatchString(id) {
		return "<@" + id + ">", nil
	}
	return "", apperrors.NewValidationError(`mention must be "<@&role id>", "<@user id>", "role:<id>", "user:<id>", "@here" or "@everyone"`)
}

// discordAllowedMentions allows exactly the configured mention to ping.
func discordAllowedMentions(mention string) DiscordAllowedMentions {
	am := DiscordAllowedMentions{Parse: []string{}}
	switch {
	case mention == "@here", mention == "@everyone":
		am.Parse = []string{"everyone"}
	case discordRoleMention.MatchString(mention):
		am.Roles = []string{discordRoleMention.FindStringSubmatch(mention)[1]}
	case discordUserMention.MatchString(mention):
		am.Users = []string{discordUserMention.FindStringSubmatch(mention)[1]}
	}
	return am
}

var discordWebhookPath = regexp.MustCompile(`^/api(?:/v\d+)?/webhooks/(\d{5,25})/([A-Za-z0-9_\-]{20,200})$`)

// ValidateDiscordWebhookURL checks a webhook URL: https, a Discord host of allowedHosts and
// the /api/webhooks/<id>/<token> path. Returns the URL without query nor fragment.
func ValidateDiscordWebhookURL(raw string, allowedHosts []string) (string, error) {
	invalid := apperrors.NewValidationError("url must be a Discord webhook URL (https://discord.com/api/webhooks/<id>/<token>)")
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return "", invalid
	}
	host := strings.ToLower(u.Hostname())
	allowed := false
	for _, h := range allowedHosts {
		if strings.EqualFold(h, host) {
			allowed = true
			break
		}
	}
	if !allowed || !discordWebhookPath.MatchString(u.Path) {
		return "", invalid
	}
	return "https://" + host + u.Path, nil
}

// MaskWebhookURL shows a webhook URL without its secret token (the API never returns it).
func MaskWebhookURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "••••"
	}
	m := discordWebhookPath.FindStringSubmatch(u.Path)
	if m == nil {
		return u.Scheme + "://" + u.Host + "/••••"
	}
	return fmt.Sprintf("%s://%s/api/webhooks/%s/••••%s", u.Scheme, u.Host, m[1], m[2][len(m[2])-4:])
}

// webhookRateState is the rate limit state of one webhook (its bucket): no call before
// notBefore.
type webhookRateState struct {
	notBefore time.Time
}

// webhookDeliveryResult is the outcome of sending one message.
type webhookDeliveryResult struct {
	OK         bool
	HTTPStatus int
	Attempts   int
	Error      string
	// Gone: Discord answered 404 or 401 (the webhook was deleted or its token changed)
	Gone     bool
	Duration time.Duration
}

// discordSender posts messages to Discord: rate limits (429 retry_after and the bucket
// headers), retries with exponential backoff on server and network errors, no retry on
// other client errors. Errors never carry the URL.
type discordSender struct {
	client         *http.Client
	maxAttempts    int
	maxRateWaits   int
	initialBackoff time.Duration
	maxBackoff     time.Duration
	now            func() time.Time
	sleep          func(ctx context.Context, d time.Duration) bool
}

func newDiscordSender(timeout time.Duration, maxAttempts int, initialBackoff, maxBackoff time.Duration) *discordSender {
	if maxAttempts < 1 {
		maxAttempts = 1
	}
	if initialBackoff <= 0 {
		initialBackoff = 2 * time.Second
	}
	if maxBackoff < initialBackoff {
		maxBackoff = initialBackoff
	}
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	return &discordSender{
		client: &http.Client{
			Timeout: timeout,
			// A webhook URL never redirects; following one could leave Discord
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		maxAttempts:    maxAttempts,
		maxRateWaits:   5,
		initialBackoff: initialBackoff,
		maxBackoff:     maxBackoff,
		now:            time.Now,
		sleep:          sleepContext,
	}
}

// sleepContext waits d or until ctx is done (false).
func sleepContext(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

// sanitizeSendError describes a transport error without the request URL (it holds the
// webhook token).
func sanitizeSendError(err error, rawURL string) string {
	var ue *url.Error
	if errors.As(err, &ue) {
		err = ue.Err
	}
	msg := err.Error()
	if rawURL != "" {
		msg = strings.ReplaceAll(msg, rawURL, "[webhook]")
	}
	return truncateAuditString(msg, 300)
}

// parseRetryAfter reads how long Discord asks to wait: retry_after of the JSON body
// (seconds, float), else the Retry-After or X-RateLimit-Reset-After header.
func parseRetryAfter(body []byte, h http.Header) time.Duration {
	var rl struct {
		RetryAfter float64 `json:"retry_after"`
	}
	if json.Unmarshal(body, &rl) == nil && rl.RetryAfter > 0 {
		return time.Duration(rl.RetryAfter * float64(time.Second))
	}
	for _, name := range []string{"Retry-After", "X-RateLimit-Reset-After"} {
		if v, err := strconv.ParseFloat(h.Get(name), 64); err == nil && v > 0 {
			return time.Duration(v * float64(time.Second))
		}
	}
	return time.Second
}

// discordErrorMessage returns the "message" of a Discord error body.
func discordErrorMessage(body []byte) string {
	var e struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(body, &e) == nil {
		return truncateAuditString(e.Message, 200)
	}
	return ""
}

func (s *discordSender) backoff(attempt int) time.Duration {
	d := s.initialBackoff
	for i := 1; i < attempt && d < s.maxBackoff; i++ {
		d *= 2
	}
	return min(d, s.maxBackoff)
}

// send posts the body (of the content type: JSON or multipart) to the webhook URL.
func (s *discordSender) send(ctx context.Context, rawURL string, body []byte, contentType string, rs *webhookRateState) webhookDeliveryResult {
	start := s.now()
	res := webhookDeliveryResult{}
	defer func() { res.Duration = s.now().Sub(start) }()
	rateWaits := 0
	for {
		if wait := rs.notBefore.Sub(s.now()); wait > 0 {
			if !s.sleep(ctx, min(wait, s.maxBackoff)) {
				res.Error = "cancelled"
				return res
			}
		}
		res.Attempts++
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, rawURL, bytes.NewReader(body))
		if err != nil {
			res.Error = "invalid webhook URL"
			return res
		}
		req.Header.Set("Content-Type", contentType)
		req.Header.Set("User-Agent", "GoonHub-Webhooks/1.0")
		resp, err := s.client.Do(req)
		if err != nil {
			res.HTTPStatus = 0
			res.Error = sanitizeSendError(err, rawURL)
			if ctx.Err() != nil || res.Attempts >= s.maxAttempts || !s.sleep(ctx, s.backoff(res.Attempts)) {
				return res
			}
			continue
		}
		respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
		res.HTTPStatus = resp.StatusCode

		// The bucket is empty: wait for its reset before the next call
		if resp.Header.Get("X-RateLimit-Remaining") == "0" {
			if after, err := strconv.ParseFloat(resp.Header.Get("X-RateLimit-Reset-After"), 64); err == nil && after > 0 {
				rs.notBefore = s.now().Add(time.Duration(after * float64(time.Second)))
			}
		}

		switch {
		case resp.StatusCode >= 200 && resp.StatusCode < 300:
			res.OK, res.Error = true, ""
			return res
		case resp.StatusCode == http.StatusTooManyRequests:
			rateWaits++
			wait := min(parseRetryAfter(respBody, resp.Header), s.maxBackoff)
			rs.notBefore = s.now().Add(wait)
			res.Error = "rate limited by Discord"
			res.Attempts-- // a rate limit wait is not a failed try
			if rateWaits > s.maxRateWaits {
				res.Attempts++
				return res
			}
		case resp.StatusCode == http.StatusNotFound, resp.StatusCode == http.StatusUnauthorized:
			res.Gone = true
			res.Error = fmt.Sprintf("Discord answered %d: the webhook was deleted or its token changed", resp.StatusCode)
			return res
		case resp.StatusCode >= 500:
			res.Error = fmt.Sprintf("Discord answered %d", resp.StatusCode)
			if res.Attempts >= s.maxAttempts || !s.sleep(ctx, s.backoff(res.Attempts)) {
				return res
			}
		default:
			res.Error = fmt.Sprintf("Discord answered %d", resp.StatusCode)
			if msg := discordErrorMessage(respBody); msg != "" {
				res.Error += ": " + msg
			}
			return res
		}
	}
}
