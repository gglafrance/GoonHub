package handler

import (
	"goonhub/internal/api/v1/request"
	"goonhub/internal/api/v1/response"
	"goonhub/internal/core"
	"goonhub/internal/data"

	"github.com/gin-gonic/gin"
)

// The profile editor routes (docs/PROFILES.md, "Editor"): the atomic save of the draft, the
// preview of the profile as an audience sees it, and the live previews of draft blocks. All of
// them act on the signed-in user's own profile; the service checks the permissions of each
// change.

// SaveMyEditor is PUT /profiles/me/editor: the changes of the editor's draft, validated then
// saved in one transaction; answers the edit state.
func (h *ProfileHandler) SaveMyEditor(c *gin.Context) {
	owner, ok := h.viewer(c)
	if !ok {
		return
	}
	var req request.SaveProfileEditorRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request body")
		return
	}
	in := core.ProfileEditorInput{
		DisplayName:       req.DisplayName,
		Bio:               req.Bio,
		ResetTabs:         req.ResetTabs,
		Privacy:           req.Privacy,
		FavoriteSceneIDs:  req.FavoriteSceneIDs,
		FavoriteMarkerIDs: req.FavoriteMarkerIDs,
		RemoveAvatar:      req.RemoveAvatar,
	}
	if req.Tabs != nil && !req.ResetTabs {
		in.Tabs = data.ProfileTabs(req.Tabs)
	}
	if req.Banner != nil {
		if req.Banner.Type != data.ProfileBannerNone && req.Banner.Type != data.ProfileBannerScene {
			response.BadRequest(c, `banner.type must be "none" or "scene" (uploads use POST /profiles/me/banner)`)
			return
		}
		in.BannerType, in.BannerSceneID = req.Banner.Type, req.Banner.SceneID
	}
	if err := h.profiles.SaveEditor(c.Request.Context(), owner, in); err != nil {
		response.Error(c, err)
		return
	}
	h.GetMyProfile(c)
}

// PreviewMyProfile is POST /profiles/me/preview {tab, view_as, tabs?, privacy?}: the signed-in
// user's profile as an audience sees it, with the unsaved tabs and privacy choices of the
// editor's draft (same answer as GET /profiles/users/:username).
func (h *ProfileHandler) PreviewMyProfile(c *gin.Context) {
	owner, ok := h.viewer(c)
	if !ok {
		return
	}
	var req request.PreviewProfileRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "invalid request body")
		return
	}
	viewAs, err := core.ParseProfileViewAs(req.ViewAs)
	if err != nil {
		response.Error(c, err)
		return
	}
	if viewAs == "" {
		viewAs = core.ProfileViewAsSelf
	}
	opts := core.ProfileGetOptions{Tab: req.Tab, ViewAs: viewAs, Draft: &core.ProfileDraft{Privacy: req.Privacy}}
	if req.Tabs != nil {
		opts.Draft.Tabs = data.ProfileTabs(req.Tabs)
	}
	view, err := h.profiles.Preview(c.Request.Context(), owner, opts)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, response.NewProfileResponse(view, fileVisibility(c)))
}

// PreviewMyBlocks is POST /profiles/me/blocks/preview {blocks}: the data of draft blocks as
// their owner sees them, hidden ones included ({blocks}, in the same order).
func (h *ProfileHandler) PreviewMyBlocks(c *gin.Context) {
	owner, ok := h.viewer(c)
	if !ok {
		return
	}
	var req request.PreviewProfileBlocksRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Blocks == nil {
		response.BadRequest(c, "blocks is required")
		return
	}
	blocks, err := h.profiles.PreviewBlocks(c.Request.Context(), owner, req.Blocks)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.OK(c, gin.H{"blocks": response.NewProfileBlocksResponse(blocks, fileVisibility(c))})
}
