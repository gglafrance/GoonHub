package handler

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"goonhub/internal/api/middleware"
	"goonhub/internal/api/v1/response"
	"goonhub/internal/apperrors"

	"github.com/gin-gonic/gin"
)

// The helpers below read a part of the request, or answer the error themselves and return
// false. Their answers are part of the API: {"error": message} without a code.

// currentUserID returns the signed-in user (401 without one).
func currentUserID(c *gin.Context) (uint, bool) {
	payload, err := middleware.GetUserFromContext(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
		return 0, false
	}
	return payload.UserID, true
}

// pathID returns the ID in the path parameter name (400 with message when it is not a
// number). 0 is accepted: it is then an unknown ID.
func pathID(c *gin.Context, name, message string) (uint, bool) {
	id, err := strconv.ParseUint(c.Param(name), 10, 32)
	if err != nil {
		response.BadRequest(c, message)
		return 0, false
	}
	return uint(id), true
}

// pathSceneID returns the scene of the :id path parameter.
func pathSceneID(c *gin.Context) (uint, bool) { return pathID(c, "id", "Invalid scene ID") }

// userAndScene returns the signed-in user and the scene of the :id path parameter.
func userAndScene(c *gin.Context) (userID, sceneID uint, ok bool) {
	if userID, ok = currentUserID(c); !ok {
		return 0, 0, false
	}
	sceneID, ok = pathSceneID(c)
	return userID, sceneID, ok
}

// pageQuery returns the page and limit query parameters (20 items by default, at most max).
func pageQuery(c *gin.Context, max int) (page, limit int) {
	page, _ = strconv.Atoi(c.DefaultQuery("page", "1"))
	limit, _ = strconv.Atoi(c.DefaultQuery("limit", "20"))
	return clampPagination(page, limit, 20, max)
}

// intQuery returns the query parameter name, or def when it is missing, not a number or
// below min.
func intQuery(c *gin.Context, name string, def, min int) int {
	if v, err := strconv.Atoi(c.Query(name)); err == nil && v >= min {
		return v
	}
	return def
}

// optionalDate parses a date of a create or update request, nil when it is missing or invalid.
func optionalDate(value *string) *time.Time {
	if value == nil {
		return nil
	}
	date, err := time.Parse("2006-01-02", *value)
	if err != nil {
		return nil
	}
	return &date
}

// notFoundOrFailed answers a service error: 404 with notFound, or 500 with failed.
func notFoundOrFailed(c *gin.Context, err error, notFound, failed string) {
	if apperrors.IsNotFound(err) {
		c.JSON(http.StatusNotFound, gin.H{"error": notFound})
		return
	}
	c.JSON(http.StatusInternalServerError, gin.H{"error": failed})
}

// capitalized returns the name of a kind of entity ("actor") as it starts a message.
func capitalized(kind string) string { return strings.ToUpper(kind[:1]) + kind[1:] }
