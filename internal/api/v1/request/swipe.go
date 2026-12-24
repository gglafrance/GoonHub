package request

// Swipe Match requests (docs/SWIPE_MATCH.md).

// SwipeVoteRequest is PUT /swipe/sessions/:id/votes/:sceneId.
type SwipeVoteRequest struct {
	Vote string `json:"vote"` // no, yes, super
}

// SwipeUndoRequest is POST /swipe/sessions/:id/undo: the scene of the vote to take back.
type SwipeUndoRequest struct {
	SceneID uint `json:"scene_id"`
}

// SwipeExtendRequest is POST /swipe/sessions/:id/extend (0: the default deck size).
type SwipeExtendRequest struct {
	Count int `json:"count"`
}

// SwipeInviteRequest is POST /swipe/sessions/:id/participants. SendMessage also sends a direct
// message (nil: yes).
type SwipeInviteRequest struct {
	UserIDs     []uint `json:"user_ids"`
	SendMessage *bool  `json:"send_message"`
}
