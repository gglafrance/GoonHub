package handler

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"goonhub/internal/api/middleware"
	"goonhub/internal/api/v1/request"
	"goonhub/internal/api/v1/response"
	"goonhub/internal/apperrors"
	"goonhub/internal/core"
	"goonhub/internal/data"
)

// TVHandler serves the TV channels (docs/TV_CHANNELS.md):
//   - /tv: what a viewer needs (tv:watch and scenes:view), 404 TV_DISABLED while the TV is off,
//     but for GET /tv/status;
//   - /admin/tv: the settings (tv:manage_settings) and the channels of the instance
//     (tv:manage_channels), also while it is off;
//   - /tv/personal/channels: the user's own channels (tv:personal, when the instance allows
//     them), the same routes as the instance ones.
type TVHandler struct {
	Service *core.TVService
}

func NewTVHandler(service *core.TVService) *TVHandler { return &TVHandler{Service: service} }

// RegisterRoutes adds the routes to the protected API.
func (h *TVHandler) RegisterRoutes(protected *gin.RouterGroup) {
	perm := middleware.RequirePermission
	watch := protected.Group("/tv", perm(core.PermTVWatch), perm(core.PermScenesView))
	{
		watch.GET("/status", h.Status)
		watch.GET("/channels", h.Channels)
		watch.GET("/channels/:id", h.Tune)
		watch.GET("/guide", h.Guide)
		watch.POST("/channels/:id/heartbeat", h.Heartbeat)
		watch.POST("/channels/:id/watch", h.Watch)
		watch.POST("/leave", h.Leave)
		watch.GET("/channels/:id/chat", h.Chat)
		watch.POST("/channels/:id/chat", perm(core.PermTVChat), h.SendChat)
		watch.DELETE("/channels/:id/chat/:messageId", h.DeleteOwnChat)
		watch.POST("/channels/:id/chat/:messageId/reactions", perm(core.PermTVReact), h.AddChatReaction)
		watch.DELETE("/channels/:id/chat/:messageId/reactions", h.RemoveChatReaction)
		watch.POST("/channels/:id/reactions", perm(core.PermTVReact), h.React)
	}
	// The editors of the channels show the logos too: checked by the service
	protected.GET("/tv/channels/:id/logo", middleware.RequireAnyPermission(core.PermTVWatch, core.PermTVManageChannels), h.Logo)

	h.registerEditor(protected.Group("/tv/personal/channels", perm(core.PermTVWatch), perm(core.PermScenesView), perm(core.PermTVPersonal)), true)
	h.registerEditor(protected.Group("/admin/tv/channels", perm(core.PermTVManageChannels), perm(core.PermScenesView)), false)
	protected.DELETE("/admin/tv/channels/:id/chat/:messageId", perm(core.PermTVWatch), perm(core.PermScenesView), perm(core.PermTVModerateChat), h.ModerateChat)
	settings := protected.Group("/admin/tv", perm(core.PermTVManageSettings))
	{
		settings.GET("/settings", h.Settings)
		settings.PUT("/settings", h.UpdateSettings)
		settings.POST("/regenerate", h.RegenerateAll)
	}
}

func (h *TVHandler) registerEditor(g *gin.RouterGroup, personal bool) {
	e := &tvEditor{service: h.Service, personal: personal}
	g.GET("", e.list)
	g.POST("", e.create)
	g.POST("/from-template", e.fromTemplate)
	g.POST("/preview", e.preview)
	g.PUT("/order", e.order)
	g.GET("/:id", e.get)
	g.PUT("/:id", e.update)
	g.DELETE("/:id", e.delete)
	g.POST("/:id/duplicate", e.duplicate)
	g.POST("/:id/preview", e.preview)
	g.POST("/:id/regenerate", e.regenerate)
	g.GET("/:id/schedule", e.schedule)
	g.POST("/:id/logo", e.setLogo)
	g.DELETE("/:id/logo", e.deleteLogo)
}

func tvUser(c *gin.Context) (*core.UserAccess, bool) {
	access := middleware.GetAccess(c)
	if access == nil || access.UserID == 0 {
		response.Error(c, apperrors.NewUnauthorizedError("unauthorized"))
		return nil, false
	}
	return access, true
}

func tvChannelID(c *gin.Context) (uint, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 63)
	if err != nil || id == 0 {
		response.Error(c, apperrors.ErrTVChannelNotFound)
		return 0, false
	}
	return uint(id), true
}

// tvTarget reads the viewer and the channel of a request.
func tvTarget(c *gin.Context) (*core.UserAccess, uint, bool) {
	viewer, ok := tvUser(c)
	if !ok {
		return nil, 0, false
	}
	id, ok := tvChannelID(c)
	return viewer, id, ok
}

func tvBind(c *gin.Context, target any) bool {
	if err := c.ShouldBindJSON(target); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return false
	}
	return true
}

// Status is GET /tv/status.
func (h *TVHandler) Status(c *gin.Context) {
	response.OK(c, response.NewTVStatus(h.Service.Settings(), h.Service.Now()))
}

// Channels is GET /tv/channels: the viewer's channels with what is on and next.
func (h *TVHandler) Channels(c *gin.Context) {
	viewer, ok := tvUser(c)
	if !ok {
		return
	}
	channels, err := h.Service.OnNow(viewer)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, response.NewTVChannels(channels, h.Service.Now()))
}

// Tune is GET /tv/channels/:id: what a player needs to follow a channel.
func (h *TVHandler) Tune(c *gin.Context) {
	viewer, id, ok := tvTarget(c)
	if !ok {
		return
	}
	ch, entries, err := h.Service.Tune(viewer, id)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, response.NewTVTune(ch, entries, h.Service.Now()))
}

// Guide is GET /tv/guide?from=<RFC 3339>&hours=.
func (h *TVHandler) Guide(c *gin.Context) {
	viewer, ok := tvUser(c)
	if !ok {
		return
	}
	var from time.Time
	if raw := c.Query("from"); raw != "" {
		parsed, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			response.Error(c, apperrors.NewValidationErrorWithField("from", "from must be an RFC 3339 date"))
			return
		}
		from = parsed
	}
	hours, _ := strconv.Atoi(c.Query("hours"))
	start, end, guide, err := h.Service.Guide(viewer, from, hours)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, response.NewTVGuide(start, end, guide, h.Service.Now()))
}

// Heartbeat is POST /tv/channels/:id/heartbeat {tab_id}: {viewers, chat_rev} (viewers null: not
// shown).
func (h *TVHandler) Heartbeat(c *gin.Context) {
	viewer, id, ok := tvTarget(c)
	if !ok {
		return
	}
	var req request.TVTabRequest
	if !tvBind(c, &req) {
		return
	}
	if req.TabID == "" || len(req.TabID) > 64 {
		response.Error(c, apperrors.NewValidationErrorWithField("tab_id", "invalid tab_id"))
		return
	}
	pulse, err := h.Service.Heartbeat(c.Request.Context(), viewer, id, req.TabID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, pulse)
}

// Leave is POST /tv/leave {tab_id}.
func (h *TVHandler) Leave(c *gin.Context) {
	viewer, ok := tvUser(c)
	if !ok {
		return
	}
	var req request.TVTabRequest
	if !tvBind(c, &req) {
		return
	}
	h.Service.Leave(viewer, req.TabID)
	response.NoContent(c)
}

// Watch is POST /tv/channels/:id/watch {scene_id, duration}: {recorded}, false when the
// instance does not count what is watched on TV.
func (h *TVHandler) Watch(c *gin.Context) {
	viewer, id, ok := tvTarget(c)
	if !ok {
		return
	}
	var req request.TVWatchRequest
	if !tvBind(c, &req) {
		return
	}
	recorded, err := h.Service.RecordWatch(viewer, id, req.SceneID, req.Duration)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"recorded": recorded})
}

// Logo is GET /tv/channels/:id/logo?v=.
func (h *TVHandler) Logo(c *gin.Context) {
	viewer, id, ok := tvTarget(c)
	if !ok {
		return
	}
	image, updated, err := h.Service.Logo(viewer, id)
	if err != nil {
		response.Error(c, err)
		return
	}
	c.Header("Cache-Control", "private, max-age=86400")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Last-Modified", updated.UTC().Format(http.TimeFormat))
	c.Data(http.StatusOK, "image/jpeg", image)
}

// Settings is GET /admin/tv/settings: {settings, defaults}.
func (h *TVHandler) Settings(c *gin.Context) {
	response.OK(c, gin.H{"settings": h.Service.Settings(), "defaults": core.DefaultTVSettings()})
}

// UpdateSettings is PUT /admin/tv/settings: the fields given are changed. schedules_outdated
// says that the schedules already made follow the old settings.
func (h *TVHandler) UpdateSettings(c *gin.Context) {
	viewer, ok := tvUser(c)
	if !ok {
		return
	}
	patch, err := io.ReadAll(io.LimitReader(c.Request.Body, 64<<10))
	if err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	res, err := h.Service.UpdateSettings(patch, viewer.UserID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"settings": res.Settings, "schedules_outdated": res.SchedulesOutdated})
}

// RegenerateAll is POST /admin/tv/regenerate: 202, the schedules are made in the background.
func (h *TVHandler) RegenerateAll(c *gin.Context) {
	if err := h.Service.RegenerateAll(); err != nil {
		response.Error(c, err)
		return
	}
	c.Status(http.StatusAccepted)
}

// tvEditor serves the management of the channels of the instance, or of the user's own.
type tvEditor struct {
	service  *core.TVService
	personal bool
}

// scope reads whose channels the request is about.
func (e *tvEditor) scope(c *gin.Context) (core.TVScope, uint, bool) {
	user, ok := tvUser(c)
	if !ok {
		return core.TVScope{}, 0, false
	}
	if e.personal {
		return core.TVScope{Owner: &user.UserID}, user.UserID, true
	}
	return core.TVScope{}, user.UserID, true
}

func (e *tvEditor) target(c *gin.Context) (core.TVScope, uint, bool) {
	scope, _, ok := e.scope(c)
	if !ok {
		return scope, 0, false
	}
	id, ok := tvChannelID(c)
	return scope, id, ok
}

func (e *tvEditor) reply(c *gin.Context, ch *data.TVChannel, err error) {
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, response.NewTVEditorChannel(ch))
}

func (e *tvEditor) list(c *gin.Context) {
	scope, _, ok := e.scope(c)
	if !ok {
		return
	}
	channels, err := e.service.Channels(scope)
	if err != nil {
		response.Error(c, err)
		return
	}
	cfg := e.service.Settings()
	out := response.TVEditorResponse{Channels: response.NewTVEditorChannels(channels), MaxChannels: cfg.MaxPersonalPerUser, Roles: []string{},
		Templates: core.TVTemplates(), Defaults: response.NewTVEditorDefaults(cfg)}
	if !e.personal {
		out.MaxChannels = cfg.MaxChannels
		if out.Roles, err = e.service.RoleNames(); err != nil {
			response.Error(c, err)
			return
		}
	}
	response.OK(c, out)
}

func (e *tvEditor) get(c *gin.Context) {
	scope, id, ok := e.target(c)
	if !ok {
		return
	}
	ch, err := e.service.Channel(scope, id)
	e.reply(c, ch, err)
}

func (e *tvEditor) create(c *gin.Context) {
	scope, userID, ok := e.scope(c)
	if !ok {
		return
	}
	var req request.TVChannelRequest
	if !tvBind(c, &req) {
		return
	}
	ch, err := e.service.CreateChannel(c.Request.Context(), scope, userID, req.Input())
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Created(c, response.NewTVEditorChannel(ch))
}

func (e *tvEditor) fromTemplate(c *gin.Context) {
	scope, userID, ok := e.scope(c)
	if !ok {
		return
	}
	var req request.TVTemplateRequest
	if !tvBind(c, &req) {
		return
	}
	ch, err := e.service.CreateFromTemplate(c.Request.Context(), scope, userID, req.Template)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Created(c, response.NewTVEditorChannel(ch))
}

func (e *tvEditor) update(c *gin.Context) {
	scope, id, ok := e.target(c)
	if !ok {
		return
	}
	var req request.TVChannelRequest
	if !tvBind(c, &req) {
		return
	}
	ch, err := e.service.UpdateChannel(c.Request.Context(), scope, id, req.Input())
	e.reply(c, ch, err)
}

func (e *tvEditor) delete(c *gin.Context) {
	scope, id, ok := e.target(c)
	if !ok {
		return
	}
	if _, err := e.service.DeleteChannel(scope, id); err != nil {
		response.Error(c, err)
		return
	}
	response.NoContent(c)
}

func (e *tvEditor) duplicate(c *gin.Context) {
	scope, userID, ok := e.scope(c)
	if !ok {
		return
	}
	id, ok := tvChannelID(c)
	if !ok {
		return
	}
	ch, err := e.service.DuplicateChannel(c.Request.Context(), scope, id, userID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Created(c, response.NewTVEditorChannel(ch))
}

func (e *tvEditor) order(c *gin.Context) {
	scope, _, ok := e.scope(c)
	if !ok {
		return
	}
	var req request.TVOrderRequest
	if !tvBind(c, &req) {
		return
	}
	channels, err := e.service.ReorderChannels(scope, req.IDs, req.Renumber)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"channels": response.NewTVEditorChannels(channels)})
}

// preview computes the schedule of the channel with the changes sent (a new one without id).
func (e *tvEditor) preview(c *gin.Context) {
	scope, _, ok := e.scope(c)
	if !ok {
		return
	}
	var id uint
	if c.Param("id") != "" {
		if id, ok = tvChannelID(c); !ok {
			return
		}
	}
	var req request.TVChannelRequest
	if !tvBind(c, &req) {
		return
	}
	preview, err := e.service.PreviewChannel(scope, id, req.Input())
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, response.NewTVPreview(preview))
}

func (e *tvEditor) regenerate(c *gin.Context) {
	scope, id, ok := e.target(c)
	if !ok {
		return
	}
	var req request.TVRegenerateRequest
	if c.Request.ContentLength != 0 && !tvBind(c, &req) {
		return
	}
	ch, err := e.service.Regenerate(c.Request.Context(), scope, id, req.Seed)
	e.reply(c, ch, err)
}

func (e *tvEditor) schedule(c *gin.Context) {
	scope, id, ok := e.target(c)
	if !ok {
		return
	}
	hours, err := strconv.Atoi(c.DefaultQuery("hours", "24"))
	if err != nil {
		hours = 24
	}
	entries, err := e.service.Schedule(scope, id, hours)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, response.NewTVSchedule(entries, e.service.Now()))
}

// setLogo is POST .../:id/logo (multipart, field image).
func (e *tvEditor) setLogo(c *gin.Context) {
	scope, id, ok := e.target(c)
	if !ok {
		return
	}
	tooLarge := core.ErrProfileImageTooLarge("the image is too large")
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, core.TVLogoMaxBytes+1<<20)
	header, err := c.FormFile("image")
	if err != nil {
		var limit *http.MaxBytesError
		if errors.As(err, &limit) {
			response.Error(c, tooLarge)
			return
		}
		response.BadRequest(c, "an image file is required (field image)")
		return
	}
	if header.Size > core.TVLogoMaxBytes {
		response.Error(c, tooLarge)
		return
	}
	file, err := header.Open()
	if err != nil {
		response.BadRequest(c, "failed to read the image")
		return
	}
	defer file.Close()
	raw, err := io.ReadAll(file)
	if err != nil {
		response.BadRequest(c, "failed to read the image")
		return
	}
	ch, err := e.service.SetLogo(scope, id, raw)
	e.reply(c, ch, err)
}

func (e *tvEditor) deleteLogo(c *gin.Context) {
	scope, id, ok := e.target(c)
	if !ok {
		return
	}
	ch, err := e.service.DeleteLogo(scope, id)
	e.reply(c, ch, err)
}
