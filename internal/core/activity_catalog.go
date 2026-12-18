package core

import "goonhub/internal/data"

// Friends activity feed (docs/ACTIVITY_FEED.md): what each kind of activity needs to be shown
// to a viewer. Every activity also needs the actor's PrivacyFeed item (the owner always sees
// their own activities).

// EventFeedNew is the personal SSE event telling a user that new activities may be in their
// feed (no data: the client counts again, GET /social/feed/unread).
const EventFeedNew = "feed:new"

// ActivityKindSpec describes a kind of activity.
type ActivityKindSpec struct {
	Kind        string
	SubjectType string
	// Label of the kind in the feed filters
	Label string
	// PrivacyItems of the actor the viewer must pass, besides PrivacyFeed
	PrivacyItems []string
	// Permission the viewer needs ("" = none)
	Permission string
	// SceneKind: the activity shows a scene (scene_id is set)
	SceneKind bool
}

// ActivityCatalog lists the kinds of activities, in the order of the feed filters.
var ActivityCatalog = []ActivityKindSpec{
	{Kind: data.ActivitySceneLiked, SubjectType: data.ActivitySubjectScene, Label: "Likes", PrivacyItems: []string{PrivacyLiked}, Permission: PermScenesView, SceneKind: true},
	{Kind: data.ActivitySceneRated, SubjectType: data.ActivitySubjectScene, Label: "Ratings", PrivacyItems: []string{PrivacyRatings}, Permission: PermScenesView, SceneKind: true},
	{Kind: data.ActivitySceneJizzed, SubjectType: data.ActivitySubjectScene, Label: "Jizz", PrivacyItems: []string{PrivacyJizz}, Permission: PermScenesView, SceneKind: true},
	{Kind: data.ActivityMarkerCreated, SubjectType: data.ActivitySubjectMarker, Label: "Markers", PrivacyItems: []string{PrivacyRecentMarkers}, Permission: PermScenesView, SceneKind: true},
	// Playlists: their own audience decides (checked in SQL, docs/PLAYLISTS.md)
	{Kind: data.ActivityPlaylistPublished, SubjectType: data.ActivitySubjectPlaylist, Label: "Playlists"},
	{Kind: data.ActivityPlaylistUpdated, SubjectType: data.ActivitySubjectPlaylist, Label: "Playlists"},
	// Profile custom lists: the profile, the list's audience and the items of its criteria
	{Kind: data.ActivityListCreated, SubjectType: data.ActivitySubjectList, Label: "Lists", PrivacyItems: []string{PrivacyProfile}, Permission: PermScenesView},
	{Kind: data.ActivityFriendship, SubjectType: data.ActivitySubjectUser, Label: "Friends", PrivacyItems: []string{PrivacyFriendsList}},
	{Kind: data.ActivityFollow, SubjectType: data.ActivitySubjectUser, Label: "Follows", PrivacyItems: []string{PrivacyFollowersList}},
	{Kind: data.ActivityLobbyOpened, SubjectType: data.ActivitySubjectLobby, Label: "Lobbies", Permission: PermTogetherUse},
}

// activityKindByName returns the spec of a kind.
func activityKindByName(kind string) (ActivityKindSpec, bool) {
	for _, spec := range ActivityCatalog {
		if spec.Kind == kind {
			return spec, true
		}
	}
	return ActivityKindSpec{}, false
}

// activityPrivacyItems lists every privacy item the catalog uses, PrivacyFeed first.
func activityPrivacyItems() []string {
	seen := map[string]bool{PrivacyFeed: true}
	out := []string{PrivacyFeed}
	for _, spec := range ActivityCatalog {
		for _, item := range spec.PrivacyItems {
			if !seen[item] {
				seen[item] = true
				out = append(out, item)
			}
		}
	}
	return out
}
