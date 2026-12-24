package apperrors

import "net/http"

// Swipe Match errors (docs/SWIPE_MATCH.md). None of them ever tells how somebody else voted.

func swipeForbidden(code, message string) *ForbiddenError {
	return &ForbiddenError{baseError: baseError{message: message, code: code, httpStatus: http.StatusForbidden}}
}

func swipeNotFound(code, resource, message string) *NotFoundError {
	return &NotFoundError{baseError: baseError{message: message, code: code, httpStatus: http.StatusNotFound}, Resource: resource}
}

func swipeConflict(code, resource, message string) *ConflictError {
	return &ConflictError{baseError: baseError{message: message, code: code, httpStatus: http.StatusConflict}, Resource: resource}
}

func swipeInvalid(code, field, message string) *ValidationError {
	return &ValidationError{baseError: baseError{message: message, code: code, httpStatus: http.StatusBadRequest}, Field: field}
}

var (
	// ErrSwipeDisabled: Swipe Match is off in the instance settings.
	ErrSwipeDisabled = swipeForbidden("SWIPE_DISABLED", "Swipe Match is turned off on this server")
	// ErrSwipeSessionNotFound: unknown session, or one the user is not a member of (same answer).
	ErrSwipeSessionNotFound = swipeNotFound("SWIPE_SESSION_NOT_FOUND", "swipe session", "session not found")
	// ErrSwipeOver: the session ended or expired.
	ErrSwipeOver = swipeConflict("SWIPE_OVER", "swipe session", "this session is over")
	// ErrSwipeNotJoined: the user is invited but has not joined yet.
	ErrSwipeNotJoined = swipeForbidden("SWIPE_NOT_JOINED", "join the session first")
	// ErrSwipeCreatorOnly: only the creator of the session does this.
	ErrSwipeCreatorOnly = swipeForbidden("SWIPE_CREATOR_ONLY", "only the creator of the session can do this")
	// ErrSwipeCreatorStays: the creator ends or deletes the session rather than leaving it.
	ErrSwipeCreatorStays = swipeInvalid("SWIPE_CREATOR_STAYS", "", "you created this session: end it or delete it instead")
	// ErrSwipeActiveLimit: too many running sessions of the same creator.
	ErrSwipeActiveLimit = swipeInvalid("SWIPE_ACTIVE_LIMIT", "", "you have too many running sessions: end one first")
	// ErrSwipeParticipantsFull: more people than the instance allows.
	ErrSwipeParticipantsFull = swipeInvalid("SWIPE_PARTICIPANTS_FULL", "participant_ids", "too many people in this session")
	// ErrSwipeAlreadyMember: the user is already in the session.
	ErrSwipeAlreadyMember = swipeConflict("SWIPE_ALREADY_MEMBER", "swipe session", "this user is already in the session")
	// ErrSwipeEmptyDeck: the source gives no scene.
	ErrSwipeEmptyDeck = swipeInvalid("SWIPE_EMPTY_DECK", "source", "no video matches these choices: try another source or other durations")
	// ErrSwipeNoMoreCards: nothing left to add to the deck.
	ErrSwipeNoMoreCards = swipeInvalid("SWIPE_NO_MORE_CARDS", "", "there are no more videos to add from this source")
	// ErrSwipeDeckFull: the deck has the most cards the instance allows.
	ErrSwipeDeckFull = swipeInvalid("SWIPE_DECK_FULL", "", "this deck has the maximum number of cards")
	// ErrSwipeCardNotFound: the scene is not in the deck.
	ErrSwipeCardNotFound = swipeNotFound("SWIPE_CARD_NOT_FOUND", "card", "this video is not in the deck")
	// ErrSwipeSceneGone: the scene was deleted since the deck was made.
	ErrSwipeSceneGone = swipeNotFound("SWIPE_SCENE_GONE", "scene", "this video is no longer available")
	// ErrSwipeAlreadyVoted: the user voted something else on the card.
	ErrSwipeAlreadyVoted = swipeConflict("SWIPE_ALREADY_VOTED", "vote", "you already voted on this video: undo your vote first")
	// ErrSwipeNotLastVote: only the last vote can be undone.
	ErrSwipeNotLastVote = swipeConflict("SWIPE_NOT_LAST_VOTE", "vote", "only your last vote can be undone")
	// ErrSwipeMatchFinal: the votes on a match stay.
	ErrSwipeMatchFinal = swipeConflict("SWIPE_MATCH_FINAL", "vote", "this video is a match: it stays")
	// ErrSwipeNoMatches: nothing to watch.
	ErrSwipeNoMatches = swipeInvalid("SWIPE_NO_MATCHES", "scene_ids", "there is no match to watch yet")
	// ErrSwipeTogetherUnavailable: Goon2gether is off.
	ErrSwipeTogetherUnavailable = swipeForbidden("SWIPE_TOGETHER_UNAVAILABLE", "Goon2gether is not available")
	// ErrSwipeNoRoom: no room was opened, or it is closed.
	ErrSwipeNoRoom = swipeNotFound("SWIPE_NO_ROOM", "lobby", "the room is closed")
)

// ErrSwipeInvite is why a user cannot be invited: reason is not_friend, privacy or permission.
func ErrSwipeInvite(username, reason string) error {
	switch reason {
	case "not_friend":
		return swipeForbidden("SWIPE_INVITE_FRIENDS_ONLY", "you can only invite your friends ("+username+" is not one)")
	case "permission":
		return swipeForbidden("SWIPE_INVITE_CANNOT_USE", username+" cannot use Swipe Match")
	default:
		return swipeForbidden("SWIPE_INVITE_NOT_ALLOWED", username+" does not accept Swipe Match invitations")
	}
}
