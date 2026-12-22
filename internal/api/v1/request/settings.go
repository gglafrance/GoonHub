package request

type UpdateSortPreferencesRequest struct {
	Actors       string `json:"actors" binding:"required"`
	Studios      string `json:"studios" binding:"required"`
	Markers      string `json:"markers" binding:"required"`
	ActorScenes  string `json:"actor_scenes"`
	StudioScenes string `json:"studio_scenes"`
}

type ChangePasswordRequest struct {
	CurrentPassword string `json:"current_password" binding:"required"`
	NewPassword     string `json:"new_password" binding:"required,min=6"`
}

type ChangeUsernameRequest struct {
	Username string `json:"username" binding:"required,min=3"`
}

type UpdateHomepageConfigRequest struct {
	ShowUpload bool `json:"show_upload"`
	// Sections is the legacy single-page layout (migrated into a tab when Tabs is empty)
	Sections     []HomepageSectionRequest `json:"sections" binding:"dive"`
	Tabs         []HomepageTabRequest     `json:"tabs" binding:"dive"`
	DefaultTabID string                   `json:"default_tab_id"`
	OpenOn       string                   `json:"open_on" binding:"omitempty,oneof=last default"`
}

type HomepageTabRequest struct {
	ID       string                   `json:"id" binding:"required,max=100"`
	Name     string                   `json:"name" binding:"required,max=40"`
	Icon     string                   `json:"icon" binding:"max=100"`
	Sections []HomepageSectionRequest `json:"sections" binding:"dive"`
}

type HomepageSectionRequest struct {
	ID string `json:"id" binding:"required"`
	// Type is validated by the settings service (built-in sections and registered widgets)
	Type    string                 `json:"type" binding:"required,max=50"`
	Title   string                 `json:"title" binding:"required,max=100"`
	Enabled bool                   `json:"enabled"`
	Limit   int                    `json:"limit" binding:"required,min=1,max=50"`
	Order   int                    `json:"order" binding:"min=0"`
	Sort    string                 `json:"sort"`
	Config  map[string]interface{} `json:"config"`
}

type UpdateParsingRulesRequest struct {
	Presets        []ParsingPresetRequest `json:"presets" binding:"dive"`
	ActivePresetID *string                `json:"activePresetId"`
}

type ParsingPresetRequest struct {
	ID        string               `json:"id" binding:"required"`
	Name      string               `json:"name" binding:"required,max=100"`
	IsBuiltIn bool                 `json:"isBuiltIn"`
	Rules     []ParsingRuleRequest `json:"rules" binding:"dive"`
}

type ParsingRuleRequest struct {
	ID      string                   `json:"id" binding:"required"`
	Type    string                   `json:"type" binding:"required"`
	Enabled bool                     `json:"enabled"`
	Order   int                      `json:"order" binding:"min=0"`
	Config  ParsingRuleConfigRequest `json:"config"`
}

type ParsingRuleConfigRequest struct {
	KeepContent   bool   `json:"keepContent,omitempty"`
	Pattern       string `json:"pattern,omitempty"`
	Find          string `json:"find,omitempty"`
	Replace       string `json:"replace,omitempty"`
	CaseSensitive bool   `json:"caseSensitive,omitempty"`
	MinLength     int    `json:"minLength,omitempty"`
	CaseType      string `json:"caseType,omitempty"`
}

type UpdateSceneCardConfigRequest struct {
	Badges      UpdateBadgeZonesRequest `json:"badges"`
	ContentRows []ContentRowRequest     `json:"content_rows"`
}

type UpdateBadgeZonesRequest struct {
	TopLeft     BadgeZoneRequest `json:"top_left"`
	TopRight    BadgeZoneRequest `json:"top_right"`
	BottomLeft  BadgeZoneRequest `json:"bottom_left"`
	BottomRight BadgeZoneRequest `json:"bottom_right"`
}

type BadgeZoneRequest struct {
	Items     []string `json:"items"`
	Direction string   `json:"direction"`
	// Columns is optional: absent or 0 keeps the one column / one row layout
	Columns int `json:"columns,omitempty"`
}

type ContentRowRequest struct {
	Type      string `json:"type"`
	Field     string `json:"field,omitempty"`
	Mode      string `json:"mode,omitempty"`
	Left      string `json:"left,omitempty"`
	Right     string `json:"right,omitempty"`
	LeftMode  string `json:"left_mode,omitempty"`
	RightMode string `json:"right_mode,omitempty"`
}

type UpdateAllSettingsRequest struct {
	Autoplay                 bool                         `json:"autoplay"`
	DefaultVolume            int                          `json:"default_volume" binding:"min=0,max=100"`
	Loop                     bool                         `json:"loop"`
	AbLoopControls           bool                         `json:"ab_loop_controls"`
	MarkerLoop               bool                         `json:"marker_loop"`
	VideosPerPage            int                          `json:"videos_per_page" binding:"required,min=1"`
	DefaultSortOrder         string                       `json:"default_sort_order" binding:"required"`
	DefaultTagSort           string                       `json:"default_tag_sort" binding:"required"`
	MarkerThumbnailCycling   bool                         `json:"marker_thumbnail_cycling"`
	HomepageConfig           UpdateHomepageConfigRequest  `json:"homepage_config" binding:"required"`
	ParsingRules             UpdateParsingRulesRequest    `json:"parsing_rules"`
	SortPreferences          UpdateSortPreferencesRequest `json:"sort_preferences" binding:"required"`
	PlaylistAutoAdvance      string                       `json:"playlist_auto_advance"`
	PlaylistCountdownSeconds int                          `json:"playlist_countdown_seconds"`
	ShowPageSizeSelector     bool                         `json:"show_page_size_selector"`
	AdvancedMarkerFilters    bool                         `json:"advanced_marker_filters"`
	DefaultMarkerView        string                       `json:"default_marker_view"`
	PaginationPosition       string                       `json:"pagination_position"`
	DateFormat               string                       `json:"date_format"`
	// PlayerGestures and GestureSeekStep keep their current value when omitted (nil / 0)
	PlayerGestures  *bool `json:"player_gestures"`
	GestureSeekStep int   `json:"gesture_seek_step"`
	// Nil (field absent) keeps the current value: both settings are on by default
	ShowReplayHeatmap   *bool                        `json:"show_replay_heatmap"`
	RecordReplayHeatmap *bool                        `json:"record_replay_heatmap"`
	SceneCardConfig     UpdateSceneCardConfigRequest `json:"scene_card_config"`
	GridDensity         string                       `json:"grid_density"`
	// InfiniteScroll: nil keeps the current value
	InfiniteScroll *bool `json:"infinite_scroll"`
	// SceneListView: nil keeps the current value
	SceneListView *SceneListViewRequest `json:"scene_list_view"`
	// ShowScrubber: nil keeps the current value
	ShowScrubber *bool `json:"show_scrubber"`
	// ScrubberMode: free or centered, nil keeps the current value
	ScrubberMode *string `json:"scrubber_mode"`
	// ScrubberWheel: the mouse wheel scrubs the thumbnail strip, nil keeps the current value
	ScrubberWheel *bool `json:"scrubber_wheel"`
	// AmbientGlow: blurred glow behind the watch page player, nil keeps the current value
	AmbientGlow *bool `json:"ambient_glow"`
	// WhatsNewAutoOpen: the What's new window opens on its own, nil keeps the current value
	WhatsNewAutoOpen *bool `json:"whats_new_auto_open"`
	// CardWatchProgress: progress bar on the cards of scenes watched partway, nil keeps the
	// current value
	CardWatchProgress *bool `json:"card_watch_progress"`
	// MiniPlayer: keep a playing video going in a floating mini-player when leaving the watch
	// page, nil keeps the current value
	MiniPlayer *bool `json:"mini_player"`
	// LibraryMapShowNames: name the unexplored zones of the library map (docs/LIBRARY_MAP.md)
	LibraryMapShowNames *bool `json:"library_map_show_names"`
	// ContentWidth: default, wide or full, nil keeps the current value
	ContentWidth *string `json:"content_width"`
	// Watch later queue (docs/WATCH_LATER.md): remove an item once watched to the end, and
	// where new items go (top or bottom); nil keeps the current value
	WatchLaterAutoRemove  *bool   `json:"watch_later_auto_remove"`
	WatchLaterAddPosition *string `json:"watch_later_add_position"`
	// PlaylistView: the default view of the playlist page, nil keeps the current value
	PlaylistView *string `json:"playlist_view"`
	// Theme: a theme id or "" (instance default), nil keeps the current value
	Theme *string `json:"theme"`
	// AccentColor: "#rrggbb" or "" (instance default), nil keeps the current value
	AccentColor *string `json:"accent_color"`
}

// SceneListViewRequest is the grid/table view per scene list page and the table columns.
type SceneListViewRequest struct {
	Pages   map[string]string `json:"pages"`
	Columns []string          `json:"columns"`
}
