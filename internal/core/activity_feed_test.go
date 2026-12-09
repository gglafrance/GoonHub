package core

import (
	"testing"
	"time"

	"goonhub/internal/data"
)

func feedRow(id, userID uint, kind string, subjectID uint, at time.Time) data.UserActivity {
	row := data.UserActivity{ID: id, UserID: userID, Kind: kind, SubjectID: subjectID, CreatedAt: at}
	if kind == data.ActivitySceneLiked || kind == data.ActivitySceneRated || kind == data.ActivityMarkerCreated {
		scene := subjectID
		if kind == data.ActivityMarkerCreated {
			scene = 900 + subjectID%2
		}
		row.SceneID = &scene
	}
	return row
}

func groupIDs(groups []*activityGroup) [][]uint {
	out := make([][]uint, len(groups))
	for i, g := range groups {
		for _, r := range g.rows {
			out[i] = append(out[i], r.ID)
		}
	}
	return out
}

func TestGroupActivities_MergesSameUserAndKindWithinWindow(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	rows := []data.UserActivity{
		feedRow(10, 1, data.ActivitySceneLiked, 100, t0),
		feedRow(9, 2, data.ActivitySceneRated, 101, t0.Add(-1*time.Minute)),
		feedRow(8, 1, data.ActivitySceneLiked, 102, t0.Add(-2*time.Minute)),
		feedRow(7, 1, data.ActivitySceneLiked, 103, t0.Add(-3*time.Hour)), // outside the 1h window
		feedRow(6, 1, data.ActivitySceneRated, 104, t0.Add(-3*time.Hour)),
	}
	groups, _, stopped := groupActivities(rows, 10, time.Hour)
	if stopped {
		t.Fatal("did not expect a stop")
	}
	got := groupIDs(groups)
	want := [][]uint{{10, 8}, {9}, {7}, {6}}
	if len(got) != len(want) {
		t.Fatalf("groups = %v, want %v", got, want)
	}
	for i := range want {
		if len(got[i]) != len(want[i]) {
			t.Fatalf("groups = %v, want %v", got, want)
		}
		for j := range want[i] {
			if got[i][j] != want[i][j] {
				t.Fatalf("groups = %v, want %v", got, want)
			}
		}
	}
}

func TestGroupActivities_MarkersGroupedPerScene(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	rows := []data.UserActivity{
		feedRow(5, 1, data.ActivityMarkerCreated, 2, t0),                   // scene 900
		feedRow(4, 1, data.ActivityMarkerCreated, 3, t0.Add(-time.Minute)), // scene 901
		feedRow(3, 1, data.ActivityMarkerCreated, 4, t0.Add(-2*time.Minute)),
	}
	groups, _, _ := groupActivities(rows, 10, time.Hour)
	if len(groups) != 2 || len(groups[0].rows) != 2 || len(groups[1].rows) != 1 {
		t.Fatalf("groups = %v", groupIDs(groups))
	}
}

func TestGroupActivities_SubjectShownOnce(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	rows := []data.UserActivity{
		feedRow(3, 1, data.ActivitySceneRated, 100, t0),
		feedRow(2, 1, data.ActivitySceneRated, 100, t0.Add(-20*time.Minute)),
		feedRow(1, 1, data.ActivitySceneRated, 101, t0.Add(-30*time.Minute)),
	}
	groups, _, _ := groupActivities(rows, 10, time.Hour)
	if got := groupIDs(groups); len(got) != 1 || len(got[0]) != 2 || got[0][0] != 3 || got[0][1] != 1 {
		t.Fatalf("groups = %v, want [[3 1]]", got)
	}
}

func TestGroupActivities_FriendshipPairShownOnce(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	rows := []data.UserActivity{
		feedRow(2, 1, data.ActivityFriendship, 2, t0),
		feedRow(1, 2, data.ActivityFriendship, 1, t0),
	}
	groups, last, _ := groupActivities(rows, 10, time.Hour)
	if len(groups) != 1 || groups[0].rows[0].ID != 2 {
		t.Fatalf("groups = %v, want only the first side", groupIDs(groups))
	}
	if last.ID != 1 {
		t.Fatalf("last consumed = %d, want 1 (the skipped side is consumed)", last.ID)
	}
}

func TestGroupActivities_StopsAtLimitWithCursorOnLastConsumedRow(t *testing.T) {
	t0 := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	rows := []data.UserActivity{
		feedRow(6, 1, data.ActivitySceneLiked, 100, t0),
		feedRow(5, 2, data.ActivitySceneLiked, 101, t0.Add(-time.Minute)),
		feedRow(4, 1, data.ActivitySceneLiked, 102, t0.Add(-2*time.Minute)), // joins group of 6
		feedRow(3, 3, data.ActivitySceneLiked, 103, t0.Add(-3*time.Minute)), // third group: stop
		feedRow(2, 1, data.ActivitySceneLiked, 104, t0.Add(-4*time.Minute)),
	}
	groups, last, stopped := groupActivities(rows, 2, time.Hour)
	if !stopped {
		t.Fatal("expected a stop at the limit")
	}
	if len(groups) != 2 {
		t.Fatalf("groups = %v", groupIDs(groups))
	}
	if last.ID != 4 {
		t.Fatalf("last consumed = %d, want 4", last.ID)
	}
}

func TestFeedCursor_RoundTrip(t *testing.T) {
	at := time.Date(2026, 12, 1, 12, 0, 0, 123456789, time.UTC)
	c, err := DecodeFeedCursor(EncodeFeedCursor(data.FeedCursor{CreatedAt: at, ID: 42}))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !c.CreatedAt.Equal(at) || c.ID != 42 {
		t.Fatalf("cursor = %+v", c)
	}
	for _, bad := range []string{"%%%", "bm9wZQ", "YS5i"} {
		if _, err := DecodeFeedCursor(bad); err == nil {
			t.Fatalf("cursor %q should be refused", bad)
		}
	}
}

func TestFeedActorAllowed(t *testing.T) {
	likes, _ := activityKindByName(data.ActivitySceneLiked)
	lobbies, _ := activityKindByName(data.ActivityLobbyOpened)
	tests := []struct {
		name    string
		visible map[string]bool
		spec    ActivityKindSpec
		want    bool
	}{
		{"feed and liked", map[string]bool{PrivacyFeed: true, PrivacyLiked: true}, likes, true},
		{"feed hidden", map[string]bool{PrivacyFeed: false, PrivacyLiked: true}, likes, false},
		{"liked hidden", map[string]bool{PrivacyFeed: true, PrivacyLiked: false}, likes, false},
		{"no item besides feed", map[string]bool{PrivacyFeed: true}, lobbies, true},
	}
	for _, tc := range tests {
		if got := feedActorAllowed(tc.visible, tc.spec); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestListAllowed(t *testing.T) {
	liked := true
	withSize := 100
	viewer := NewUserAccess(2, "user", false, PermScenesView)
	sizeViewer := NewUserAccess(2, "user", false, PermScenesView, PermFilesViewSize)
	friend := Relationship{Friend: true}
	follower := Relationship{Following: true}
	tests := []struct {
		name    string
		viewer  *UserAccess
		rel     Relationship
		visible map[string]bool
		list    data.FeedList
		want    bool
	}{
		{"public list", viewer, follower, map[string]bool{}, data.FeedList{Audience: "public"}, true},
		{"friends list to a follower", viewer, follower, map[string]bool{}, data.FeedList{Audience: "friends"}, false},
		{"friends list to a friend", viewer, friend, map[string]bool{}, data.FeedList{Audience: "friends"}, true},
		{"liked criteria hidden", viewer, friend, map[string]bool{PrivacyLiked: false}, data.FeedList{Audience: "public", Filters: data.Filters{Liked: &liked}}, false},
		{"liked criteria visible", viewer, friend, map[string]bool{PrivacyLiked: true}, data.FeedList{Audience: "public", Filters: data.Filters{Liked: &liked}}, true},
		{"size criteria without files:view_size", viewer, friend, map[string]bool{}, data.FeedList{Audience: "public", Filters: data.Filters{MinSize: &withSize}}, false},
		{"size criteria with files:view_size", sizeViewer, friend, map[string]bool{}, data.FeedList{Audience: "public", Filters: data.Filters{MinSize: &withSize}}, true},
	}
	for _, tc := range tests {
		if got := listAllowed(tc.viewer, tc.rel, tc.visible, tc.list); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestActivityCatalog_ItemsAndKindsAreKnown(t *testing.T) {
	for _, item := range feedPrivacyItems() {
		if _, ok := privacyItemByKey(item); !ok {
			t.Errorf("privacy item %q is not in the catalog", item)
		}
	}
	seen := map[string]bool{}
	for _, spec := range ActivityCatalog {
		if seen[spec.Kind] {
			t.Errorf("kind %q listed twice", spec.Kind)
		}
		seen[spec.Kind] = true
		if spec.Permission != "" {
			found := false
			for _, p := range PermissionCatalog {
				if p.Name == spec.Permission {
					found = true
				}
			}
			if !found {
				t.Errorf("kind %q needs unknown permission %q", spec.Kind, spec.Permission)
			}
		}
	}
}
