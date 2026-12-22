package handler

import (
	"context"
	"errors"
	"fmt"
	"goonhub/internal/api/middleware"
	"goonhub/internal/api/v1/request"
	"goonhub/internal/api/v1/response"
	"goonhub/internal/apperrors"
	"goonhub/internal/core"
	"goonhub/internal/data"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

type AdminHandler struct {
	AdminService    *core.AdminService
	RBACService     RBACManager
	SceneService    *core.SceneService
	AppSettingsRepo data.AppSettingsRepository
	// Invites tells who invited each account in the user list (nil: not shown)
	Invites InvitedByLookup
	// SmartPlaylists gives the cap of the smart playlists shown with the app settings (nil: not
	// shown, core.PlaylistService)
	SmartPlaylists SmartPlaylistLimiter
	// Mosaics gives the most mosaics per account shown with the app settings (nil: not shown,
	// core.MosaicService)
	Mosaics MosaicLimiter
}

// MosaicLimiter returns the most mosaics per account and where it comes from (docs/MOSAIC.md).
type MosaicLimiter interface {
	Limits() core.MosaicLimits
}

// SmartPlaylistLimiter returns the cap of the smart playlists and where it comes from
// (docs/SMART_PLAYLISTS.md).
type SmartPlaylistLimiter interface {
	SmartLimits() core.SmartPlaylistLimits
}

// InvitedByLookup returns who invited the given accounts (core.InviteService, docs/INVITES.md).
type InvitedByLookup interface {
	InvitedBy(ctx context.Context, userIDs []uint) (map[uint]data.InvitedBy, error)
}

// invitedByResponse is who invited an account (inviter null once deleted, invite_id null once
// the invite was deleted).
type invitedByResponse struct {
	InviterID       *uint  `json:"inviter_id"`
	InviterUsername string `json:"inviter_username"`
	InviteID        *uint  `json:"invite_id"`
}

func NewAdminHandler(adminService *core.AdminService, rbacService RBACManager, sceneService *core.SceneService, appSettingsRepo data.AppSettingsRepository) *AdminHandler {
	return &AdminHandler{
		AdminService:    adminService,
		RBACService:     rbacService,
		SceneService:    sceneService,
		AppSettingsRepo: appSettingsRepo,
	}
}

func (h *AdminHandler) ListUsers(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))

	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}

	users, total, err := h.AdminService.ListUsers(page, limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to list users"})
		return
	}

	type userResponse struct {
		ID           uint   `json:"id"`
		Username     string `json:"username"`
		Role         string `json:"role"`
		ShareMarkers bool   `json:"share_markers"`
		CreatedAt    string `json:"created_at"`
		LastLoginAt  string `json:"last_login_at,omitempty"`
		// InvitedBy: the account was created through an invite
		InvitedBy *invitedByResponse `json:"invited_by,omitempty"`
	}

	var invitedBy map[uint]data.InvitedBy
	if h.Invites != nil && len(users) > 0 {
		ids := make([]uint, len(users))
		for i := range users {
			ids[i] = users[i].ID
		}
		var err error
		if invitedBy, err = h.Invites.InvitedBy(c.Request.Context(), ids); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to list users"})
			return
		}
	}

	userList := make([]userResponse, 0, len(users))
	for _, u := range users {
		ur := userResponse{
			ID:           u.ID,
			Username:     u.Username,
			Role:         u.Role,
			ShareMarkers: u.ShareMarkers,
			CreatedAt:    u.CreatedAt.Format("2006-01-02T15:04:05Z"),
		}
		if u.LastLoginAt != nil {
			ur.LastLoginAt = u.LastLoginAt.Format("2006-01-02T15:04:05Z")
		}
		if ib, ok := invitedBy[u.ID]; ok {
			ur.InvitedBy = &invitedByResponse{InviterID: ib.InviterID, InviterUsername: ib.InviterUsername, InviteID: ib.InviteID}
		}
		userList = append(userList, ur)
	}

	c.JSON(http.StatusOK, gin.H{
		"users": userList,
		"total": total,
		"page":  page,
		"limit": limit,
	})
}

func (h *AdminHandler) CreateUser(c *gin.Context) {
	var req request.CreateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request: " + err.Error()})
		return
	}

	if err := h.AdminService.CreateUser(middleware.GetAccess(c), req.Username, req.Password, req.Role); err != nil {
		adminUserError(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{"message": "User created successfully"})
}

func (h *AdminHandler) UpdateUserRole(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid user ID"})
		return
	}

	var req request.UpdateUserRoleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request: " + err.Error()})
		return
	}

	if err := h.AdminService.UpdateUserRole(middleware.GetAccess(c), uint(id), req.Role); err != nil {
		adminUserError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "User role updated successfully"})
}

// UpdateUserShareMarkers sets whether a user's markers are visible (read-only) to every user.
func (h *AdminHandler) UpdateUserShareMarkers(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		response.Error(c, apperrors.NewValidationError("invalid user ID"))
		return
	}

	var req request.UpdateUserShareMarkersRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request: "+err.Error()))
		return
	}

	if err := h.AdminService.SetUserShareMarkers(uint(id), *req.ShareMarkers); err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, gin.H{"id": uint(id), "share_markers": *req.ShareMarkers})
}

func (h *AdminHandler) ResetUserPassword(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid user ID"})
		return
	}

	var req request.ResetPasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request: " + err.Error()})
		return
	}

	// every session of the user is signed out (the actor's own current one is kept)
	actorSession := ""
	if payload, perr := middleware.GetUserFromContext(c); perr == nil {
		actorSession = payload.SessionID
	}
	if err := h.AdminService.ResetUserPasswordKeeping(middleware.GetAccess(c), uint(id), req.NewPassword, actorSession); err != nil {
		var appErr apperrors.AppError
		if errors.As(err, &appErr) {
			response.Error(c, err)
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Password reset successfully"})
}

func (h *AdminHandler) DeleteUser(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid user ID"})
		return
	}

	if err := h.AdminService.DeleteUser(middleware.GetAccess(c), uint(id)); err != nil {
		adminUserError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "User deleted successfully"})
}

// Trash management endpoints

func (h *AdminHandler) RestoreScene(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid scene ID"})
		return
	}

	if err := h.SceneService.RestoreSceneFromTrash(uint(id)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Scene restored from trash"})
}

func (h *AdminHandler) PermanentDeleteScene(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid scene ID"})
		return
	}

	if err := h.SceneService.HardDeleteScene(uint(id)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.Status(http.StatusNoContent)
}

func (h *AdminHandler) EmptyTrash(c *gin.Context) {
	deleted, err := h.SceneService.EmptyTrash()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Trash emptied",
		"deleted": deleted,
	})
}

// App settings endpoints

// Bounds of app_settings.trash_retention_days.
const (
	minTrashRetentionDays = 1
	maxTrashRetentionDays = 3650
)

// appSettingsResponse is the app settings with, for the admin form, the cap of the smart
// playlists applied now and its default (the setting itself is smart_playlist_max_items), and
// the same for the mosaics per account (mosaic_max_per_user).
type appSettingsResponse struct {
	*data.AppSettingsRecord
	SmartPlaylistLimits *core.SmartPlaylistLimits `json:"smart_playlist_limits,omitempty"`
	MosaicLimits        *core.MosaicLimits        `json:"mosaic_limits,omitempty"`
}

func (h *AdminHandler) appSettingsResponse(settings *data.AppSettingsRecord) appSettingsResponse {
	resp := appSettingsResponse{AppSettingsRecord: settings}
	if h.SmartPlaylists != nil {
		limits := h.SmartPlaylists.SmartLimits()
		resp.SmartPlaylistLimits = &limits
	}
	if h.Mosaics != nil {
		limits := h.Mosaics.Limits()
		resp.MosaicLimits = &limits
	}
	return resp
}

func (h *AdminHandler) GetAppSettings(c *gin.Context) {
	settings, err := h.AppSettingsRepo.Get()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get app settings"})
		return
	}

	c.JSON(http.StatusOK, h.appSettingsResponse(settings))
}

func (h *AdminHandler) UpdateAppSettings(c *gin.Context) {
	// Start from the current settings so that fields missing from the request keep their
	// value instead of being reset (e.g. transcoding_enabled from an older client)
	current, err := h.AppSettingsRepo.Get()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get app settings"})
		return
	}
	req := *current
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request: " + err.Error()})
		return
	}
	// The trash cleanup permanently deletes the scenes (and files) older than the retention
	if req.TrashRetentionDays < minTrashRetentionDays || req.TrashRetentionDays > maxTrashRetentionDays {
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("trash_retention_days must be between %d and %d", minTrashRetentionDays, maxTrashRetentionDays)})
		return
	}
	// The cap of the smart playlists (null: back to the config default); each smart playlist
	// read resolves up to that many scenes
	if v := req.SmartPlaylistMaxItems; v != nil && (*v < core.MinSmartPlaylistMaxItems || *v > core.MaxSmartPlaylistMaxItems) {
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("smart_playlist_max_items must be between %d and %d", core.MinSmartPlaylistMaxItems, core.MaxSmartPlaylistMaxItems)})
		return
	}

	// The most mosaics per account (0: no limit, null: back to the config default)
	if v := req.MosaicMaxPerUser; v != nil && (*v < 0 || *v > core.MaxMosaicsPerUser) {
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("mosaic_max_per_user must be between 0 and %d", core.MaxMosaicsPerUser)})
		return
	}

	if err := h.AppSettingsRepo.Upsert(&req); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update app settings"})
		return
	}

	updated, err := h.AppSettingsRepo.Get()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to read updated settings"})
		return
	}

	c.JSON(http.StatusOK, h.appSettingsResponse(updated))
}
