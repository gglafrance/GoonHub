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
	"goonhub/internal/pmv"
)

const (
	// pmvMaxBody bounds the JSON bodies (an edit of 10 000 cuts is about 2 MB)
	pmvMaxBody = 8 << 20
	// pmvUploadTimeout replaces the read timeout of the server while a music is received
	pmvUploadTimeout = 15 * time.Minute
	pmvPageSize      = 24
	pmvMaxPageSize   = 100
)

// PMVHandler serves the PMV generator (docs/PMV.md). Every route of /pmv needs pmv:use and
// scenes:view (routes.go); the service checks the owner and the audience.
type PMVHandler struct {
	Service *core.PMVService
}

func NewPMVHandler(service *core.PMVService) *PMVHandler {
	return &PMVHandler{Service: service}
}

func pmvViewer(c *gin.Context) (*core.UserAccess, bool) {
	access := middleware.GetAccess(c)
	if access == nil || access.UserID == 0 {
		response.Error(c, apperrors.NewUnauthorizedError("unauthorized"))
		return nil, false
	}
	return access, true
}

func pmvBody(c *gin.Context, into any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, pmvMaxBody)
	if err := c.ShouldBindJSON(into); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return false
	}
	return true
}

// RequireEnabled answers 403 PMV_DISABLED while the feature is off.
func (h *PMVHandler) RequireEnabled(c *gin.Context) {
	on, err := h.Service.Enabled()
	if err == nil && !on {
		err = apperrors.ErrPMVDisabled
	}
	if err != nil {
		response.Error(c, err)
		c.Abort()
		return
	}
	c.Next()
}

// Config is GET /pmv/config: whether the feature is on, the limits, and what the user uses.
func (h *PMVHandler) Config(c *gin.Context) {
	viewer, ok := pmvViewer(c)
	if !ok {
		return
	}
	cfg, err := h.Service.Config(viewer.UserID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, response.NewPMVConfigResponse(cfg))
}

// Settings is GET /admin/pmv/settings.
func (h *PMVHandler) Settings(c *gin.Context) {
	settings, err := h.Service.Settings()
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, settings)
}

// UpdateSettings is PUT /admin/pmv/settings: what is missing keeps its value.
func (h *PMVHandler) UpdateSettings(c *gin.Context) {
	current, err := h.Service.Settings()
	if err != nil {
		response.Error(c, err)
		return
	}
	if !pmvBody(c, current) {
		return
	}
	saved, err := h.Service.UpdateSettings(*current)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, saved)
}

// Tracks is GET /pmv/tracks: the user's music.
func (h *PMVHandler) Tracks(c *gin.Context) {
	viewer, ok := pmvViewer(c)
	if !ok {
		return
	}
	tracks, err := h.Service.Tracks(viewer.UserID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"tracks": response.NewPMVTrackItems(tracks)})
}

// UploadTrack is POST /pmv/tracks (multipart, field file): 201 with the analyzed music.
func (h *PMVHandler) UploadTrack(c *gin.Context) {
	viewer, ok := pmvViewer(c)
	if !ok {
		return
	}
	settings, err := h.Service.Settings()
	if err != nil {
		response.Error(c, err)
		return
	}
	_ = http.NewResponseController(c.Writer).SetReadDeadline(time.Now().Add(pmvUploadTimeout))
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, int64(settings.MaxTrackMB)<<20+1<<20)
	// Read as a stream: the file goes straight to the music directory
	reader, err := c.Request.MultipartReader()
	if err != nil {
		response.Error(c, apperrors.NewValidationErrorWithField("file", "an audio file is required (field file)"))
		return
	}
	for {
		part, err := reader.NextPart()
		if err != nil {
			var tooLarge *http.MaxBytesError
			switch {
			case errors.As(err, &tooLarge):
				response.Error(c, apperrors.NewPMVTrackTooLarge(settings.MaxTrackMB))
			case errors.Is(err, io.EOF):
				response.Error(c, apperrors.NewValidationErrorWithField("file", "an audio file is required (field file)"))
			default:
				response.Error(c, apperrors.NewValidationErrorWithField("file", "the upload was interrupted"))
			}
			return
		}
		if part.FormName() != "file" {
			continue
		}
		track, err := h.Service.UploadTrack(c.Request.Context(), viewer.UserID, part.FileName(), part)
		if err != nil {
			response.Error(c, err)
			return
		}
		response.Created(c, response.NewPMVTrackResponse(track))
		return
	}
}

// Track is GET /pmv/tracks/:uuid.
func (h *PMVHandler) Track(c *gin.Context) {
	viewer, ok := pmvViewer(c)
	if !ok {
		return
	}
	track, err := h.Service.Track(viewer.UserID, c.Param("uuid"))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, response.NewPMVTrackResponse(track))
}

// UpdateTrack is PUT /pmv/tracks/:uuid {name, rhythm, reset_rhythm}.
func (h *PMVHandler) UpdateTrack(c *gin.Context) {
	viewer, ok := pmvViewer(c)
	if !ok {
		return
	}
	var req request.PMVTrackRequest
	if !pmvBody(c, &req) {
		return
	}
	track, err := h.Service.UpdateTrack(viewer.UserID, c.Param("uuid"), core.PMVTrackInput{Name: req.Name, Rhythm: req.Rhythm, ResetRhythm: req.ResetRhythm})
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, response.NewPMVTrackResponse(track))
}

// DeleteTrack is DELETE /pmv/tracks/:uuid: 409 PMV_TRACK_IN_USE while a PMV uses it.
func (h *PMVHandler) DeleteTrack(c *gin.Context) {
	viewer, ok := pmvViewer(c)
	if !ok {
		return
	}
	if err := h.Service.DeleteTrack(viewer.UserID, c.Param("uuid")); err != nil {
		response.Error(c, err)
		return
	}
	response.NoContent(c)
}

// TrackAudio is GET /pmv/tracks/:uuid/audio (its owner only, with ranges).
func (h *PMVHandler) TrackAudio(c *gin.Context) {
	viewer, ok := pmvViewer(c)
	if !ok {
		return
	}
	track, err := h.Service.Track(viewer.UserID, c.Param("uuid"))
	h.serveAudio(c, track, err)
}

// ProjectAudio is GET /pmv/projects/:uuid/audio: the music of a project the user may watch.
func (h *PMVHandler) ProjectAudio(c *gin.Context) {
	viewer, ok := pmvViewer(c)
	if !ok {
		return
	}
	track, err := h.Service.ProjectTrack(viewer, c.Param("uuid"))
	h.serveAudio(c, track, err)
}

func (h *PMVHandler) serveAudio(c *gin.Context, track *data.PMVTrack, err error) {
	if err != nil {
		response.Error(c, err)
		return
	}
	f, err := h.Service.TrackFile(track)
	if err != nil {
		response.Error(c, err)
		return
	}
	defer f.Close()
	c.Header("Content-Type", "audio/mp4")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cache-Control", "private, max-age=86400")
	http.ServeContent(c.Writer, c.Request, "", track.CreatedAt, f)
}

// Projects is GET /pmv/projects?scope=mine|shared&page=&limit=: {projects, total}.
func (h *PMVHandler) Projects(c *gin.Context) {
	viewer, ok := pmvViewer(c)
	if !ok {
		return
	}
	limit, _ := strconv.Atoi(c.Query("limit"))
	if limit <= 0 {
		limit = pmvPageSize
	}
	limit = min(limit, pmvMaxPageSize)
	page, _ := strconv.Atoi(c.Query("page"))
	page = min(max(page, 1), 1_000_000)
	projects, total, err := h.Service.Projects(viewer, c.Query("scope") == "shared", limit, (page-1)*limit)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, response.NewPMVProjectList(projects, total))
}

func pmvEditInput(req request.PMVEditRequest) core.PMVEditInput {
	settings := pmv.DefaultSettings()
	if req.Settings != nil {
		settings = req.Settings.Settings
	}
	return core.PMVEditInput{TrackUUID: req.TrackUUID, Sources: req.Sources, Settings: settings, Cuts: req.Cuts, HEVC: req.HEVC}
}

// CreateProject is POST /pmv/projects {name, track_uuid, sources, settings, hevc}: 201 with a
// project ready to play. 400 PMV_NO_EXCERPT when the sources give nothing.
func (h *PMVHandler) CreateProject(c *gin.Context) {
	viewer, ok := pmvViewer(c)
	if !ok {
		return
	}
	var req request.PMVCreateRequest
	if !pmvBody(c, &req) {
		return
	}
	view, err := h.Service.CreateProject(viewer, req.Name, pmvEditInput(req.PMVEditRequest))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Created(c, response.NewPMVProjectResponse(view))
}

// Project is GET /pmv/projects/:uuid.
func (h *PMVHandler) Project(c *gin.Context) {
	viewer, ok := pmvViewer(c)
	if !ok {
		return
	}
	view, err := h.Service.Project(viewer, c.Param("uuid"))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, response.NewPMVProjectResponse(view))
}

// UpdateProject is PUT /pmv/projects/:uuid (autosave): {version, updated_at}, or 409
// PMV_VERSION_CONFLICT when it changed since expected_version.
func (h *PMVHandler) UpdateProject(c *gin.Context) {
	viewer, ok := pmvViewer(c)
	if !ok {
		return
	}
	var req request.PMVUpdateRequest
	if !pmvBody(c, &req) {
		return
	}
	in := core.PMVProjectInput{ExpectedVersion: req.ExpectedVersion, Name: req.Name, TrackUUID: req.TrackUUID, Sources: req.Sources, Cuts: req.Cuts}
	if req.Settings != nil {
		in.Settings = &req.Settings.Settings
	}
	p, err := h.Service.UpdateProject(viewer.UserID, c.Param("uuid"), in)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"version": p.Version, "updated_at": p.UpdatedAt})
}

// DeleteProject is DELETE /pmv/projects/:uuid. The music stays.
func (h *PMVHandler) DeleteProject(c *gin.Context) {
	viewer, ok := pmvViewer(c)
	if !ok {
		return
	}
	if err := h.Service.DeleteProject(viewer.UserID, c.Param("uuid")); err != nil {
		response.Error(c, err)
		return
	}
	response.NoContent(c)
}

// DuplicateProject is POST /pmv/projects/:uuid/duplicate: 201 with the private copy.
func (h *PMVHandler) DuplicateProject(c *gin.Context) {
	viewer, ok := pmvViewer(c)
	if !ok {
		return
	}
	view, err := h.Service.DuplicateProject(viewer, c.Param("uuid"))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Created(c, response.NewPMVProjectResponse(view))
}

// SetVisibility is PUT /pmv/projects/:uuid/visibility {visibility}.
func (h *PMVHandler) SetVisibility(c *gin.Context) {
	viewer, ok := pmvViewer(c)
	if !ok {
		return
	}
	var req request.PMVVisibilityRequest
	if !pmvBody(c, &req) {
		return
	}
	p, err := h.Service.SetVisibility(viewer, c.Param("uuid"), req.Visibility)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"visibility": p.Visibility})
}

// Unpublish is POST /pmv/projects/:uuid/unpublish (pmv:moderate).
func (h *PMVHandler) Unpublish(c *gin.Context) {
	viewer, ok := pmvViewer(c)
	if !ok {
		return
	}
	if err := h.Service.Unpublish(viewer, c.Param("uuid")); err != nil {
		response.Error(c, err)
		return
	}
	response.NoContent(c)
}

func (h *PMVHandler) edit(c *gin.Context, edit *core.PMVEdit, err error) {
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, response.NewPMVEditResponse(edit))
}

// Generate is POST /pmv/generate: an edit around the locked cuts. Nothing is saved.
func (h *PMVHandler) Generate(c *gin.Context) {
	viewer, ok := pmvViewer(c)
	if !ok {
		return
	}
	var req request.PMVEditRequest
	if !pmvBody(c, &req) {
		return
	}
	edit, err := h.Service.Generate(viewer, pmvEditInput(req))
	h.edit(c, edit, err)
}

// Alternatives is POST /pmv/alternatives: other excerpts for one cut. Nothing is saved.
func (h *PMVHandler) Alternatives(c *gin.Context) {
	viewer, ok := pmvViewer(c)
	if !ok {
		return
	}
	var req request.PMVAlternativesRequest
	if !pmvBody(c, &req) {
		return
	}
	edit, err := h.Service.Alternatives(viewer, pmvEditInput(req.PMVEditRequest), req.Index, req.Count, req.Variant)
	h.edit(c, edit, err)
}

// Resolve is POST /pmv/resolve {scene_ids, marker_ids}: the passages of a choice made by hand.
func (h *PMVHandler) Resolve(c *gin.Context) {
	viewer, ok := pmvViewer(c)
	if !ok {
		return
	}
	var req request.PMVResolveRequest
	if !pmvBody(c, &req) {
		return
	}
	edit, err := h.Service.Resolve(viewer, req.SceneIDs, req.MarkerIDs)
	h.edit(c, edit, err)
}
