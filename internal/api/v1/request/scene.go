package request

type UpdateSceneDetailsRequest struct {
	Title       string  `json:"title"`
	Description string  `json:"description"`
	ReleaseDate *string `json:"release_date,omitempty"`
	// SourceURL: absent leaves the source as it is, "" clears it
	SourceURL *string `json:"source_url,omitempty"`
}

type SetRatingRequest struct {
	Rating float64 `json:"rating" binding:"required,min=0.5,max=5"`
}

type SearchScenesRequest struct {
	Query       string `form:"q"`
	Tags        string `form:"tags"`
	Actors      string `form:"actors"`
	Studio      string `form:"studio"`
	MinDuration int    `form:"min_duration"`
	MaxDuration int    `form:"max_duration"`
	MinSize     int    `form:"min_size"` // megabytes
	MaxSize     int    `form:"max_size"` // megabytes
	// Library status filters (true / false, absent = any)
	HasActors    *bool   `form:"has_actors"`
	HasTags      *bool   `form:"has_tags"`
	HasStudio    *bool   `form:"has_studio"`
	SourceSite   string  `form:"source_site"` // comma-separated source sites (OR), e.g. "pornhub.com,xvideos.com"
	HasSource    *bool   `form:"has_source"`
	Watched      *bool   `form:"watched"`
	Rated        *bool   `form:"rated"`
	HasMarkers   *bool   `form:"has_markers"`
	MinDate      string  `form:"min_date"`
	MaxDate      string  `form:"max_date"`
	Resolution   string  `form:"resolution"`
	Sort         string  `form:"sort"`
	Page         int     `form:"page"`
	Limit        int     `form:"limit"`
	Liked        *bool   `form:"liked"`
	MinRating    float64 `form:"min_rating"`
	MaxRating    float64 `form:"max_rating"`
	MinJizzCount int     `form:"min_jizz_count"`
	MaxJizzCount int     `form:"max_jizz_count"`
	MatchType    string  `form:"match_type"`    // smart (default), words, exact; legacy broad, strict, frequency
	SearchIn     string  `form:"search_in"`     // comma-separated fields of the text: title,file,description,actors,tags,studio (empty = all)
	MarkerLabels string  `form:"marker_labels"` // Comma-separated list of marker labels
	Seed         int64   `form:"seed"`          // Random shuffle seed (0 = auto-generate)
}

type ApplySceneMetadataRequest struct {
	Title         *string  `json:"title,omitempty"`
	Description   *string  `json:"description,omitempty"`
	Studio        *string  `json:"studio,omitempty"`
	ThumbnailURL  *string  `json:"thumbnail_url,omitempty"`
	ActorIDs      []uint   `json:"actor_ids,omitempty"`
	TagNames      []string `json:"tag_names,omitempty"`
	ReleaseDate   *string  `json:"release_date,omitempty"`
	PornDBSceneID *string  `json:"porndb_scene_id,omitempty"`
	// SourceURL: absent leaves the source as it is, "" clears it
	SourceURL *string `json:"source_url,omitempty"`
}

type DeleteSceneRequest struct {
	Permanent bool `json:"permanent"`
}
