package handler

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"goonhub/internal/api/v1/request"
	"goonhub/internal/api/v1/response"
	"goonhub/internal/core"
	"goonhub/internal/data"
)

// Marker playlist routes (docs/MARKER_PLAYLISTS.md): /playlists/:uuid/markers...

// playlistMarkerTarget reads the viewer and the playlist UUID, answering 400 when missing.
func (h *PlaylistHandler) playlistMarkerTarget(c *gin.Context) (*core.UserAccess, string, bool) {
	viewer, ok := h.viewer(c)
	if !ok {
		return nil, "", false
	}
	uuidStr := c.Param("uuid")
	if _, err := uuid.Parse(uuidStr); err != nil {
		response.BadRequest(c, "Invalid playlist UUID")
		return nil, "", false
	}
	return viewer, uuidStr, true
}

// AddMarkers adds markers by ID: {marker_ids} -> {added, skipped}.
func (h *PlaylistHandler) AddMarkers(c *gin.Context) {
	viewer, uuidStr, ok := h.playlistMarkerTarget(c)
	if !ok {
		return
	}
	var req request.PlaylistMarkerIDsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "marker_ids is required")
		return
	}
	result, err := h.Service.AddMarkers(viewer, uuidStr, req.MarkerIDs)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, result)
}

// AddMarkersFromFilter adds every marker of a marker listing (a label, or the filtered list of
// all markers) -> {added, skipped}.
func (h *PlaylistHandler) AddMarkersFromFilter(c *gin.Context) {
	viewer, uuidStr, ok := h.playlistMarkerTarget(c)
	if !ok {
		return
	}
	var req request.AddPlaylistMarkersFromFilterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request body")
		return
	}
	filter := core.PlaylistMarkerFilter{
		Label: strings.TrimSpace(req.Label),
		Options: data.MarkerListOptions{
			SortBy:     req.Sort,
			Seed:       req.Seed,
			RangesOnly: req.RangesOnly,
			Labels:     splitQueryList(req.Labels),
			Tags:       splitQueryList(req.Tags),
			Actors:     splitQueryList(req.Actors),
			Studio:     strings.TrimSpace(req.Studio),
			MarkerTags: splitQueryList(req.MarkerTags),
		},
	}
	result, err := h.Service.AddMarkersFromFilter(viewer, uuidStr, filter)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, result)
}

// RemoveMarker removes one marker (:markerId).
func (h *PlaylistHandler) RemoveMarker(c *gin.Context) {
	viewer, uuidStr, ok := h.playlistMarkerTarget(c)
	if !ok {
		return
	}
	markerID, err := strconv.ParseUint(c.Param("markerId"), 10, 64)
	if err != nil || markerID == 0 {
		response.BadRequest(c, "Invalid marker ID")
		return
	}
	if err := h.Service.RemoveMarker(viewer, uuidStr, uint(markerID)); err != nil {
		response.Error(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// RemoveMarkers removes several markers: {marker_ids, expected_version?} (409 when the items
// changed since expected_version).
func (h *PlaylistHandler) RemoveMarkers(c *gin.Context) {
	viewer, uuidStr, ok := h.playlistMarkerTarget(c)
	if !ok {
		return
	}
	var req request.PlaylistMarkerIDsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "marker_ids is required")
		return
	}
	if err := h.Service.RemoveMarkers(viewer, uuidStr, req.MarkerIDs, req.ExpectedVersion); err != nil {
		response.Error(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// ReorderMarkers sets the order of the markers: {marker_ids, expected_version?} in the new
// order (409 when the items changed since expected_version).
func (h *PlaylistHandler) ReorderMarkers(c *gin.Context) {
	viewer, uuidStr, ok := h.playlistMarkerTarget(c)
	if !ok {
		return
	}
	var req request.PlaylistMarkerIDsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "marker_ids is required")
		return
	}
	if err := h.Service.ReorderMarkers(viewer, uuidStr, req.MarkerIDs, req.ExpectedVersion); err != nil {
		response.Error(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
