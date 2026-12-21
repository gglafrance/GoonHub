package handler

import (
	"net/http"
	"strconv"

	"goonhub/internal/api/middleware"
	"goonhub/internal/api/v1/response"
	"goonhub/internal/core"
	"goonhub/internal/data"

	"github.com/gin-gonic/gin"
)

// analysisRuns serves the library run of a fingerprint analysis (docs/TRACKLISTS.md): started,
// paused, resumed and cancelled by an administrator only. The handler of an analysis embeds it.
type analysisRuns struct {
	runner *core.AnalysisRunner
}

// StartRun analyzes the library.
// POST .../run {"scope": "missing"|"all"}
func (h analysisRuns) StartRun(c *gin.Context) {
	var req struct {
		Scope string `json:"scope"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}
	run, err := h.runner.StartRun(req.Scope, middleware.GetAccess(c).UserID)
	sendRun(c, run, err)
}

// PauseRun pauses the library run after the batch in flight.
// POST .../run/pause
func (h analysisRuns) PauseRun(c *gin.Context) {
	run, err := h.runner.PauseRun()
	sendRun(c, run, err)
}

// ResumeRun continues a paused run where it stopped.
// POST .../run/resume
func (h analysisRuns) ResumeRun(c *gin.Context) {
	run, err := h.runner.ResumeRun()
	sendRun(c, run, err)
}

// CancelRun ends the run; what it found stays.
// POST .../run/cancel
func (h analysisRuns) CancelRun(c *gin.Context) {
	run, err := h.runner.CancelRun()
	sendRun(c, run, err)
}

// AnalyzeScene queues one scene.
// POST .../scenes/:id/analyze
func (h analysisRuns) AnalyzeScene(c *gin.Context) {
	id, ok := sceneIDParam(c)
	if !ok {
		return
	}
	if err := h.runner.AnalyzeScene(id); err != nil {
		response.Error(c, err)
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"status": data.AnalysisPending})
}

func sendRun(c *gin.Context, run *data.AnalysisRun, err error) {
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, run)
}

func sceneIDParam(c *gin.Context) (uint, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid scene ID"})
		return 0, false
	}
	return uint(id), true
}
