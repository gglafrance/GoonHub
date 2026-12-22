package apperrors

import (
	"fmt"
	"net/http"
)

// Errors of the duels and tier lists (docs/DUELS.md, docs/TIER_LISTS.md).

// ErrDuelsDisabled and ErrTierListsDisabled: turned off on the instance (duel_settings).
var (
	ErrDuelsDisabled     = NewForbiddenErrorWithCode("duels are turned off on this instance", "DUELS_DISABLED")
	ErrTierListsDisabled = NewForbiddenErrorWithCode("tier lists are turned off on this instance", "TIER_LISTS_DISABLED")
)

func duelNotFound(resource, message, code string) *NotFoundError {
	return &NotFoundError{baseError: baseError{message: message, code: code, httpStatus: http.StatusNotFound}, Resource: resource}
}

func duelConflict(resource, message, code string) *ConflictError {
	return &ConflictError{baseError: baseError{message: message, code: code, httpStatus: http.StatusConflict}, Resource: resource}
}

func duelInvalid(message, code string) *ValidationError {
	return &ValidationError{baseError: baseError{message: message, code: code, httpStatus: http.StatusBadRequest}}
}

var (
	// ErrDuelSessionNotFound: no such session, or another user's.
	ErrDuelSessionNotFound = duelNotFound("duel_session", "these duels do not exist anymore", "DUEL_SESSION_NOT_FOUND")
	// ErrDuelNothingToUndo: the session has no such answer.
	ErrDuelNothingToUndo = duelNotFound("duel", "nothing to undo", "DUEL_NOTHING_TO_UNDO")
	// ErrPoolSourceNotFound: the playlist, saved search, actor... of a pool does not exist or is
	// not visible to the user (both answer the same).
	ErrPoolSourceNotFound = duelNotFound("pool", "what the items are taken from does not exist or is not shared with you", "POOL_SOURCE_NOT_FOUND")
	// ErrRankedItemNotFound: no such item, or not visible to the user.
	ErrRankedItemNotFound = duelNotFound("item", "item not found", "RANKED_ITEM_NOT_FOUND")
	// ErrTierListNotFound: no such list, or one the user is not in the audience of.
	ErrTierListNotFound = duelNotFound("tier_list", "tier list not found", "TIER_LIST_NOT_FOUND")

	// ErrDuelItemGone: an item of the answer was trashed, deleted or is not shared anymore.
	ErrDuelItemGone = duelConflict("duel", "one of the two items is not available anymore", "DUEL_ITEM_GONE")
	// ErrDuelMatchDecided: the match was answered elsewhere (another tab).
	ErrDuelMatchDecided = duelConflict("duel", "this match was already decided", "DUEL_MATCH_DECIDED")
	// ErrDuelUndoOrder: a tournament is undone from its last match.
	ErrDuelUndoOrder = duelConflict("duel", "only the last match of a tournament can be undone", "DUEL_NOT_LAST")
	// ErrTierListConflict: the list changed since the version the change was made on.
	ErrTierListConflict = duelConflict("tier_list", "the tier list was changed elsewhere meanwhile: reload it and try again", "TIER_LIST_VERSION_CONFLICT")
	// ErrTierListPlanChanged: a refresh would not do what was previewed anymore.
	ErrTierListPlanChanged = duelConflict("tier_list", "the ranking changed since the preview: look at it again", "TIER_LIST_PLAN_CHANGED")

	// ErrTierListsLimit: the user has as many lists as allowed (duel_settings).
	ErrTierListsLimit = duelInvalid("you have reached the maximum number of tier lists: delete one first", "TIER_LIST_LIMIT")
	// ErrTierListNothingPlaced: no item to make a playlist from.
	ErrTierListNothingPlaced = duelInvalid("these tiers have no item", "TIER_LIST_EMPTY_TIERS")

	// ErrTierListShareForbidden and ErrTierListPublishForbidden: tier_lists:share for the
	// friends, mutuals and followers, tier_lists:publish for everyone.
	ErrTierListShareForbidden   = NewForbiddenErrorWithCode("you are not allowed to share tier lists", "TIER_LIST_SHARE_FORBIDDEN")
	ErrTierListPublishForbidden = NewForbiddenErrorWithCode("you are not allowed to make tier lists public", "TIER_LIST_PUBLISH_FORBIDDEN")
)

// ErrDuelPoolTooSmall is returned when the pool has not enough items for the duels asked.
func ErrDuelPoolTooSmall(have, need int) *ValidationError {
	return duelInvalid(fmt.Sprintf("not enough items: %d found, %d needed", have, need), "DUEL_POOL_TOO_SMALL")
}

// ErrTierListFull is returned when the items would be more than a list holds (duel_settings).
func ErrTierListFull(most int) *ValidationError {
	return duelInvalid(fmt.Sprintf("a tier list holds at most %d items", most), "TIER_LIST_FULL")
}
