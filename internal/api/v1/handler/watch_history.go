package handler

import (
	"fmt"
	"goonhub/internal/api/v1/request"
	"goonhub/internal/api/v1/response"
	"goonhub/internal/apperrors"
	"goonhub/internal/core"
	"goonhub/internal/data"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

type WatchHistoryHandler struct {
	Service        *core.WatchHistoryService
	HeatmapService *core.ReplayHeatmapService
	// card data of the history scenes (see WithCardData)
	MarkerService   *core.MarkerService
	InteractionRepo data.InteractionRepository
	TagRepo         data.TagRepository
	ActorRepo       data.ActorRepository
	// WatchLater, when set, hears of the scenes watched to the end (docs/WATCH_LATER.md)
	WatchLater *core.WatchLaterService
	// LibraryMap, when set, hears of every recorded watch (docs/LIBRARY_MAP.md)
	LibraryMap *core.LibraryMapService
}

func NewWatchHistoryHandler(service *core.WatchHistoryService, heatmapService *core.ReplayHeatmapService) *WatchHistoryHandler {
	return &WatchHistoryHandler{Service: service, HeatmapService: heatmapService}
}

func (h *WatchHistoryHandler) RecordWatch(c *gin.Context) {
	userID, sceneID, ok := userAndScene(c)
	if !ok {
		return
	}

	var req request.RecordWatchRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}

	record := h.Service.RecordWatch
	if req.KeepResume {
		record = func(userID, sceneID uint, duration, _ int, _ bool) error {
			return h.Service.RecordWatchKeepResume(userID, sceneID, duration)
		}
	}
	if err := record(userID, sceneID, req.Duration, req.Position, req.Completed); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to record watch"})
		return
	}
	h.LibraryMap.OnWatched(userID)
	// Watched to the end: its watch later item is removed or marked watched (not for the
	// Goon2gether lobbies, which keep the resume position)
	if req.Completed && !req.KeepResume && h.WatchLater != nil {
		h.WatchLater.OnSceneCompleted(userID, sceneID)
	}

	c.JSON(http.StatusOK, gin.H{"success": true})
}

func (h *WatchHistoryHandler) GetResumePosition(c *gin.Context) {
	userID, sceneID, ok := userAndScene(c)
	if !ok {
		return
	}

	position, err := h.Service.GetResumePosition(userID, sceneID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get resume position"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"position": position})
}

// GetProgress is GET /history/progress?ids=1,2,3: {progress: {"<scene id>": {last_position,
// duration}}} for the scenes watched partway (cards progress bar). A GET so that it stays out
// of the audit log.
func (h *WatchHistoryHandler) GetProgress(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	var ids []uint
	if raw := strings.TrimSpace(c.Query("ids")); raw != "" {
		parts := strings.Split(raw, ",")
		if len(parts) > core.MaxProgressSceneIDs {
			response.Error(c, apperrors.NewValidationError(fmt.Sprintf("at most %d scene ids", core.MaxProgressSceneIDs)))
			return
		}
		for _, part := range parts {
			id, err := strconv.ParseUint(strings.TrimSpace(part), 10, 32)
			if err != nil {
				response.Error(c, apperrors.NewValidationError("ids must be a comma separated list of scene ids"))
				return
			}
			ids = append(ids, uint(id))
		}
	}
	progress, err := h.Service.GetProgress(userID, ids)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"progress": progress})
}

func (h *WatchHistoryHandler) GetSceneHistory(c *gin.Context) {
	userID, sceneID, ok := userAndScene(c)
	if !ok {
		return
	}

	limit := min(intQuery(c, "limit", 10, 1), 100)

	watches, err := h.Service.GetSceneHistory(userID, sceneID, limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get scene history"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"watches": watches})
}

func (h *WatchHistoryHandler) GetUserHistory(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}

	page := intQuery(c, "page", 1, 1)
	limit := min(intQuery(c, "limit", 20, 1), 100)

	entries, total, err := h.Service.GetUserHistory(userID, page, limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get history"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"entries": response.ToWatchHistoryEntriesResponse(entries, fileVisibility(c)),
		"total":   total,
		"page":    page,
		"limit":   limit,
	})
}

// rangeQuery returns the range query parameter: how many days back (30 by default), 0 for the
// whole history.
func rangeQuery(c *gin.Context) int { return intQuery(c, "range", 30, 0) }

func (h *WatchHistoryHandler) GetUserHistoryByDateRange(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}

	limit := min(intQuery(c, "limit", 2000, 1), 5000)

	// Custom date range takes precedence over range param
	sinceStr := c.Query("since")
	untilStr := c.Query("until")
	if sinceStr != "" && untilStr != "" {
		sinceTime, err := time.Parse("2006-01-02", sinceStr)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid 'since' date format, expected YYYY-MM-DD"})
			return
		}
		untilTime, err := time.Parse("2006-01-02", untilStr)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid 'until' date format, expected YYYY-MM-DD"})
			return
		}
		// Set until to end of day
		untilTime = untilTime.Add(24*time.Hour - time.Nanosecond)

		entries, err := h.Service.GetUserHistoryByTimeRange(userID, sinceTime, untilTime, limit)
		if err != nil {
			response.InternalError(c, "Failed to get history")
			return
		}

		response.OK(c, h.historyEntriesResponse(c, entries, userID))
		return
	}

	entries, err := h.Service.GetUserHistoryByDateRange(userID, rangeQuery(c), limit)
	if err != nil {
		response.InternalError(c, "Failed to get history")
		return
	}

	response.OK(c, h.historyEntriesResponse(c, entries, userID))
}

func (h *WatchHistoryHandler) GetDailyActivity(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}

	counts, err := h.Service.GetDailyActivity(userID, rangeQuery(c))
	if err != nil {
		response.InternalError(c, "Failed to get activity data")
		return
	}

	response.OK(c, gin.H{
		"counts": counts,
	})
}

// RecordReplayHeatmap adds watched ranges of a scene to the current user's "most replayed"
// histogram and returns the updated histogram.
func (h *WatchHistoryHandler) RecordReplayHeatmap(c *gin.Context) {
	userID, sceneID, ok := userAndScene(c)
	if !ok {
		return
	}

	var req request.RecordReplayHeatmapRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request body")
		return
	}

	ranges := make([]core.WatchedRange, len(req.Ranges))
	for i, r := range req.Ranges {
		ranges[i] = core.WatchedRange{Start: r[0], End: r[1]}
	}

	result, err := h.HeatmapService.Record(userID, sceneID, ranges, req.Duration)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, result)
}

// GetReplayHeatmap returns the current user's "most replayed" histogram of a scene.
func (h *WatchHistoryHandler) GetReplayHeatmap(c *gin.Context) {
	userID, sceneID, ok := userAndScene(c)
	if !ok {
		return
	}

	heatmap, err := h.HeatmapService.Get(userID, sceneID)
	if err != nil {
		response.Error(c, err)
		return
	}

	response.OK(c, heatmap)
}
