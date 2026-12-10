package core

import (
	"context"
	"time"

	"goonhub/internal/data"

	"go.uber.org/zap"
)

// Recording of the activities (docs/ACTIVITY_FEED.md, "Recording"). Every method is safe on a
// nil service (no feed wired) and never returns an error: a failure is logged and the action
// it describes is not affected.

func (s *ActivityService) ctx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), activityWriteTimeout)
}

func (s *ActivityService) logFailure(what string, userID uint, err error) {
	s.logger.Warn("failed to record an activity", zap.String("activity", what), zap.Uint("user_id", userID), zap.Error(err))
}

// insert adds an activity and queues its push.
func (s *ActivityService) insert(ctx context.Context, a *data.UserActivity) {
	if s.insertRow(ctx, a) {
		s.queuePush(a.UserID, a.Kind)
	}
}

// insertRow adds an activity without pushing it; false when it failed (logged).
func (s *ActivityService) insertRow(ctx context.Context, a *data.UserActivity) bool {
	a.CreatedAt = s.now()
	if err := s.repo.Insert(ctx, a); err != nil {
		s.logFailure(a.Kind, a.UserID, err)
		return false
	}
	return true
}

// upsert updates the activity of the user of that kind on the subject made within the
// coalescing window (update gives its new payload from the old one; it moves to now), or
// inserts a new one with the payload update gives for nil.
func (s *ActivityService) upsert(userID uint, kind, subjectType string, subjectID uint, sceneID *uint, update func(old *data.ActivityPayload) data.ActivityPayload) {
	if s.upsertRow(userID, kind, subjectType, subjectID, sceneID, update) {
		s.queuePush(userID, kind)
	}
}

// upsertRow is upsert without the push; true when a new activity was inserted.
func (s *ActivityService) upsertRow(userID uint, kind, subjectType string, subjectID uint, sceneID *uint, update func(old *data.ActivityPayload) data.ActivityPayload) bool {
	ctx, cancel := s.ctx()
	defer cancel()
	if window := s.coalesceWindow(); window > 0 {
		recent, err := s.repo.Recent(ctx, userID, kind, subjectID, s.now().Add(-window))
		if err != nil {
			s.logFailure(kind, userID, err)
			return false
		}
		if recent != nil {
			if err := s.repo.Touch(ctx, recent.ID, update(&recent.Payload), s.now()); err != nil {
				s.logFailure(kind, userID, err)
			}
			return false
		}
	}
	return s.insertRow(ctx, &data.UserActivity{UserID: userID, Kind: kind, SubjectType: subjectType, SubjectID: subjectID, SceneID: sceneID, Payload: update(nil)})
}

// retract deletes the activities of the user of that kind on the subject: those of the
// coalescing window when recentOnly (an undo), else all of them.
func (s *ActivityService) retract(userID uint, kind string, subjectID uint, recentOnly bool) {
	ctx, cancel := s.ctx()
	defer cancel()
	var since time.Time
	if recentOnly {
		window := s.coalesceWindow()
		if window <= 0 {
			return
		}
		since = s.now().Add(-window)
	}
	if _, err := s.repo.DeleteFor(ctx, userID, kind, subjectID, since); err != nil {
		s.logFailure(kind, userID, err)
	}
}

func sceneRef(id uint) *uint { return &id }

func keepPayload(old *data.ActivityPayload) data.ActivityPayload {
	if old == nil {
		return data.ActivityPayload{}
	}
	return *old
}

// SceneLiked records a like (a like again within the window moves the activity up).
func (s *ActivityService) SceneLiked(userID, sceneID uint) {
	if s == nil {
		return
	}
	s.upsert(userID, data.ActivitySceneLiked, data.ActivitySubjectScene, sceneID, sceneRef(sceneID), keepPayload)
}

// SceneUnliked removes the like activity made within the window (an older one is hidden when
// the feed is read, since the like is gone).
func (s *ActivityService) SceneUnliked(userID, sceneID uint) {
	if s == nil {
		return
	}
	s.retract(userID, data.ActivitySceneLiked, sceneID, true)
}

// SceneRated records a rating: rating the scene again within the window keeps one activity
// with the last value.
func (s *ActivityService) SceneRated(userID, sceneID uint, rating float64) {
	if s == nil {
		return
	}
	s.upsert(userID, data.ActivitySceneRated, data.ActivitySubjectScene, sceneID, sceneRef(sceneID), func(*data.ActivityPayload) data.ActivityPayload {
		r := rating
		return data.ActivityPayload{Rating: &r}
	})
}

// RatingCleared removes the rating activity made within the window.
func (s *ActivityService) RatingCleared(userID, sceneID uint) {
	if s == nil {
		return
	}
	s.retract(userID, data.ActivitySceneRated, sceneID, true)
}

// SceneJizzed records an O: more O on the scene within the window add to the count of one
// activity. Shown only to the viewers passing the actor's jizz item.
func (s *ActivityService) SceneJizzed(userID, sceneID uint) {
	if s == nil {
		return
	}
	s.upsert(userID, data.ActivitySceneJizzed, data.ActivitySubjectScene, sceneID, sceneRef(sceneID), addOneJizz)
}

// ScenesJizzed records one O on each scene (the "O all" of a mosaic): each scene coalesces like
// SceneJizzed, the feed groups the scenes of the actor into one entry, and the followers get a
// single push.
func (s *ActivityService) ScenesJizzed(userID uint, sceneIDs []uint) {
	if s == nil || len(sceneIDs) == 0 {
		return
	}
	inserted := false
	for _, sceneID := range sceneIDs {
		if s.upsertRow(userID, data.ActivitySceneJizzed, data.ActivitySubjectScene, sceneID, sceneRef(sceneID), addOneJizz) {
			inserted = true
		}
	}
	if inserted {
		s.queuePush(userID, data.ActivitySceneJizzed)
	}
}

// JizzUndone takes one O back from the activity of the scene made within the window: its count
// goes down (keeping its time), or the activity goes at the last one.
func (s *ActivityService) JizzUndone(userID, sceneID uint) {
	if s == nil {
		return
	}
	window := s.coalesceWindow()
	if window <= 0 {
		return
	}
	ctx, cancel := s.ctx()
	defer cancel()
	recent, err := s.repo.Recent(ctx, userID, data.ActivitySceneJizzed, sceneID, s.now().Add(-window))
	if err != nil {
		s.logFailure(data.ActivitySceneJizzed, userID, err)
		return
	}
	if recent == nil {
		return
	}
	if recent.Payload.Count > 1 {
		payload := recent.Payload
		payload.Count--
		if err := s.repo.Touch(ctx, recent.ID, payload, recent.CreatedAt); err != nil {
			s.logFailure(data.ActivitySceneJizzed, userID, err)
		}
		return
	}
	if _, err := s.repo.DeleteFor(ctx, userID, data.ActivitySceneJizzed, sceneID, recent.CreatedAt); err != nil {
		s.logFailure(data.ActivitySceneJizzed, userID, err)
	}
}

func addOneJizz(old *data.ActivityPayload) data.ActivityPayload {
	count := 1
	if old != nil {
		count = old.Count + 1
	}
	return data.ActivityPayload{Count: count}
}

// MarkerCreated records a new marker (the feed groups the markers of one scene).
func (s *ActivityService) MarkerCreated(userID, markerID, sceneID uint) {
	if s == nil {
		return
	}
	ctx, cancel := s.ctx()
	defer cancel()
	s.insert(ctx, &data.UserActivity{UserID: userID, Kind: data.ActivityMarkerCreated, SubjectType: data.ActivitySubjectMarker, SubjectID: markerID, SceneID: sceneRef(sceneID)})
}

// PlaylistVisibilityChanged records a playlist shared beyond its owner: created with an
// audience other than private, or changed from private to another one (previous "" = just
// created). Publishing again within the window is not recorded twice.
func (s *ActivityService) PlaylistVisibilityChanged(userID uint, p *data.Playlist, previous string) {
	if s == nil || p == nil {
		return
	}
	if p.Visibility == "" || p.Visibility == data.PlaylistVisibilityPrivate {
		return
	}
	if previous != "" && previous != data.PlaylistVisibilityPrivate {
		return
	}
	title, uuid := p.Name, p.UUID.String()
	s.upsert(userID, data.ActivityPlaylistPublished, data.ActivitySubjectPlaylist, p.ID, nil, func(*data.ActivityPayload) data.ActivityPayload {
		return data.ActivityPayload{Title: title, UUID: uuid}
	})
}

// PlaylistItemsAdded records items added to a playlist others may see (not private): the
// additions of the window add up in one activity.
func (s *ActivityService) PlaylistItemsAdded(userID uint, p *data.Playlist, added int) {
	if s == nil || p == nil || added <= 0 {
		return
	}
	if p.Visibility == "" || p.Visibility == data.PlaylistVisibilityPrivate {
		return
	}
	title, uuid := p.Name, p.UUID.String()
	s.upsert(userID, data.ActivityPlaylistUpdated, data.ActivitySubjectPlaylist, p.ID, nil, func(old *data.ActivityPayload) data.ActivityPayload {
		total := added
		if old != nil {
			total += old.Added
		}
		return data.ActivityPayload{Added: total, Title: title, UUID: uuid}
	})
}

// ListCreated records a new profile custom list others may see (not private).
func (s *ActivityService) ListCreated(userID uint, list data.ProfileList) {
	if s == nil || list.ID == 0 || Audience(list.Audience) == AudiencePrivate {
		return
	}
	ctx, cancel := s.ctx()
	defer cancel()
	s.insert(ctx, &data.UserActivity{UserID: userID, Kind: data.ActivityListCreated, SubjectType: data.ActivitySubjectList, SubjectID: list.ID, Payload: data.ActivityPayload{Title: list.Title}})
}

// Befriended records a new friendship, once for each of the two users (each shown by their
// own friends list item; the feed shows the pair once).
func (s *ActivityService) Befriended(a, b uint) {
	if s == nil || a == 0 || b == 0 || a == b {
		return
	}
	ctx, cancel := s.ctx()
	defer cancel()
	s.insert(ctx, &data.UserActivity{UserID: a, Kind: data.ActivityFriendship, SubjectType: data.ActivitySubjectUser, SubjectID: b})
	s.insert(ctx, &data.UserActivity{UserID: b, Kind: data.ActivityFriendship, SubjectType: data.ActivitySubjectUser, SubjectID: a})
}

// Unfriended removes the friendship activities of the pair.
func (s *ActivityService) Unfriended(a, b uint) {
	if s == nil {
		return
	}
	s.retract(a, data.ActivityFriendship, b, false)
	s.retract(b, data.ActivityFriendship, a, false)
}

// Followed records a follow (following again within the window is not recorded twice).
func (s *ActivityService) Followed(followerID, followedID uint) {
	if s == nil || followerID == followedID {
		return
	}
	s.upsert(followerID, data.ActivityFollow, data.ActivitySubjectUser, followedID, nil, keepPayload)
}

// Unfollowed removes the follow activities of the pair.
func (s *ActivityService) Unfollowed(followerID, followedID uint) {
	if s == nil {
		return
	}
	s.retract(followerID, data.ActivityFollow, followedID, false)
}

// LobbyOpened records a public Goon2gether lobby opened by the user (shown while it is open).
func (s *ActivityService) LobbyOpened(userID, lobbyID uint, uuid, name string) {
	if s == nil || lobbyID == 0 {
		return
	}
	ctx, cancel := s.ctx()
	defer cancel()
	s.insert(ctx, &data.UserActivity{UserID: userID, Kind: data.ActivityLobbyOpened, SubjectType: data.ActivitySubjectLobby, SubjectID: lobbyID, Payload: data.ActivityPayload{Title: name, UUID: uuid}})
}
