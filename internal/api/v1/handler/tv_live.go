package handler

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"goonhub/internal/api/v1/request"
	"goonhub/internal/api/v1/response"
	"goonhub/internal/apperrors"
	"goonhub/internal/core"
)

// Live side of the TV channels: chat and reactions (docs/TV_CHANNELS.md).

// tvMessage reads the viewer, the channel and the message of a request.
func tvMessage(c *gin.Context) (*core.UserAccess, uint, int64, bool) {
	viewer, id, ok := tvTarget(c)
	if !ok {
		return nil, 0, 0, false
	}
	message, err := strconv.ParseInt(c.Param("messageId"), 10, 64)
	if err != nil || message <= 0 {
		response.Error(c, apperrors.ErrMessageNotFound())
		return nil, 0, 0, false
	}
	return viewer, id, message, true
}

// Chat is GET /tv/channels/:id/chat: {messages, rev}, the last messages, oldest first.
func (h *TVHandler) Chat(c *gin.Context) {
	viewer, id, ok := tvTarget(c)
	if !ok {
		return
	}
	messages, rev, err := h.Service.Chat(viewer, id)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"messages": messages, "rev": rev})
}

// SendChat is POST /tv/channels/:id/chat {text}: 201, the message.
func (h *TVHandler) SendChat(c *gin.Context) {
	viewer, id, ok := tvTarget(c)
	if !ok {
		return
	}
	var req request.TVChatRequest
	if !tvBind(c, &req) {
		return
	}
	message, err := h.Service.SendChat(c.Request.Context(), viewer, id, req.Text)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Created(c, message)
}

// DeleteOwnChat is DELETE /tv/channels/:id/chat/:messageId: the viewer's own message.
func (h *TVHandler) DeleteOwnChat(c *gin.Context) { h.deleteChat(c, false) }

// ModerateChat is DELETE /admin/tv/channels/:id/chat/:messageId: anyone's message, on a channel
// the moderator may watch.
func (h *TVHandler) ModerateChat(c *gin.Context) { h.deleteChat(c, true) }

func (h *TVHandler) deleteChat(c *gin.Context, moderate bool) {
	viewer, id, message, ok := tvMessage(c)
	if !ok {
		return
	}
	if err := h.Service.DeleteChat(viewer, id, message, moderate); err != nil {
		response.Error(c, err)
		return
	}
	response.NoContent(c)
}

// AddChatReaction is POST /tv/channels/:id/chat/:messageId/reactions {emoji}: the message.
func (h *TVHandler) AddChatReaction(c *gin.Context) { h.chatReaction(c, true) }

// RemoveChatReaction is DELETE /tv/channels/:id/chat/:messageId/reactions {emoji}: the message.
func (h *TVHandler) RemoveChatReaction(c *gin.Context) { h.chatReaction(c, false) }

func (h *TVHandler) chatReaction(c *gin.Context, add bool) {
	viewer, id, message, ok := tvMessage(c)
	if !ok {
		return
	}
	var req request.TVReactionRequest
	if !tvBind(c, &req) {
		return
	}
	out, err := h.Service.ReactToChat(c.Request.Context(), viewer, id, message, req.Emoji, add)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, out)
}

// React is POST /tv/channels/:id/reactions {emoji}: floats over the video of everyone.
func (h *TVHandler) React(c *gin.Context) {
	viewer, id, ok := tvTarget(c)
	if !ok {
		return
	}
	var req request.TVReactionRequest
	if !tvBind(c, &req) {
		return
	}
	if err := h.Service.React(viewer, id, req.Emoji); err != nil {
		response.Error(c, err)
		return
	}
	response.NoContent(c)
}
