package handler

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const maxEntityImageSize = 10 * 1024 * 1024

var entityImageExtensions = map[string]bool{
	".jpg":  true,
	".jpeg": true,
	".png":  true,
	".webp": true,
	".gif":  true,
}

// saveEntityImage saves the image uploaded in the form field ("image" of an actor, "logo" of a
// studio) into dir under a new name. It answers the error itself and returns false when the
// upload is refused or cannot be saved.
func saveEntityImage(c *gin.Context, field, dir string) (filename string, ok bool) {
	fail := func(status int, message string) (string, bool) {
		c.JSON(status, gin.H{"error": message})
		return "", false
	}

	file, err := c.FormFile(field)
	if err != nil {
		return fail(http.StatusBadRequest, capitalized(field)+" file is required")
	}
	if file.Size > maxEntityImageSize {
		return fail(http.StatusBadRequest, "File size must be less than 10MB")
	}
	ext := strings.ToLower(filepath.Ext(file.Filename))
	if !entityImageExtensions[ext] {
		return fail(http.StatusBadRequest, "Invalid image extension. Allowed: jpg, jpeg, png, webp, gif")
	}

	if err := os.MkdirAll(dir, 0755); err != nil {
		return fail(http.StatusInternalServerError, "Failed to create "+field+" directory")
	}
	src, err := file.Open()
	if err != nil {
		return fail(http.StatusInternalServerError, "Failed to open uploaded file")
	}
	defer src.Close()

	filename = uuid.New().String() + ext
	dst, err := os.Create(filepath.Join(dir, filename))
	if err != nil {
		return fail(http.StatusInternalServerError, "Failed to create destination file")
	}
	defer dst.Close()
	if _, err := io.Copy(dst, src); err != nil {
		return fail(http.StatusInternalServerError, "Failed to save "+field)
	}
	return filename, true
}
