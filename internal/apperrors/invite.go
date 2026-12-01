package apperrors

import (
	"fmt"
	"net/http"
)

// Invite error codes (docs/INVITES.md).
const (
	CodeInvitesDisabled = "INVITES_DISABLED"
	CodeInviteInvalid   = "INVITE_INVALID"
	CodeInviteExpired   = "INVITE_EXPIRED"
	CodeInviteUsedUp    = "INVITE_USED_UP"
	CodeInviteRevoked   = "INVITE_REVOKED"
	CodeUsernameTaken   = "USERNAME_TAKEN"
	CodeTooManyInvites  = "TOO_MANY_INVITES"
)

// InviteError is an error of the invitation links, with its own code and HTTP status.
type InviteError struct {
	baseError
}

func newInviteError(code string, status int, message string) *InviteError {
	return &InviteError{baseError: baseError{message: message, code: code, httpStatus: status}}
}

// ErrInvitesDisabled: invites are turned off by the configuration (invites.enabled).
func ErrInvitesDisabled() *InviteError {
	return newInviteError(CodeInvitesDisabled, http.StatusForbidden, "invitations are disabled on this server")
}

// ErrInviteInvalid: unknown code (404), or an invite that can no longer be used for another
// reason than its state (its role was deleted, its creator may no longer invite: 410).
func ErrInviteInvalid(gone bool) *InviteError {
	status := http.StatusNotFound
	if gone {
		status = http.StatusGone
	}
	return newInviteError(CodeInviteInvalid, status, "this invite link is not valid")
}

// ErrInviteExpired: the invite expired.
func ErrInviteExpired() *InviteError {
	return newInviteError(CodeInviteExpired, http.StatusGone, "this invite link has expired")
}

// ErrInviteUsedUp: every use of the invite was taken.
func ErrInviteUsedUp() *InviteError {
	return newInviteError(CodeInviteUsedUp, http.StatusGone, "this invite link has already been used")
}

// ErrInviteRevoked: the invite was revoked.
func ErrInviteRevoked() *InviteError {
	return newInviteError(CodeInviteRevoked, http.StatusGone, "this invite link was revoked")
}

// ErrUsernameTaken: the chosen username belongs to another account.
func ErrUsernameTaken() *InviteError {
	return newInviteError(CodeUsernameTaken, http.StatusConflict, "this username is not available")
}

// ErrTooManyInvites: the creator reached invites.max_active_per_user.
func ErrTooManyInvites(limit int) *InviteError {
	return newInviteError(CodeTooManyInvites, http.StatusConflict, fmt.Sprintf("you already have %d usable invites, the maximum: revoke or delete one first", limit))
}
