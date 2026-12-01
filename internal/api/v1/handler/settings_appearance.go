package handler

import (
	"github.com/gin-gonic/gin"

	"goonhub/internal/api/middleware"
	"goonhub/internal/api/v1/request"
	"goonhub/internal/api/v1/response"
	"goonhub/internal/apperrors"
	"goonhub/internal/core"
	"goonhub/internal/data"
)

// Appearance routes (docs/THEMES.md). The user's own theme and accent are saved with the other
// settings (PUT/PATCH /settings, fields theme and accent_color); these routes serve the instance
// default and the resolved appearance alone.

// settingsResponse returns the settings as the user may see them, with their resolved
// appearance.
func (h *SettingsHandler) settingsResponse(c *gin.Context, settings *data.UserSettings) *data.UserSettings {
	out := settingsForUser(c, settings)
	if h.Appearance == nil {
		return out
	}
	view, err := h.Appearance.View(out, middleware.GetAccess(c))
	if err != nil {
		// the settings are still served: the client keeps its cached appearance
		return out
	}
	if out == settings {
		copied := *settings
		out = &copied
	}
	out.Appearance = view
	return out
}

// checkAppearanceChange refuses a theme or accent change the user may not make
// (core.CheckAppearanceChange). A value equal to the stored one is not a change: a client that
// sends back all the settings it read is not refused.
func (h *SettingsHandler) checkAppearanceChange(c *gin.Context, userID uint, theme, accentColor *string) error {
	access := middleware.GetAccess(c)
	err := core.CheckAppearanceChange(theme, accentColor, access)
	if err == nil || !apperrors.IsForbidden(err) {
		return err
	}
	current, getErr := h.SettingsService.GetSettings(userID)
	if getErr != nil {
		return err
	}
	if theme != nil && *theme == current.Theme {
		theme = nil
	}
	if accentColor != nil {
		if norm, ok := core.NormalizeAccentColor(*accentColor); (ok && norm == current.AccentColor) || *accentColor == current.AccentColor {
			accentColor = nil
		}
	}
	return core.CheckAppearanceChange(theme, accentColor, access)
}

// notifyAppearanceChanged tells the user's other tabs when a save changed the theme or accent.
func (h *SettingsHandler) notifyAppearanceChanged(userID uint, theme, accentColor *string) {
	if h.Appearance != nil && (theme != nil || accentColor != nil) {
		h.Appearance.NotifyUserChanged(userID)
	}
}

// GetInstanceAppearance answers GET /appearance (public: the login page uses it): the instance
// default theme and accent color.
func (h *SettingsHandler) GetInstanceAppearance(c *gin.Context) {
	def, err := h.Appearance.Default()
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, def)
}

// GetMyAppearance answers GET /settings/appearance: the theme and accent the user gets and the
// instance default.
func (h *SettingsHandler) GetMyAppearance(c *gin.Context) {
	userPayload, err := middleware.GetUserFromContext(c)
	if err != nil {
		response.Error(c, apperrors.NewUnauthorizedError("not authenticated"))
		return
	}
	settings, err := h.SettingsService.GetSettings(userPayload.UserID)
	if err != nil {
		response.Error(c, apperrors.NewInternalError("failed to fetch settings", err))
		return
	}
	view, err := h.Appearance.View(settings, middleware.GetAccess(c))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, view)
}

// UpdateInstanceAppearance answers PUT /admin/appearance (appearance:manage_default): sets the
// instance default theme and accent color.
func (h *SettingsHandler) UpdateInstanceAppearance(c *gin.Context) {
	userPayload, err := middleware.GetUserFromContext(c)
	if err != nil {
		response.Error(c, apperrors.NewUnauthorizedError("not authenticated"))
		return
	}
	var req request.UpdateInstanceAppearanceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("theme and accent_color are required"))
		return
	}
	def, err := h.Appearance.SetDefault(req.Theme, req.AccentColor, userPayload.UserID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, def)
}
