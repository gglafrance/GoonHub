package core

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"goonhub/internal/config"
	"goonhub/internal/data"
	"goonhub/internal/infrastructure/persistence/migrator"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"go.uber.org/zap"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Friends activity feed against PostgreSQL (GOONHUB_TEST_IMPORT_POSTGRES_DSN, a disposable
// database): the privacy matrix (feed audience x relation of the viewer), the per-kind items,
// content visibility (trashed scene, permissions, playlist audience), coalescing, cursor
// pagination, the unread count and the people list.

type feedFixture struct {
	db       *gorm.DB
	svc      *ActivityService
	repo     *data.ActivityRepositoryImpl
	privacy  data.PrivacyRepository
	interact *data.InteractionRepositoryImpl
	prefix   string
}

func newFeedFixture(t *testing.T) *feedFixture {
	t.Helper()
	dsn := os.Getenv("GOONHUB_TEST_IMPORT_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set GOONHUB_TEST_IMPORT_POSTGRES_DSN (disposable database) to run activity feed integration tests")
	}
	if err := migrator.Run(dsn); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := sqlDB.Close(); err != nil {
			t.Errorf("close test connection: %v", err)
		}
	})
	prefix := "feed-" + uuid.NewString()[:8]
	t.Cleanup(func() {
		db.Unscoped().Where("stored_path LIKE ?", "/"+prefix+"/%").Delete(&data.Scene{})
		db.Where("username LIKE ?", prefix+"-%").Delete(&data.User{})
	})
	repo := data.NewActivityRepository(db)
	privacyRepo := data.NewPrivacyRepository(db)
	socialRepo := data.NewSocialRepository(db)
	privacy := NewPrivacyService(privacyRepo, socialRepo, zap.NewNop())
	svc := NewActivityService(repo, privacy, nil, config.SocialConfig{ActivityCoalesceMinutes: 10, ActivityGroupWindowMinutes: 60}, zap.NewNop())
	return &feedFixture{db: db, svc: svc, repo: repo, privacy: privacyRepo, interact: data.NewInteractionRepository(db), prefix: prefix}
}

func (f *feedFixture) user(t *testing.T, name string) *data.User {
	t.Helper()
	u := &data.User{Username: f.prefix + "-" + name, Password: "x", Role: "user"}
	if err := f.db.Create(u).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	return u
}

func (f *feedFixture) scene(t *testing.T, name string) *data.Scene {
	t.Helper()
	s := &data.Scene{Title: name, StoredPath: "/" + f.prefix + "/" + name + ".mp4", Duration: 60, Tags: pq.StringArray{}, Actors: pq.StringArray{}}
	if err := f.db.Create(s).Error; err != nil {
		t.Fatalf("create scene: %v", err)
	}
	return s
}

func (f *feedFixture) follow(t *testing.T, follower, followed uint) {
	t.Helper()
	if err := f.db.Exec("INSERT INTO user_follows (follower_id, followed_id) VALUES (?, ?)", follower, followed).Error; err != nil {
		t.Fatalf("follow: %v", err)
	}
}

func (f *feedFixture) befriend(t *testing.T, a, b uint) {
	t.Helper()
	if a > b {
		a, b = b, a
	}
	if err := f.db.Exec("INSERT INTO user_friendships (user_low_id, user_high_id) VALUES (?, ?)", a, b).Error; err != nil {
		t.Fatalf("befriend: %v", err)
	}
}

func (f *feedFixture) setPrivacy(t *testing.T, userID uint, items map[string]string) {
	t.Helper()
	if err := f.privacy.SaveSettings(context.Background(), userID, items, nil); err != nil {
		t.Fatalf("privacy: %v", err)
	}
}

func feedViewerAccess(id uint, perms ...string) *UserAccess {
	if len(perms) == 0 {
		perms = []string{PermScenesView, PermPlaylistsPublic, PermFeedView, PermTogetherUse}
	}
	return NewUserAccess(id, "user", false, perms...)
}

// feedKinds returns "kind:subject" of every item of the viewer's first page.
func feedKinds(t *testing.T, svc *ActivityService, viewer *UserAccess, p FeedParams) map[string]bool {
	t.Helper()
	page, err := svc.Feed(context.Background(), viewer, p)
	if err != nil {
		t.Fatalf("feed: %v", err)
	}
	out := map[string]bool{}
	for _, g := range page.Groups {
		for _, it := range g.Items {
			id := uint(0)
			switch {
			case it.Scene != nil:
				id = it.Scene.ID
			case it.Playlist != nil:
				id = it.Playlist.ID
			case it.User != nil:
				id = it.User.ID
			case it.Marker != nil:
				id = it.Marker.ID
			}
			out[fmt.Sprintf("%s:%d:%d", g.Kind, g.Actor.ID, id)] = true
		}
	}
	return out
}

func TestActivityFeed_PrivacyMatrix(t *testing.T) {
	f := newFeedFixture(t)
	actor := f.user(t, "actor")
	friend := f.user(t, "friend")     // friend, no follow
	mutual := f.user(t, "mutual")     // follows the actor and is followed back
	follower := f.user(t, "follower") // follows the actor
	f.befriend(t, actor.ID, friend.ID)
	f.follow(t, mutual.ID, actor.ID)
	f.follow(t, actor.ID, mutual.ID)
	f.follow(t, follower.ID, actor.ID)

	s1 := f.scene(t, "liked")
	if err := f.interact.SetLike(actor.ID, s1.ID); err != nil {
		t.Fatal(err)
	}
	f.svc.SceneLiked(actor.ID, s1.ID)
	likeKey := fmt.Sprintf("%s:%d:%d", data.ActivitySceneLiked, actor.ID, s1.ID)

	viewers := map[string]*data.User{"friend": friend, "mutual": mutual, "follower": follower}
	want := map[Audience]map[string]bool{
		AudiencePublic:    {"friend": true, "mutual": true, "follower": true},
		AudienceFollowers: {"friend": true, "mutual": true, "follower": true},
		AudienceMutuals:   {"friend": true, "mutual": true, "follower": false},
		AudienceFriends:   {"friend": true, "mutual": false, "follower": false},
		AudiencePrivate:   {"friend": false, "mutual": false, "follower": false},
	}
	for _, aud := range []Audience{AudiencePublic, AudienceFollowers, AudienceMutuals, AudienceFriends, AudiencePrivate} {
		// The feed item decides; the liked item is public
		f.setPrivacy(t, actor.ID, map[string]string{PrivacyFeed: string(aud), PrivacyLiked: "public"})
		for name, v := range viewers {
			got := feedKinds(t, f.svc, feedViewerAccess(v.ID), FeedParams{})[likeKey]
			if got != want[aud][name] {
				t.Errorf("feed %s, viewer %s: like shown = %v, want %v", aud, name, got, want[aud][name])
			}
		}
		// The kind's item decides too: feed public, liked with this audience
		f.setPrivacy(t, actor.ID, map[string]string{PrivacyFeed: "public", PrivacyLiked: string(aud)})
		for name, v := range viewers {
			got := feedKinds(t, f.svc, feedViewerAccess(v.ID), FeedParams{})[likeKey]
			if got != want[aud][name] {
				t.Errorf("liked %s, viewer %s: like shown = %v, want %v", aud, name, got, want[aud][name])
			}
		}
	}

	// The owner always sees their own activity (include_own), whatever the audience
	f.setPrivacy(t, actor.ID, map[string]string{PrivacyFeed: "private", PrivacyLiked: "private"})
	if !feedKinds(t, f.svc, feedViewerAccess(actor.ID), FeedParams{IncludeOwn: true})[likeKey] {
		t.Error("the owner does not see their own like")
	}
	if feedKinds(t, f.svc, feedViewerAccess(actor.ID), FeedParams{})[likeKey] {
		t.Error("own activity shown without include_own")
	}

	// A stranger (no relation) never gets the actor, even public
	stranger := f.user(t, "stranger")
	f.setPrivacy(t, actor.ID, map[string]string{PrivacyFeed: "public", PrivacyLiked: "public"})
	if feedKinds(t, f.svc, feedViewerAccess(stranger.ID), FeedParams{})[likeKey] {
		t.Error("a stranger sees the activity of someone they do not follow")
	}
	// Default audience (friends, no row): friend yes, follower no
	f.setPrivacy(t, actor.ID, map[string]string{})
	if err := f.privacy.SaveSettings(context.Background(), actor.ID, nil, []string{PrivacyFeed, PrivacyLiked}); err != nil {
		t.Fatal(err)
	}
	if !feedKinds(t, f.svc, feedViewerAccess(friend.ID), FeedParams{})[likeKey] {
		t.Error("default audience: the friend does not see the like")
	}
	if feedKinds(t, f.svc, feedViewerAccess(follower.ID), FeedParams{})[likeKey] {
		t.Error("default audience: a follower sees the like")
	}
}

func TestActivityFeed_ContentVisibilityAndCoalescing(t *testing.T) {
	f := newFeedFixture(t)
	ctx := context.Background()
	actor := f.user(t, "actor")
	friend := f.user(t, "friend")
	follower := f.user(t, "follower")
	f.befriend(t, actor.ID, friend.ID)
	f.follow(t, follower.ID, actor.ID)
	f.setPrivacy(t, actor.ID, map[string]string{PrivacyFeed: "public", PrivacyRatings: "public", PrivacyJizz: "friends"})

	live, trashed := f.scene(t, "live"), f.scene(t, "trashed")
	for _, s := range []*data.Scene{live, trashed} {
		if err := f.interact.UpsertRating(actor.ID, s.ID, 4); err != nil {
			t.Fatal(err)
		}
	}
	// Rated several times in the window: one activity with the last value
	f.svc.SceneRated(actor.ID, live.ID, 2)
	f.svc.SceneRated(actor.ID, live.ID, 4.5)
	f.svc.SceneRated(actor.ID, trashed.ID, 4)
	var n int64
	f.db.Model(&data.UserActivity{}).Where("user_id = ? AND kind = ? AND subject_id = ?", actor.ID, data.ActivitySceneRated, live.ID).Count(&n)
	if n != 1 {
		t.Fatalf("rating activities = %d, want 1 (coalesced)", n)
	}
	// O three times: one activity counting 3
	for i := 0; i < 3; i++ {
		f.svc.SceneJizzed(actor.ID, live.ID)
	}
	var jizz data.UserActivity
	if err := f.db.Where("user_id = ? AND kind = ?", actor.ID, data.ActivitySceneJizzed).Take(&jizz).Error; err != nil {
		t.Fatal(err)
	}
	if jizz.Payload.Count != 3 {
		t.Fatalf("jizz count = %d, want 3", jizz.Payload.Count)
	}
	// Like then unlike within the window: nothing left
	f.svc.SceneLiked(actor.ID, live.ID)
	f.svc.SceneUnliked(actor.ID, live.ID)
	f.db.Model(&data.UserActivity{}).Where("user_id = ? AND kind = ?", actor.ID, data.ActivitySceneLiked).Count(&n)
	if n != 0 {
		t.Fatalf("like activities after unlike = %d, want 0", n)
	}

	now := time.Now()
	if err := f.db.Model(&data.Scene{}).Where("id = ?", trashed.ID).Update("trashed_at", now).Error; err != nil {
		t.Fatal(err)
	}
	ratedLive := fmt.Sprintf("%s:%d:%d", data.ActivitySceneRated, actor.ID, live.ID)
	ratedTrashed := fmt.Sprintf("%s:%d:%d", data.ActivitySceneRated, actor.ID, trashed.ID)
	jizzLive := fmt.Sprintf("%s:%d:%d", data.ActivitySceneJizzed, actor.ID, live.ID)

	got := feedKinds(t, f.svc, feedViewerAccess(follower.ID), FeedParams{})
	if !got[ratedLive] || got[ratedTrashed] {
		t.Errorf("follower feed = %v: want the live rating only", got)
	}
	if got[jizzLive] {
		t.Error("jizz (friends) shown to a follower")
	}
	if !feedKinds(t, f.svc, feedViewerAccess(friend.ID), FeedParams{})[jizzLive] {
		t.Error("jizz (friends) not shown to a friend")
	}
	// The rating value is the last one
	page, err := f.svc.Feed(ctx, feedViewerAccess(follower.ID), FeedParams{Kinds: []string{data.ActivitySceneRated}})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Groups) != 1 || page.Groups[0].Items[0].Rating == nil || *page.Groups[0].Items[0].Rating != 4.5 {
		t.Fatalf("rating page = %+v", page.Groups)
	}
	// Without scenes:view: no scene activity at all
	if got := feedKinds(t, f.svc, feedViewerAccess(follower.ID, PermFeedView), FeedParams{}); len(got) != 0 {
		t.Errorf("feed without scenes:view = %v, want empty", got)
	}
	// A rating removed later (after the window) hides its activity
	if err := f.interact.DeleteRating(actor.ID, live.ID); err != nil {
		t.Fatal(err)
	}
	if feedKinds(t, f.svc, feedViewerAccess(follower.ID), FeedParams{})[ratedLive] {
		t.Error("rating shown after it was removed")
	}

	// Playlist shared with friends: the friend sees it, the follower does not
	p := &data.Playlist{UserID: actor.ID, Name: "Friends mix", Visibility: data.PlaylistVisibilityFriends, Kind: data.PlaylistKindScenes}
	if err := f.db.Create(p).Error; err != nil {
		t.Fatal(err)
	}
	f.svc.PlaylistVisibilityChanged(actor.ID, p, "")
	pubKey := fmt.Sprintf("%s:%d:%d", data.ActivityPlaylistPublished, actor.ID, p.ID)
	if !feedKinds(t, f.svc, feedViewerAccess(friend.ID), FeedParams{})[pubKey] {
		t.Error("friends playlist not shown to a friend")
	}
	if feedKinds(t, f.svc, feedViewerAccess(follower.ID), FeedParams{})[pubKey] {
		t.Error("friends playlist shown to a follower")
	}
	// Without playlists:view_public: not shown either
	if feedKinds(t, f.svc, feedViewerAccess(friend.ID, PermScenesView, PermFeedView), FeedParams{})[pubKey] {
		t.Error("playlist shown without playlists:view_public")
	}
	// Made private later: hidden
	f.db.Model(p).Update("visibility", data.PlaylistVisibilityPrivate)
	if feedKinds(t, f.svc, feedViewerAccess(friend.ID), FeedParams{})[pubKey] {
		t.Error("private playlist still shown")
	}

	// Friendship and follow: the relation must still hold; a pair is shown once
	other := f.user(t, "other")
	f.setPrivacy(t, other.ID, map[string]string{PrivacyFeed: "public"})
	f.follow(t, friend.ID, other.ID)
	f.befriend(t, actor.ID, other.ID)
	f.svc.Befriended(actor.ID, other.ID)
	page, err = f.svc.Feed(ctx, feedViewerAccess(friend.ID), FeedParams{Kinds: []string{data.ActivityFriendship}})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Groups) != 1 {
		t.Fatalf("friendship groups = %d, want 1 (pair shown once)", len(page.Groups))
	}
	f.db.Exec("DELETE FROM user_friendships WHERE user_low_id = ? AND user_high_id = ?", min(actor.ID, other.ID), max(actor.ID, other.ID))
	page, err = f.svc.Feed(ctx, feedViewerAccess(friend.ID), FeedParams{Kinds: []string{data.ActivityFriendship}})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Groups) != 0 {
		t.Fatal("friendship shown after it ended")
	}

	// Filter by person: only the person asked; someone outside the feed gives nothing
	f.svc.Followed(other.ID, follower.ID)
	f.follow(t, other.ID, follower.ID)
	page, err = f.svc.Feed(ctx, feedViewerAccess(friend.ID), FeedParams{ActorID: other.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Groups) != 1 || page.Groups[0].Actor.ID != other.ID || page.Groups[0].Kind != data.ActivityFollow {
		t.Fatalf("filter by person = %+v", page.Groups)
	}
	if got := feedKinds(t, f.svc, feedViewerAccess(follower.ID), FeedParams{ActorID: other.ID}); len(got) != 0 {
		t.Errorf("filter on someone not followed = %v, want empty", got)
	}
	if _, err := f.svc.Feed(ctx, feedViewerAccess(follower.ID), FeedParams{Kinds: []string{"nope"}}); err == nil {
		t.Error("unknown kind accepted")
	}
}

func TestActivityFeed_CursorPaginationAndUnread(t *testing.T) {
	f := newFeedFixture(t)
	ctx := context.Background()
	actor := f.user(t, "actor")
	viewer := f.user(t, "viewer")
	f.follow(t, viewer.ID, actor.ID)
	f.setPrivacy(t, actor.ID, map[string]string{PrivacyFeed: "public", PrivacyLiked: "public"})

	// 12 likes two hours apart (group window 1h): 12 groups
	base := time.Now().UTC().Add(-48 * time.Hour)
	var want []uint
	for i := 0; i < 12; i++ {
		s := f.scene(t, fmt.Sprintf("p%02d", i))
		if err := f.interact.SetLike(actor.ID, s.ID); err != nil {
			t.Fatal(err)
		}
		id := s.ID
		a := &data.UserActivity{UserID: actor.ID, Kind: data.ActivitySceneLiked, SubjectType: data.ActivitySubjectScene, SubjectID: id, SceneID: &id, CreatedAt: base.Add(time.Duration(i) * 2 * time.Hour)}
		if err := f.repo.Insert(ctx, a); err != nil {
			t.Fatal(err)
		}
		want = append([]uint{id}, want...) // newest first
	}
	var got []uint
	cursor := ""
	pages := 0
	for {
		page, err := f.svc.Feed(ctx, feedViewerAccess(viewer.ID), FeedParams{Limit: 5, Cursor: cursor})
		if err != nil {
			t.Fatal(err)
		}
		pages++
		for _, g := range page.Groups {
			got = append(got, g.Items[0].Scene.ID)
		}
		if page.NextCursor == "" {
			break
		}
		cursor = page.NextCursor
		if pages > 10 {
			t.Fatal("pagination does not end")
		}
	}
	if len(got) != len(want) {
		t.Fatalf("paged %d groups, want %d (%v)", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("order = %v, want %v", got, want)
		}
	}
	if pages != 3 {
		t.Errorf("pages = %d, want 3", pages)
	}

	// Within the window, likes of one person are one group
	page, err := f.svc.Feed(ctx, feedViewerAccess(viewer.ID), FeedParams{Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Groups) != 12 || !page.HasPeople {
		t.Fatalf("groups = %d (has people %v)", len(page.Groups), page.HasPeople)
	}

	// Unread: the activities of the last 7 days since the feed was never opened, then 0 after
	// opening it, then the new one
	n, err := f.svc.Unread(ctx, feedViewerAccess(viewer.ID))
	if err != nil {
		t.Fatal(err)
	}
	if n != 12 {
		t.Fatalf("unread = %d, want 12", n)
	}
	if err := f.svc.MarkSeen(ctx, viewer.ID); err != nil {
		t.Fatal(err)
	}
	if n, _ = f.svc.Unread(ctx, feedViewerAccess(viewer.ID)); n != 0 {
		t.Fatalf("unread after seen = %d", n)
	}
	s := f.scene(t, "new")
	if err := f.interact.SetLike(actor.ID, s.ID); err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)
	f.svc.now = func() time.Time { return time.Now().UTC().Add(time.Second) }
	f.svc.SceneLiked(actor.ID, s.ID)
	if n, _ = f.svc.Unread(ctx, feedViewerAccess(viewer.ID)); n != 1 {
		t.Fatalf("unread after a new like = %d, want 1", n)
	}

	people, err := f.svc.People(ctx, viewer.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(people) != 1 || people[0].ID != actor.ID {
		t.Fatalf("people = %+v", people)
	}

	// Retention: everything older than a day goes
	f.svc.cfg.ActivityRetentionDays = 1
	f.svc.Cleanup(ctx)
	var left int64
	f.db.Model(&data.UserActivity{}).Where("user_id = ?", actor.ID).Count(&left)
	if left != 1 {
		t.Fatalf("activities after cleanup = %d, want 1", left)
	}
}
