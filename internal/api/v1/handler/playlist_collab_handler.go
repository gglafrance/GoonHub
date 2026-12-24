package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"goonhub/internal/api/v1/request"
	"goonhub/internal/api/v1/response"
)

// Collaborative playlist routes (docs/COLLABORATIVE_PLAYLISTS.md): collaborators of a
// playlist, invitations, leaving.

// parseCollaboratorID reads the :userId parameter (400 when invalid).
func parseCollaboratorID(c *gin.Context) (uint, bool) {
	id, err := strconv.ParseUint(c.Param("userId"), 10, 64)
	if err != nil || id == 0 {
		response.BadRequest(c, "Invalid user ID")
		return 0, false
	}
	return uint(id), true
}

// ListInvitations lists the viewer's pending invitations.
// GET /playlists/invitations -> {data: [invitation]}
func (h *PlaylistHandler) ListInvitations(c *gin.Context) {
	viewer, ok := h.viewer(c)
	if !ok {
		return
	}
	invitations, err := h.Service.Invitations(viewer)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"data": invitations})
}

// ListCollaborators lists the collaborators of a playlist the viewer sees (pending invitations
// for the owner and the managers) and what the viewer may do.
// GET /playlists/:uuid/collaborators -> {data: [collaborator], access}
func (h *PlaylistHandler) ListCollaborators(c *gin.Context) {
	viewer, ok := h.viewer(c)
	if !ok {
		return
	}
	uuidStr, ok := parsePlaylistUUID(c)
	if !ok {
		return
	}
	collaborators, access, err := h.Service.ListCollaborators(viewer, uuidStr)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"data": collaborators, "access": access})
}

// CollaboratorCandidates lists the users the viewer may pick in the invitation dialog.
// GET /playlists/:uuid/collaborators/candidates?q= -> {data: [candidate]}
func (h *PlaylistHandler) CollaboratorCandidates(c *gin.Context) {
	viewer, ok := h.viewer(c)
	if !ok {
		return
	}
	uuidStr, ok := parsePlaylistUUID(c)
	if !ok {
		return
	}
	candidates, err := h.Service.InviteCandidates(c.Request.Context(), viewer, uuidStr, c.Query("q"))
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"data": candidates})
}

// InviteCollaborator invites a user to collaborate.
// POST /playlists/:uuid/collaborators {user_id, role?} -> 201 collaborator
func (h *PlaylistHandler) InviteCollaborator(c *gin.Context) {
	viewer, ok := h.viewer(c)
	if !ok {
		return
	}
	uuidStr, ok := parsePlaylistUUID(c)
	if !ok {
		return
	}
	var req request.InvitePlaylistCollaboratorRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "user_id is required")
		return
	}
	info, err := h.Service.Invite(c.Request.Context(), viewer, uuidStr, req.UserID, req.Role)
	if err != nil {
		response.Error(c, err)
		return
	}
	c.JSON(http.StatusCreated, info)
}

// SetCollaboratorRole changes the role of a collaborator (owner only).
// PATCH /playlists/:uuid/collaborators/:userId {role} -> collaborator
func (h *PlaylistHandler) SetCollaboratorRole(c *gin.Context) {
	viewer, ok := h.viewer(c)
	if !ok {
		return
	}
	uuidStr, ok := parsePlaylistUUID(c)
	if !ok {
		return
	}
	targetID, ok := parseCollaboratorID(c)
	if !ok {
		return
	}
	var req request.SetPlaylistCollaboratorRoleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "role is required")
		return
	}
	info, err := h.Service.SetCollaboratorRole(viewer, uuidStr, targetID, req.Role)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, info)
}

// RemoveCollaborator removes a collaborator or revokes an invitation.
// DELETE /playlists/:uuid/collaborators/:userId -> 204
func (h *PlaylistHandler) RemoveCollaborator(c *gin.Context) {
	viewer, ok := h.viewer(c)
	if !ok {
		return
	}
	uuidStr, ok := parsePlaylistUUID(c)
	if !ok {
		return
	}
	targetID, ok := parseCollaboratorID(c)
	if !ok {
		return
	}
	if err := h.Service.RemoveCollaborator(viewer, uuidStr, targetID); err != nil {
		response.Error(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// AcceptInvitation accepts the viewer's invitation to collaborate on a playlist.
// POST /playlists/:uuid/invitation/accept -> collaborator
func (h *PlaylistHandler) AcceptInvitation(c *gin.Context) {
	viewer, ok := h.viewer(c)
	if !ok {
		return
	}
	uuidStr, ok := parsePlaylistUUID(c)
	if !ok {
		return
	}
	info, err := h.Service.AcceptInvitation(viewer, uuidStr)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, info)
}

// DeclineInvitation declines the viewer's invitation.
// POST /playlists/:uuid/invitation/decline -> 204
func (h *PlaylistHandler) DeclineInvitation(c *gin.Context) {
	viewer, ok := h.viewer(c)
	if !ok {
		return
	}
	uuidStr, ok := parsePlaylistUUID(c)
	if !ok {
		return
	}
	if err := h.Service.DeclineInvitation(viewer, uuidStr); err != nil {
		response.Error(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// LeavePlaylist stops the viewer's collaboration on a playlist.
// POST /playlists/:uuid/leave -> 204
func (h *PlaylistHandler) LeavePlaylist(c *gin.Context) {
	viewer, ok := h.viewer(c)
	if !ok {
		return
	}
	uuidStr, ok := parsePlaylistUUID(c)
	if !ok {
		return
	}
	if err := h.Service.Leave(viewer, uuidStr); err != nil {
		response.Error(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
