package handler

import (
	"errors"
	"io"
	"net/http"
	"strings"

	"goonhub/internal/api/middleware"
	"goonhub/internal/api/v1/response"
	"goonhub/internal/apperrors"
	"goonhub/internal/core"

	"github.com/gin-gonic/gin"
)

// torrentInspectMaxBody bounds the multipart body of an inspect.
const torrentInspectMaxBody = 96 << 20

// AddOptions answers what the Add dialog offers (storage paths, categories, start modes).
func (h *TorrentHandler) AddOptions(c *gin.Context) {
	out, err := h.AddService.Options(c.Request.Context(), middleware.GetAccess(c))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, out)
}

// Inspect parses uploaded .torrent files (multipart "files") and magnet links ("magnets",
// repeated or one per line).
func (h *TorrentHandler) Inspect(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, torrentInspectMaxBody)
	form, err := c.MultipartForm()
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			response.Error(c, apperrors.NewValidationError("the upload is too big"))
			return
		}
		response.Error(c, apperrors.NewValidationError("expected a multipart form with files and/or magnets"))
		return
	}
	var uploads []core.TorrentUpload
	for _, fh := range form.File["files"] {
		if fh.Size > core.TorrentMaxFileBytes {
			uploads = append(uploads, core.TorrentUpload{Filename: fh.Filename, Data: make([]byte, core.TorrentMaxFileBytes+1)})
			continue
		}
		f, err := fh.Open()
		if err != nil {
			response.Error(c, apperrors.NewValidationError("failed to read an uploaded file"))
			return
		}
		data, err := io.ReadAll(io.LimitReader(f, core.TorrentMaxFileBytes+1))
		_ = f.Close()
		if err != nil {
			response.Error(c, apperrors.NewValidationError("failed to read an uploaded file"))
			return
		}
		uploads = append(uploads, core.TorrentUpload{Filename: fh.Filename, Data: data})
	}
	var magnets []string
	for _, v := range form.Value["magnets"] {
		for _, line := range strings.Split(v, "\n") {
			if line = strings.TrimSpace(line); line != "" {
				magnets = append(magnets, line)
			}
		}
	}
	items, err := h.AddService.Inspect(c.Request.Context(), middleware.GetAccess(c), uploads, magnets)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"items": items})
}

// Add adds inspected torrents and magnet links: {items: [...]}; one result per item.
func (h *TorrentHandler) Add(c *gin.Context) {
	var req struct {
		Items []core.TorrentAddItem `json:"items"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperrors.NewValidationError("invalid request body"))
		return
	}
	results, err := h.AddService.Add(c.Request.Context(), middleware.GetAccess(c), req.Items)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"results": results})
}
