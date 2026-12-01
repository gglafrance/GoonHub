package request

// UpdateInstanceAppearanceRequest is the body of PUT /admin/appearance: the instance default
// theme (a theme id) and accent color ("#rrggbb"), both required.
type UpdateInstanceAppearanceRequest struct {
	Theme       string `json:"theme" binding:"required"`
	AccentColor string `json:"accent_color" binding:"required"`
}
