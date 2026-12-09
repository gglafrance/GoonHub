package response

import (
	"time"

	"goonhub/internal/core"
	"goonhub/internal/data"
)

// Friends activity feed (docs/ACTIVITY_FEED.md). The subjects carry what a card needs and
// never file information (no size, path nor technical field).

type FeedSceneResponse struct {
	ID        uint      `json:"id"`
	Title     string    `json:"title"`
	Duration  int       `json:"duration"`
	UpdatedAt time.Time `json:"updated_at"`
}

type FeedMarkerResponse struct {
	ID           uint      `json:"id"`
	SceneID      uint      `json:"scene_id"`
	SceneTitle   string    `json:"scene_title"`
	Timestamp    int       `json:"timestamp"`
	EndTimestamp *int      `json:"end_timestamp"`
	Label        string    `json:"label"`
	Color        string    `json:"color"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type FeedPlaylistResponse struct {
	UUID         string `json:"uuid"`
	Name         string `json:"name"`
	Kind         string `json:"kind"`
	Visibility   string `json:"visibility"`
	ItemCount    int64  `json:"item_count"`
	CoverSceneID *uint  `json:"cover_scene_id"`
}

type FeedLobbyResponse struct {
	UUID string `json:"uuid"`
	Name string `json:"name"`
}

type FeedListResponse struct {
	ID            uint   `json:"id"`
	Title         string `json:"title"`
	OwnerUsername string `json:"owner_username"`
}

type FeedItemResponse struct {
	ActivityID uint                  `json:"activity_id"`
	CreatedAt  time.Time             `json:"created_at"`
	Rating     *float64              `json:"rating,omitempty"`
	Count      int                   `json:"count,omitempty"`
	Added      int                   `json:"added,omitempty"`
	Scene      *FeedSceneResponse    `json:"scene,omitempty"`
	Marker     *FeedMarkerResponse   `json:"marker,omitempty"`
	Playlist   *FeedPlaylistResponse `json:"playlist,omitempty"`
	User       *SocialUserResponse   `json:"user,omitempty"`
	Lobby      *FeedLobbyResponse    `json:"lobby,omitempty"`
	List       *FeedListResponse     `json:"list,omitempty"`
}

type FeedGroupResponse struct {
	ID        string             `json:"id"`
	Kind      string             `json:"kind"`
	Actor     SocialUserResponse `json:"actor"`
	Count     int                `json:"count"`
	CreatedAt time.Time          `json:"created_at"`
	OldestAt  time.Time          `json:"oldest_at"`
	Items     []FeedItemResponse `json:"items"`
}

// FeedPageResponse is a page of the feed: next_cursor is null when there is no more.
type FeedPageResponse struct {
	Items      []FeedGroupResponse `json:"items"`
	NextCursor *string             `json:"next_cursor"`
	HasPeople  bool                `json:"has_people"`
}

func newFeedItemResponse(it core.FeedItem) FeedItemResponse {
	out := FeedItemResponse{ActivityID: it.ActivityID, CreatedAt: it.CreatedAt, Rating: it.Rating, Count: it.Count, Added: it.Added}
	if s := it.Scene; s != nil {
		out.Scene = &FeedSceneResponse{ID: s.ID, Title: s.Title, Duration: s.Duration, UpdatedAt: s.UpdatedAt}
	}
	if m := it.Marker; m != nil {
		out.Marker = &FeedMarkerResponse{ID: m.ID, SceneID: m.SceneID, SceneTitle: m.SceneTitle, Timestamp: m.Timestamp, EndTimestamp: m.EndTimestamp, Label: m.Label, Color: m.Color, UpdatedAt: m.UpdatedAt}
	}
	if p := it.Playlist; p != nil {
		out.Playlist = &FeedPlaylistResponse{UUID: p.UUID, Name: p.Name, Kind: p.Kind, Visibility: p.Visibility, ItemCount: p.ItemCount, CoverSceneID: p.CoverSceneID}
	}
	if u := it.User; u != nil {
		card := NewSocialUserResponse(*u)
		out.User = &card
	}
	if l := it.Lobby; l != nil {
		out.Lobby = &FeedLobbyResponse{UUID: l.UUID, Name: l.Name}
	}
	if l := it.List; l != nil {
		out.List = &FeedListResponse{ID: l.ID, Title: l.Title, OwnerUsername: l.OwnerUsername}
	}
	return out
}

// NewFeedPageResponse converts a feed page.
func NewFeedPageResponse(p *core.FeedPage) FeedPageResponse {
	out := FeedPageResponse{Items: make([]FeedGroupResponse, 0, len(p.Groups)), HasPeople: p.HasPeople}
	if p.NextCursor != "" {
		c := p.NextCursor
		out.NextCursor = &c
	}
	for _, g := range p.Groups {
		items := make([]FeedItemResponse, 0, len(g.Items))
		for _, it := range g.Items {
			items = append(items, newFeedItemResponse(it))
		}
		out.Items = append(out.Items, FeedGroupResponse{
			ID: g.ID, Kind: g.Kind, Actor: NewSocialUserResponse(g.Actor), Count: g.Count,
			CreatedAt: g.CreatedAt, OldestAt: g.OldestAt, Items: items,
		})
	}
	return out
}

// NewFeedPeopleResponse lists the people of the feed (filter by person).
func NewFeedPeopleResponse(users []data.SocialUser) []SocialUserResponse {
	out := make([]SocialUserResponse, 0, len(users))
	for _, u := range users {
		out = append(out, NewSocialUserResponse(u))
	}
	return out
}
