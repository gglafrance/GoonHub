package handler

import (
	"encoding/json"
	"fmt"
	"goonhub/internal/api/middleware"
	"goonhub/internal/apperrors"
	"goonhub/internal/core"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type SSEHandler struct {
	eventBus         *core.EventBus
	authService      *core.AuthService
	jobStatusService *core.JobStatusService
	access           middleware.AccessResolver
	presence         PresenceTracker
	sessions         SessionWatcher
	logger           *zap.Logger
	// statusTicks gives every open stream the job status tick (one ticker, one computation
	// per tick for all the streams)
	statusTicks *jobStatusBroadcaster
}

// PresenceTracker is told when a live stream of a user opens and closes (core.PresenceService:
// a user is online while they have one, docs/PRESENCE.md).
type PresenceTracker interface {
	Connect(userID uint)
	Disconnect(userID uint)
}

// SetPresence sets the presence tracker of the streams (nil: none).
func (h *SSEHandler) SetPresence(p PresenceTracker) {
	h.presence = p
}

// SessionWatcher tells when a session is revoked (core.SessionService.Watch): its live
// connections (SSE streams, Goon2gether WebSockets) are closed then (docs/SESSIONS.md).
type SessionWatcher interface {
	Watch(sessionID string) (<-chan struct{}, func())
}

// SetSessions sets the session watcher of the streams (nil: none).
func (h *SSEHandler) SetSessions(w SessionWatcher) {
	h.sessions = w
}

func NewSSEHandler(eventBus *core.EventBus, authService *core.AuthService, jobStatusService *core.JobStatusService, access middleware.AccessResolver, logger *zap.Logger) *SSEHandler {
	h := &SSEHandler{
		eventBus:         eventBus,
		authService:      authService,
		jobStatusService: jobStatusService,
		access:           access,
		logger:           logger.With(zap.String("handler", "sse")),
	}
	h.statusTicks = newJobStatusBroadcaster(jobStatusInterval, h.jobStatusPayload)
	return h
}

// currentAccess resolves the live access of the connected user. gone is true when the user
// no longer exists (the stream is closed then); access is nil on other errors.
func (h *SSEHandler) currentAccess(userID uint) (access *core.UserAccess, gone bool) {
	if h.access == nil {
		return nil, false
	}
	access, err := h.access.ResolveUser(userID)
	if err != nil {
		return nil, apperrors.IsNotFound(err)
	}
	return access, false
}

// jobStatusPayload computes the current job status and marshals it (nil on a marshal error).
func (h *SSEHandler) jobStatusPayload() []byte {
	statusData, err := json.Marshal(h.jobStatusService.GetJobStatus())
	if err != nil {
		return nil
	}
	return statusData
}

// writeJobStatus writes a job status payload as an SSE event.
func (h *SSEHandler) writeJobStatus(c *gin.Context, statusData []byte) error {
	if statusData == nil {
		return nil // Marshal error, not a connection issue
	}
	_, writeErr := fmt.Fprintf(c.Writer, "event: jobs:status\ndata: %s\n\n", statusData)
	if writeErr != nil {
		return writeErr
	}
	c.Writer.Flush()
	return nil
}

func (h *SSEHandler) Stream(c *gin.Context) {
	// Get token from HTTP-only cookie only (query parameter auth removed for security)
	// Query params are logged in server access logs, browser history, and HTTP referrers
	token, err := c.Cookie(AuthCookieName)
	if err != nil || token == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
		return
	}

	payload, err := h.authService.ValidateRequest(c.Request.Context(), token, h.authService.Client(c.ClientIP(), c.Request.Header))
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid token"})
		return
	}
	if h.access != nil {
		if _, err := h.access.ResolveUser(payload.UserID); err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid token"})
			return
		}
	}

	c.Writer.Header().Set("Content-Type", "text/event-stream")
	c.Writer.Header().Set("Cache-Control", "no-cache")
	c.Writer.Header().Set("Connection", "keep-alive")
	c.Writer.Header().Set("X-Accel-Buffering", "no")
	c.Writer.WriteHeader(http.StatusOK)

	// Send initial comment to establish connection
	fmt.Fprintf(c.Writer, ": connected\n\n")
	c.Writer.Flush()

	// Send initial job status immediately after connection (permissions are resolved again
	// for every event: a change applies without reconnecting)
	if access, _ := h.currentAccess(payload.UserID); h.jobStatusService != nil && access.Has(core.PermJobsViewStatus) {
		h.writeJobStatus(c, h.jobStatusPayload())
	}

	// the stream belongs to the user: it also receives the events targeted at them
	subscriberID, eventCh := h.eventBus.SubscribeUser(payload.UserID)
	defer h.eventBus.Unsubscribe(subscriberID)

	// an open stream makes the user online (a grace period follows its end)
	if h.presence != nil {
		h.presence.Connect(payload.UserID)
		defer h.presence.Disconnect(payload.UserID)
	}

	h.logger.Debug("SSE client connected", zap.String("subscriber_id", subscriberID))

	pingTicker := time.NewTicker(30 * time.Second)
	defer pingTicker.Stop()

	statusTicks := h.statusTicks.Subscribe()
	defer h.statusTicks.Unsubscribe(statusTicks)

	clientGone := c.Request.Context().Done()

	// a revoked session ends its streams
	var sessionRevoked <-chan struct{}
	if h.sessions != nil {
		revoked, release := h.sessions.Watch(payload.SessionID)
		defer release()
		sessionRevoked = revoked
	}

	for {
		select {
		case <-clientGone:
			h.logger.Debug("SSE client disconnected", zap.String("subscriber_id", subscriberID))
			return
		case <-sessionRevoked:
			h.logger.Debug("SSE session revoked, closing the stream", zap.Uint("user_id", payload.UserID))
			return
		case event, ok := <-eventCh:
			if !ok {
				return
			}
			access, gone := h.currentAccess(payload.UserID)
			if gone {
				h.logger.Debug("SSE user deleted, closing the stream", zap.Uint("user_id", payload.UserID))
				return
			}
			event, send := eventForUser(event, access)
			if !send {
				continue
			}
			data, err := json.Marshal(event)
			if err != nil {
				h.logger.Error("Failed to marshal event", zap.Error(err))
				continue
			}
			_, writeErr := fmt.Fprintf(c.Writer, "event: %s\ndata: %s\n\n", event.Type, string(data))
			if writeErr != nil {
				h.logger.Debug("SSE write failed, client likely disconnected",
					zap.String("subscriber_id", subscriberID),
					zap.Error(writeErr),
				)
				return
			}
			c.Writer.Flush()
		case tick := <-statusTicks:
			access, gone := h.currentAccess(payload.UserID)
			if gone {
				h.logger.Debug("SSE user deleted, closing the stream", zap.Uint("user_id", payload.UserID))
				return
			}
			if h.jobStatusService != nil && access.Has(core.PermJobsViewStatus) {
				if writeErr := h.writeJobStatus(c, h.statusTicks.Payload(tick)); writeErr != nil {
					h.logger.Debug("SSE job status write failed, client likely disconnected",
						zap.String("subscriber_id", subscriberID),
						zap.Error(writeErr),
					)
					return
				}
			}
		case <-pingTicker.C:
			_, writeErr := fmt.Fprintf(c.Writer, ": ping\n\n")
			if writeErr != nil {
				h.logger.Debug("SSE ping failed, client likely disconnected",
					zap.String("subscriber_id", subscriberID),
					zap.Error(writeErr),
				)
				return
			}
			c.Writer.Flush()
		}
	}
}
