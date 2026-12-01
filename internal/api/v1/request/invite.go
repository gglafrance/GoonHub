package request

// InvitePermissionRequest is a permission override given by an invite.
type InvitePermissionRequest struct {
	Permission string `json:"permission"`
	Effect     string `json:"effect"`
}

// CreateInviteRequest creates an invite (docs/INVITES.md). role "" = default role,
// max_uses null = unlimited, expires_in (seconds) null = never, auto_friend null = true.
type CreateInviteRequest struct {
	Role        string                    `json:"role"`
	Permissions []InvitePermissionRequest `json:"permissions"`
	MaxUses     *int                      `json:"max_uses"`
	ExpiresIn   *int64                    `json:"expires_in"`
	Note        string                    `json:"note"`
	Username    string                    `json:"username"`
	AutoFriend  *bool                     `json:"auto_friend"`
}

// AcceptInviteRequest creates an account through an invite. The username is ignored when the
// invite presets one.
type AcceptInviteRequest struct {
	Username string `json:"username"`
	Password string `json:"password" binding:"required"`
}
