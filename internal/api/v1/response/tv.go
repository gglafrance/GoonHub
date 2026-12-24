package response

import (
	"time"

	"goonhub/internal/core"
	"goonhub/internal/data"
)

// TVStatusResponse is GET /tv/status: whether there is a TV, and how the instance shows it. Only
// Enabled is meaningful while it is off.
type TVStatusResponse struct {
	Enabled         bool      `json:"enabled"`
	ServerTime      time.Time `json:"server_time"`
	Bumper          bool      `json:"bumper"`
	CountViews      bool      `json:"count_views"`
	CountAfter      int       `json:"count_after_seconds"`
	ShareActivity   bool      `json:"share_activity"`
	ShowViewers     bool      `json:"show_viewers"`
	GuideEnabled    bool      `json:"guide_enabled"`
	GuideHours      int       `json:"guide_hours"`
	HorizonHours    int       `json:"horizon_hours"`
	AllowRestart    bool      `json:"allow_restart"`
	PersonalEnabled bool      `json:"personal_enabled"`
	// Live side, for the channels that have it (TVChannelResponse.Chat and Reactions)
	ChatEnabled      bool              `json:"chat_enabled"`
	ReactionsEnabled bool              `json:"reactions_enabled"`
	ChatMaxLength    int               `json:"chat_max_length"`
	Reactions        []string          `json:"reaction_emojis"`
	Limits           core.TVChatLimits `json:"chat_reaction_limits"`
}

// NewTVStatus maps the settings a viewer needs.
func NewTVStatus(cfg core.TVSettings, now time.Time) TVStatusResponse {
	if !cfg.Enabled {
		return TVStatusResponse{ServerTime: now, Reactions: []string{}}
	}
	return TVStatusResponse{
		Enabled: true, ServerTime: now, Bumper: cfg.Bumper, CountViews: cfg.CountViews, CountAfter: cfg.CountAfterSeconds,
		ShareActivity: cfg.ShareActivity, ShowViewers: cfg.ShowViewers, GuideEnabled: cfg.GuideEnabled, GuideHours: cfg.GuideHours,
		HorizonHours: cfg.HorizonHours, AllowRestart: cfg.AllowRestart, PersonalEnabled: cfg.PersonalEnabled,
		ChatEnabled: cfg.ChatEnabled, ReactionsEnabled: cfg.ReactionsEnabled, ChatMaxLength: cfg.ChatMaxLength, Reactions: cfg.ReactionEmojis, Limits: core.TVChatReactionLimits(),
	}
}

// TVChannelResponse is a channel as its viewers see it: not what it is made of.
type TVChannelResponse struct {
	ID          uint   `json:"id"`
	Number      int    `json:"number"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Icon        string `json:"icon"`
	Color       string `json:"color"`
	Personal    bool   `json:"personal"`
	// LogoVersion changes with the logo (0: none), for the cache of GET /tv/channels/:id/logo
	LogoVersion int64 `json:"logo_version"`
	// Chat and Reactions: the channel has them on (they also need the switch of the instance)
	Chat      bool `json:"chat_enabled"`
	Reactions bool `json:"reactions_enabled"`
}

func newTVChannel(ch *data.TVChannel) TVChannelResponse {
	out := TVChannelResponse{ID: ch.ID, Number: ch.Number, Name: ch.Name, Description: ch.Description, Icon: ch.Icon, Color: ch.Color, Personal: ch.OwnerUserID != nil,
		Chat: ch.ChatEnabled, Reactions: ch.ReactionsEnabled}
	if ch.LogoUpdatedAt != nil {
		out.LogoVersion = ch.LogoUpdatedAt.UnixMilli()
	}
	return out
}

// TVEntryResponse is a programme: a scene, a block of short videos, or "unavailable" (gone,
// about to be replaced: only its times are sent). No file information.
type TVEntryResponse struct {
	Kind             string    `json:"kind"`
	StartsAt         time.Time `json:"starts_at"`
	EndsAt           time.Time `json:"ends_at"`
	Count            int       `json:"count"`
	SceneID          uint      `json:"scene_id,omitempty"`
	Title            string    `json:"title,omitempty"`
	Duration         int       `json:"duration,omitempty"`
	Width            int       `json:"width,omitempty"`
	Height           int       `json:"height,omitempty"`
	HasThumbnail     bool      `json:"has_thumbnail,omitempty"`
	ThumbnailVersion int64     `json:"thumbnail_version,omitempty"`
}

func newTVEntry(e *core.TVEntry) *TVEntryResponse {
	if e == nil {
		return nil
	}
	out := &TVEntryResponse{Kind: e.Kind, StartsAt: e.StartsAt, EndsAt: e.EndsAt, Count: e.Count, SceneID: e.SceneID,
		Title: e.Scene.Title, Duration: e.Scene.Duration, Width: e.Scene.Width, Height: e.Scene.Height, HasThumbnail: e.Scene.HasThumbnail}
	if e.Scene.SceneUpdatedAt != nil {
		out.ThumbnailVersion = e.Scene.SceneUpdatedAt.UnixMilli()
	}
	return out
}

func newTVEntries(entries []core.TVEntry) []*TVEntryResponse {
	out := make([]*TVEntryResponse, len(entries))
	for i := range entries {
		out[i] = newTVEntry(&entries[i])
	}
	return out
}

// TVChannelNowResponse is a channel with what is on (null: off air) and next.
type TVChannelNowResponse struct {
	TVChannelResponse
	Now  *TVEntryResponse `json:"now"`
	Next *TVEntryResponse `json:"next"`
	// Viewers is absent when the instance does not show them
	Viewers *int `json:"viewers,omitempty"`
}

// TVChannelsResponse is GET /tv/channels. ServerTime is the clock the times are read with.
type TVChannelsResponse struct {
	ServerTime time.Time              `json:"server_time"`
	Channels   []TVChannelNowResponse `json:"channels"`
}

// NewTVChannels maps what is on.
func NewTVChannels(items []core.TVChannelNow, now time.Time) TVChannelsResponse {
	out := TVChannelsResponse{ServerTime: now, Channels: make([]TVChannelNowResponse, len(items))}
	for i := range items {
		out.Channels[i] = TVChannelNowResponse{TVChannelResponse: newTVChannel(&items[i].Channel), Now: newTVEntry(items[i].Now), Next: newTVEntry(items[i].Next), Viewers: items[i].Viewers}
	}
	return out
}

// TVTuneResponse is GET /tv/channels/:id: the programme on and the following ones, one by one.
type TVTuneResponse struct {
	ServerTime time.Time          `json:"server_time"`
	Channel    TVChannelResponse  `json:"channel"`
	Programmes []*TVEntryResponse `json:"programmes"`
}

// NewTVTune maps what a player follows.
func NewTVTune(ch *data.TVChannel, entries []core.TVEntry, now time.Time) TVTuneResponse {
	return TVTuneResponse{ServerTime: now, Channel: newTVChannel(ch), Programmes: newTVEntries(entries)}
}

// TVGuideResponse is GET /tv/guide.
type TVGuideResponse struct {
	ServerTime time.Time                `json:"server_time"`
	From       time.Time                `json:"from"`
	To         time.Time                `json:"to"`
	Channels   []TVGuideChannelResponse `json:"channels"`
}

// TVGuideChannelResponse is a row of the guide.
type TVGuideChannelResponse struct {
	TVChannelResponse
	Entries []*TVEntryResponse `json:"entries"`
}

// NewTVGuide maps the guide.
func NewTVGuide(from, to time.Time, guide []core.TVChannelGuide, now time.Time) TVGuideResponse {
	out := TVGuideResponse{ServerTime: now, From: from, To: to, Channels: make([]TVGuideChannelResponse, len(guide))}
	for i := range guide {
		out.Channels[i] = TVGuideChannelResponse{TVChannelResponse: newTVChannel(&guide[i].Channel), Entries: newTVEntries(guide[i].Entries)}
	}
	return out
}

// TVEditorChannelResponse is a channel as its editors see it.
type TVEditorChannelResponse struct {
	TVChannelResponse
	Enabled  bool                  `json:"enabled"`
	Audience string                `json:"audience"`
	Roles    []string              `json:"roles"`
	Rules    data.TVRules          `json:"rules"`
	Slots    data.TVSlots          `json:"slots"`
	Options  data.TVChannelOptions `json:"options"`
	// Outdated: its schedule is about to be made again. ScheduleError: why there is none
	Outdated      bool       `json:"outdated"`
	ScheduleError string     `json:"schedule_error"`
	GeneratedAt   *time.Time `json:"generated_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

// NewTVEditorChannel maps a channel for its editor.
func NewTVEditorChannel(ch *data.TVChannel) TVEditorChannelResponse {
	slots := ch.Slots
	if slots == nil {
		slots = data.TVSlots{}
	}
	return TVEditorChannelResponse{
		TVChannelResponse: newTVChannel(ch), Enabled: ch.Enabled, Audience: ch.Audience, Roles: ch.Roles, Rules: ch.Rules, Slots: slots,
		Options: ch.Options, Outdated: ch.Outdated, ScheduleError: ch.ScheduleError, GeneratedAt: ch.GeneratedAt, UpdatedAt: ch.UpdatedAt,
	}
}

// TVEditorResponse is GET .../channels for an editor: the channels and what the form needs.
type TVEditorResponse struct {
	Channels    []TVEditorChannelResponse `json:"channels"`
	MaxChannels int                       `json:"max_channels"`
	Roles       []string                  `json:"roles"`
	Templates   []core.TVTemplate         `json:"templates"`
	// Defaults are the instance settings a channel may replace
	Defaults TVEditorDefaults `json:"defaults"`
}

// TVEditorDefaults are the settings shown as the default of the options of a channel.
type TVEditorDefaults struct {
	TimeZone        string `json:"time_zone"`
	MinDuration     int    `json:"min_duration"`
	MaxDuration     int    `json:"max_duration"`
	ShortMode       string `json:"short_mode"`
	ShortMaxSeconds int    `json:"short_max_seconds"`
	RepeatHours     int    `json:"repeat_hours"`
	GapSeconds      int    `json:"gap_seconds"`
}

// NewTVEditorDefaults maps the settings a channel may replace.
func NewTVEditorDefaults(cfg core.TVSettings) TVEditorDefaults {
	return TVEditorDefaults{TimeZone: cfg.TimeZone, MinDuration: cfg.MinDuration, MaxDuration: cfg.MaxDuration, ShortMode: cfg.ShortMode,
		ShortMaxSeconds: cfg.ShortMaxSeconds, RepeatHours: cfg.RepeatHours, GapSeconds: cfg.GapSeconds}
}

// NewTVEditorChannels maps channels for their editor.
func NewTVEditorChannels(channels []data.TVChannel) []TVEditorChannelResponse {
	out := make([]TVEditorChannelResponse, len(channels))
	for i := range channels {
		out[i] = NewTVEditorChannel(&channels[i])
	}
	return out
}

// TVScheduleResponse is GET .../channels/:id/schedule.
type TVScheduleResponse struct {
	ServerTime time.Time          `json:"server_time"`
	Entries    []*TVEntryResponse `json:"entries"`
}

// NewTVSchedule maps the coming programmes of a channel.
func NewTVSchedule(entries []core.TVEntry, now time.Time) TVScheduleResponse {
	return TVScheduleResponse{ServerTime: now, Entries: newTVEntries(entries)}
}

// TVPreviewResponse is POST .../channels/preview.
type TVPreviewResponse struct {
	Seed          int64              `json:"seed"`
	From          time.Time          `json:"from"`
	Until         time.Time          `json:"until"`
	Rules         []core.TVRuleCount `json:"rules"`
	Entries       []*TVEntryResponse `json:"entries"`
	Programmes    int                `json:"programmes"`
	Scenes        int                `json:"scenes"`
	Repeats       int                `json:"repeats"`
	OffAirSeconds int64              `json:"off_air_seconds"`
}

// NewTVPreview maps a preview.
func NewTVPreview(p *core.TVPreview) TVPreviewResponse {
	return TVPreviewResponse{Seed: p.Seed, From: p.From, Until: p.Until, Rules: p.Rules, Entries: newTVEntries(p.Entries),
		Programmes: p.Programmes, Scenes: p.Scenes, Repeats: p.Repeats, OffAirSeconds: p.OffAirSeconds}
}
