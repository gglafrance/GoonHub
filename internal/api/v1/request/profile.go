package request

import "goonhub/internal/data"

// UpdateProfileRequest is the body of PATCH /profiles/me (absent fields are unchanged).
type UpdateProfileRequest struct {
	DisplayName *string `json:"display_name"`
	Bio         *string `json:"bio"`
}

// SetProfileLayoutRequest is the body of PUT /profiles/me/layout: the ordered blocks, or
// reset to go back to the default layout.
type SetProfileLayoutRequest struct {
	Blocks []data.ProfileBlockConfig `json:"blocks"`
	Reset  bool                      `json:"reset"`
}

// SetFavoriteScenesRequest is the body of PUT /profiles/me/showcases/scenes.
type SetFavoriteScenesRequest struct {
	SceneIDs []uint `json:"scene_ids"`
}

// SetFavoriteMarkersRequest is the body of PUT /profiles/me/showcases/markers.
type SetFavoriteMarkersRequest struct {
	MarkerIDs []uint `json:"marker_ids"`
}

// SetProfileBannerRequest is the body of PUT /profiles/me/banner: type "scene" (with
// scene_id) or "none". Uploads use POST /profiles/me/banner.
type SetProfileBannerRequest struct {
	Type    string `json:"type"`
	SceneID uint   `json:"scene_id"`
}

// SetProfileTabsRequest is the body of PUT /profiles/me/tabs: the tabs with their sections, or
// reset to go back to the default tabs.
type SetProfileTabsRequest struct {
	Tabs  []data.ProfileTab `json:"tabs"`
	Reset bool              `json:"reset"`
}

// CustomListRequest is the body of POST /profiles/me/lists and PUT /profiles/me/lists/:id.
// The filters are the saved search filters (typed, validated by the service).
type CustomListRequest struct {
	Title           string       `json:"title"`
	Filters         data.Filters `json:"filters"`
	SavedSearchUUID string       `json:"saved_search_uuid"`
	Audience        string       `json:"audience"`
	// Figures: auto (default), none, jizz, rating, liked, views
	Figures string `json:"figures"`
}

// SaveProfileEditorRequest is the body of PUT /profiles/me/editor: the changes of the profile
// editor's draft, saved in one transaction. Absent fields are unchanged.
type SaveProfileEditorRequest struct {
	DisplayName *string           `json:"display_name"`
	Bio         *string           `json:"bio"`
	Tabs        []data.ProfileTab `json:"tabs"`
	ResetTabs   bool              `json:"reset_tabs"`
	// Privacy: item -> audience or "default"
	Privacy           map[string]string `json:"privacy"`
	FavoriteSceneIDs  *[]uint           `json:"favorite_scene_ids"`
	FavoriteMarkerIDs *[]uint           `json:"favorite_marker_ids"`
	// Banner: {type: "none"} or {type: "scene", scene_id}
	Banner       *SetProfileBannerRequest `json:"banner"`
	RemoveAvatar bool                     `json:"remove_avatar"`
}

// PreviewProfileRequest is the body of POST /profiles/me/preview: the owner's profile as an
// audience sees it, with the unsaved tabs and privacy choices of the draft.
type PreviewProfileRequest struct {
	Tab     string            `json:"tab"`
	ViewAs  string            `json:"view_as"`
	Tabs    []data.ProfileTab `json:"tabs"`
	Privacy map[string]string `json:"privacy"`
}

// PreviewProfileBlocksRequest is the body of POST /profiles/me/blocks/preview: draft blocks
// to fetch for the editor's live preview.
type PreviewProfileBlocksRequest struct {
	Blocks []data.ProfileBlockConfig `json:"blocks"`
}
