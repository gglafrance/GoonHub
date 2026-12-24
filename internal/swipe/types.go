package swipe

import (
	"fmt"
	"time"

	"goonhub/internal/core"
	"goonhub/internal/data"
	"goonhub/internal/together"
)

// Actor is the signed-in user of a request.
type Actor = together.Actor

// UserView is a user as shown on a session.
type UserView struct {
	ID            uint   `json:"id"`
	Username      string `json:"username"`
	DisplayName   string `json:"display_name"`
	AvatarVersion int64  `json:"avatar_version"`
}

// ParticipantView is a member of a session. Voted is how many cards they voted on, never which
// ones nor how.
type ParticipantView struct {
	UserView
	Status    string `json:"status"`
	IsCreator bool   `json:"is_creator"`
	Voted     int    `json:"voted"`
}

// SourceView tells where the cards come from. The label (name of a saved search or a playlist)
// and the durations are only given to the creator.
type SourceView struct {
	Kind        string `json:"kind"`
	Label       string `json:"label,omitempty"`
	MinDuration int    `json:"min_duration,omitempty"`
	MaxDuration int    `json:"max_duration,omitempty"`
}

// SessionView is a session as one of its members, or invited users, sees it.
type SessionView struct {
	ID           string            `json:"id"`
	Name         string            `json:"name"`
	Rule         string            `json:"rule"`
	Source       SourceView        `json:"source"`
	Running      bool              `json:"running"`
	EndReason    string            `json:"end_reason,omitempty"`
	CreatedAt    time.Time         `json:"created_at"`
	ExpiresAt    time.Time         `json:"expires_at"`
	EndedAt      *time.Time        `json:"ended_at"`
	IsCreator    bool              `json:"is_creator"`
	Joined       bool              `json:"joined"`
	Creator      UserView          `json:"creator"`
	Participants []ParticipantView `json:"participants"`
	Cards        int               `json:"cards"`
	Voted        int               `json:"voted"`
	// Matches is the number of matches; 0 for who has not joined yet
	Matches int `json:"matches"`
	// Room is the Goon2gether room opened with the matches, nil when there is none (anymore)
	Room *RoomView `json:"room"`
}

// RoomView is the Goon2gether room of a session.
type RoomView struct {
	LobbyID     string `json:"lobby_id"`
	Name        string `json:"name"`
	OnlineCount int    `json:"online_count"`
	IsMember    bool   `json:"is_member"`
	Joinable    bool   `json:"joinable"`
}

// SceneCard is what a card shows: no file information.
type SceneCard struct {
	ID           uint     `json:"id"`
	Title        string   `json:"title"`
	Duration     int      `json:"duration"`
	Width        int      `json:"width"`
	Height       int      `json:"height"`
	ThumbnailURL string   `json:"thumbnail_url,omitempty"`
	PreviewURL   string   `json:"preview_url,omitempty"`
	Studio       string   `json:"studio,omitempty"`
	Actors       []string `json:"actors"`
	Tags         []string `json:"tags"`
}

// LastVote is the last vote of the viewer. Undoable: not on a match (a match stays).
type LastVote struct {
	SceneID  uint   `json:"scene_id"`
	Vote     string `json:"vote"`
	Undoable bool   `json:"undoable"`
}

// DeckView is the next cards of the viewer, in their own order.
type DeckView struct {
	Cards     []SceneCard `json:"cards"`
	Remaining int         `json:"remaining"`
	Voted     int         `json:"voted"`
	Total     int         `json:"total"`
	LastVote  *LastVote   `json:"last_vote"`
}

// MatchView is a match. Super: at least one member super liked it (never who, nor how many).
type MatchView struct {
	Scene     SceneCard `json:"scene"`
	MatchedAt time.Time `json:"matched_at"`
	Super     bool      `json:"super"`
	// MyVote is the viewer's own vote, "" when they did not vote on it
	MyVote string `json:"my_vote"`
}

// VoteView is the answer to a vote. Match is the scene when it is a match the viewer liked.
type VoteView struct {
	Changed bool       `json:"changed"`
	Match   *SceneCard `json:"match"`
	Matches int        `json:"matches"`
	Voted   int        `json:"voted"`
	Total   int        `json:"total"`
}

// UndoView is the answer to an undo: the card comes back (nil when its scene is gone).
type UndoView struct {
	Undone bool       `json:"undone"`
	Card   *SceneCard `json:"card"`
	Voted  int        `json:"voted"`
	Total  int        `json:"total"`
}

// CandidateView is a user of the invitation picker: whether they can be invited, and why not
// (member, not_friend, privacy, permission).
type CandidateView struct {
	UserView
	Friend    bool   `json:"friend"`
	CanInvite bool   `json:"can_invite"`
	Reason    string `json:"reason,omitempty"`
}

// ConfigView is what the creation form needs.
type ConfigView struct {
	Enabled              bool `json:"enabled"`
	MaxParticipants      int  `json:"max_participants"`
	MaxDeckSize          int  `json:"max_deck_size"`
	DefaultDeckSize      int  `json:"default_deck_size"`
	DefaultMinDuration   int  `json:"default_min_duration"`
	SessionLifetimeHours int  `json:"session_lifetime_hours"`
	MaxActiveSessions    int  `json:"max_active_sessions"`
	// Together: a Goon2gether room can be opened with the matches
	Together bool `json:"together"`
}

// SummaryView feeds the navigation badge.
type SummaryView struct {
	Enabled     bool  `json:"enabled"`
	Invitations int64 `json:"invitations"`
}

// SourceInput is the deck source of a creation. Search: the filters, or a saved search of the
// creator. MinDuration nil: the instance default for the library decks, none for a search or a
// playlist.
type SourceInput struct {
	Kind            string        `json:"kind"`
	Filters         *data.Filters `json:"filters"`
	SavedSearchUUID string        `json:"saved_search_uuid"`
	PlaylistUUID    string        `json:"playlist_uuid"`
	MinDuration     *int          `json:"min_duration"`
	MaxDuration     int           `json:"max_duration"`
}

// CreateInput creates a session.
type CreateInput struct {
	Name           string      `json:"name"`
	Rule           string      `json:"rule"`
	ParticipantIDs []uint      `json:"participant_ids"`
	Source         SourceInput `json:"source"`
	// DeckSize 0: the instance default
	DeckSize int `json:"deck_size"`
	// SendMessage also sends the invitation as a direct message (nil: yes)
	SendMessage *bool `json:"send_message"`
}

// RoomInput opens a Goon2gether room with the matches (all, or the given ones), or adds them
// to a room the user is in.
type RoomInput struct {
	SceneIDs []uint `json:"scene_ids"`
	LobbyID  string `json:"lobby_id"`
}

// RoomResult is the room, how many videos were queued, and how many were only suggested (a room
// where the user does not control the queue).
type RoomResult struct {
	LobbyID   string `json:"lobby_id"`
	Queued    int    `json:"queued"`
	Suggested int    `json:"suggested"`
}

var voteNames = map[int]string{data.SwipeVoteNo: "no", data.SwipeVoteYes: "yes", data.SwipeVoteSuper: "super"}

// ParseVote reads a vote sent by a client.
func ParseVote(name string) (int, bool) {
	for v, n := range voteNames {
		if n == name {
			return v, true
		}
	}
	return 0, false
}

const maxCardNames = 20

func firstNames(names []string) []string {
	if names == nil {
		return []string{}
	}
	return names[:min(len(names), maxCardNames)]
}

func toSceneCard(r data.SwipeSceneRow) SceneCard {
	c := SceneCard{
		ID: r.ID, Title: r.Title, Duration: r.Duration, Width: r.Width, Height: r.Height, Studio: r.Studio,
		Actors: firstNames(r.Actors), Tags: firstNames(r.Tags),
	}
	version := r.UpdatedAt.UnixMilli()
	if r.ThumbnailPath != "" {
		c.ThumbnailURL = fmt.Sprintf("/thumbnails/%d?v=%d", r.ID, version)
	}
	if r.PreviewVideoPath != "" {
		c.PreviewURL = fmt.Sprintf("/scene-previews/%d?v=%d", r.ID, version)
	}
	return c
}

func toUserView(u data.SocialUser) UserView {
	return UserView{ID: u.ID, Username: u.Username, DisplayName: u.DisplayName, AvatarVersion: u.AvatarVersion}
}

func memberUser(m data.SwipeMember) UserView {
	return UserView{ID: m.UserID, Username: m.Username, DisplayName: m.DisplayName, AvatarVersion: m.AvatarVersion}
}

func messageActor(a Actor) core.MessageActor {
	return core.MessageActor{ID: a.ID, Username: a.Username, Access: a.Access}
}
