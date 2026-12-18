package data

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/lib/pq"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ActivityRepository stores the activities of the friends activity feed (docs/ACTIVITY_FEED.md)
// and reads them for a viewer.
type ActivityRepository interface {
	// Insert adds an activity (ID and timestamps are set).
	Insert(ctx context.Context, a *UserActivity) error
	// Recent returns the newest activity of a user of a kind on a subject created at or after
	// since (nil, nil when there is none).
	Recent(ctx context.Context, userID uint, kind string, subjectID uint, since time.Time) (*UserActivity, error)
	// Touch updates the payload of an activity and moves it to at (coalescing).
	Touch(ctx context.Context, id uint, payload ActivityPayload, at time.Time) error
	// DeleteFor deletes the activities of a user of a kind on a subject created at or after
	// since (zero: whatever their age).
	DeleteFor(ctx context.Context, userID uint, kind string, subjectID uint, since time.Time) (int64, error)
	// DeleteOlderThan deletes at most batch activities created before the time (retention).
	DeleteOlderThan(ctx context.Context, before time.Time, batch int) (int64, error)

	// FeedActorIDs returns the users the viewer follows and the viewer's friends, sorted.
	FeedActorIDs(ctx context.Context, viewerID uint) ([]uint, error)
	// FeedAudienceIDs returns the users whose feed may show the actor (followers and friends),
	// sorted.
	FeedAudienceIDs(ctx context.Context, actorID uint) ([]uint, error)
	// ListFeed returns the activities of the query, newest first (at most q.Limit).
	ListFeed(ctx context.Context, q FeedQuery) ([]UserActivity, error)
	// CountFeed counts the activities of the query, up to limit (q.Limit is ignored).
	CountFeed(ctx context.Context, q FeedQuery, limit int) (int64, error)

	// Hydration of a page: the subjects that still exist (scenes and markers on live scenes
	// only), keyed by id.
	Users(ctx context.Context, ids []uint) (map[uint]SocialUser, error)
	Scenes(ctx context.Context, ids []uint) (map[uint]FeedScene, error)
	Markers(ctx context.Context, ids []uint) (map[uint]FeedMarker, error)
	Playlists(ctx context.Context, ids []uint) (map[uint]FeedPlaylist, error)
	Lobbies(ctx context.Context, ids []uint) (map[uint]FeedLobby, error)
	Lists(ctx context.Context, ids []uint) (map[uint]FeedList, error)

	// SeenAt returns when the user last opened their feed (zero when never).
	SeenAt(ctx context.Context, userID uint) (time.Time, error)
	// MarkSeen records that the user opened their feed at the time.
	MarkSeen(ctx context.Context, userID uint, at time.Time) error
}

type ActivityRepositoryImpl struct {
	DB *gorm.DB
}

func NewActivityRepository(db *gorm.DB) *ActivityRepositoryImpl {
	return &ActivityRepositoryImpl{DB: db}
}

func (r *ActivityRepositoryImpl) Insert(ctx context.Context, a *UserActivity) error {
	now := time.Now().UTC()
	if a.CreatedAt.IsZero() {
		a.CreatedAt = now
	}
	a.UpdatedAt = now
	return r.DB.WithContext(ctx).Create(a).Error
}

func (r *ActivityRepositoryImpl) Recent(ctx context.Context, userID uint, kind string, subjectID uint, since time.Time) (*UserActivity, error) {
	var a UserActivity
	err := r.DB.WithContext(ctx).
		Where("user_id = ? AND kind = ? AND subject_id = ? AND created_at >= ?", userID, kind, subjectID, since).
		Order("created_at DESC, id DESC").Take(&a).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func (r *ActivityRepositoryImpl) Touch(ctx context.Context, id uint, payload ActivityPayload, at time.Time) error {
	return r.DB.WithContext(ctx).Model(&UserActivity{}).Where("id = ?", id).
		Updates(map[string]any{"payload": payload, "created_at": at, "updated_at": time.Now().UTC()}).Error
}

func (r *ActivityRepositoryImpl) DeleteFor(ctx context.Context, userID uint, kind string, subjectID uint, since time.Time) (int64, error) {
	q := r.DB.WithContext(ctx).Where("user_id = ? AND kind = ? AND subject_id = ?", userID, kind, subjectID)
	if !since.IsZero() {
		q = q.Where("created_at >= ?", since)
	}
	res := q.Delete(&UserActivity{})
	return res.RowsAffected, res.Error
}

func (r *ActivityRepositoryImpl) DeleteOlderThan(ctx context.Context, before time.Time, batch int) (int64, error) {
	res := r.DB.WithContext(ctx).Exec(`DELETE FROM user_activities WHERE id IN (
		SELECT id FROM user_activities WHERE created_at < ? ORDER BY created_at LIMIT ?)`, before, batch)
	return res.RowsAffected, res.Error
}

func (r *ActivityRepositoryImpl) FeedActorIDs(ctx context.Context, viewerID uint) ([]uint, error) {
	var ids []uint
	err := r.DB.WithContext(ctx).Raw(`SELECT followed_id FROM user_follows WHERE follower_id = ?
		UNION SELECT friend_id FROM user_friends WHERE user_id = ?`, viewerID, viewerID).Scan(&ids).Error
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids, err
}

func (r *ActivityRepositoryImpl) FeedAudienceIDs(ctx context.Context, actorID uint) ([]uint, error) {
	var ids []uint
	err := r.DB.WithContext(ctx).Raw(`SELECT follower_id FROM user_follows WHERE followed_id = ?
		UNION SELECT friend_id FROM user_friends WHERE user_id = ?`, actorID, actorID).Scan(&ids).Error
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids, err
}

func toInt64Array(ids []uint) pq.Int64Array {
	out := make(pq.Int64Array, len(ids))
	for i, id := range ids {
		out[i] = int64(id)
	}
	return out
}

// feedWhere builds the conditions of a feed query (alias a). ok is false when nothing can
// match (no kind with actors).
func feedWhere(q FeedQuery) (string, []any, bool) {
	kinds := make([]string, 0, len(q.ActorsByKind))
	for kind, actors := range q.ActorsByKind {
		if len(actors) > 0 {
			kinds = append(kinds, kind)
		}
	}
	if len(kinds) == 0 {
		return "", nil, false
	}
	sort.Strings(kinds)
	var parts []string
	var args []any
	var allowed []string
	for _, kind := range kinds {
		allowed = append(allowed, "(a.kind = ? AND a.user_id = ANY(?::bigint[]))")
		args = append(args, kind, toInt64Array(q.ActorsByKind[kind]))
	}
	parts = append(parts, "("+strings.Join(allowed, " OR ")+")")

	// The scene shown is neither trashed nor deleted
	parts = append(parts, "(a.scene_id IS NULL OR "+liveSceneRefSQL("a.scene_id")+")")
	// The like, the rating and the relations still hold (an unlike after the coalescing window
	// keeps the row: it is hidden here)
	parts = append(parts,
		"(a.kind <> 'scene_liked' OR EXISTS (SELECT 1 FROM user_scene_likes fl WHERE fl.user_id = a.user_id AND fl.scene_id = a.subject_id))",
		"(a.kind <> 'scene_rated' OR EXISTS (SELECT 1 FROM user_scene_ratings fr WHERE fr.user_id = a.user_id AND fr.scene_id = a.subject_id))",
		"(a.kind <> 'friendship' OR EXISTS (SELECT 1 FROM user_friendships ff WHERE ff.user_low_id = LEAST(a.user_id, a.subject_id) AND ff.user_high_id = GREATEST(a.user_id, a.subject_id)))",
		"(a.kind <> 'follow' OR EXISTS (SELECT 1 FROM user_follows ffo WHERE ffo.follower_id = a.user_id AND ffo.followed_id = a.subject_id))",
		// The marker still exists, on a live scene
		"(a.kind <> 'marker_created' OR EXISTS (SELECT 1 FROM user_scene_markers fm WHERE fm.id = a.subject_id AND "+liveSceneRefSQL("fm.scene_id")+"))",
		// The public lobby is still open (closing a lobby deletes it) and still public
		"(a.kind <> 'lobby_opened' OR EXISTS (SELECT 1 FROM lobbies flb WHERE flb.id = a.subject_id AND flb.visibility = 'public'))",
		// The list still exists (its audience and criteria are checked by the service)
		"(a.kind <> 'list_created' OR EXISTS (SELECT 1 FROM user_profile_lists fpl WHERE fpl.id = a.subject_id))",
	)
	// The playlist still exists and the viewer is in its audience (docs/PLAYLISTS.md)
	visible, vargs := PlaylistVisibleSQL("fp", q.ViewerID, q.CanViewOtherPlaylists)
	parts = append(parts, "(a.kind NOT IN ('playlist_published', 'playlist_updated') OR EXISTS (SELECT 1 FROM playlists fp WHERE fp.id = a.subject_id AND "+visible+"))")
	args = append(args, vargs...)

	if q.Before != nil {
		parts = append(parts, "(a.created_at, a.id) < (?, ?)")
		args = append(args, q.Before.CreatedAt, q.Before.ID)
	}
	if q.After != nil {
		parts = append(parts, "a.created_at > ?")
		args = append(args, *q.After)
	}
	return strings.Join(parts, " AND "), args, true
}

func (r *ActivityRepositoryImpl) ListFeed(ctx context.Context, q FeedQuery) ([]UserActivity, error) {
	where, args, ok := feedWhere(q)
	if !ok {
		return []UserActivity{}, nil
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 50
	}
	var rows []UserActivity
	err := r.DB.WithContext(ctx).Raw("SELECT a.* FROM user_activities a WHERE "+where+
		" ORDER BY a.created_at DESC, a.id DESC LIMIT ?", append(args, limit)...).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("failed to list the feed: %w", err)
	}
	return rows, nil
}

func (r *ActivityRepositoryImpl) CountFeed(ctx context.Context, q FeedQuery, limit int) (int64, error) {
	where, args, ok := feedWhere(q)
	if !ok {
		return 0, nil
	}
	var n int64
	err := r.DB.WithContext(ctx).Raw("SELECT COUNT(*) FROM (SELECT 1 FROM user_activities a WHERE "+where+
		" LIMIT ?) c", append(args, limit)...).Scan(&n).Error
	if err != nil {
		return 0, fmt.Errorf("failed to count the feed: %w", err)
	}
	return n, nil
}

func (r *ActivityRepositoryImpl) Users(ctx context.Context, ids []uint) (map[uint]SocialUser, error) {
	out := make(map[uint]SocialUser, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var rows []SocialUser
	err := r.DB.WithContext(ctx).Raw(`SELECT `+socialUserColumns+`, u.created_at AS since FROM users u`+socialUserProfileJoin+
		` WHERE u.id = ANY(?::bigint[])`, toInt64Array(ids)).Scan(&rows).Error
	for _, u := range rows {
		out[u.ID] = u
	}
	return out, err
}

func (r *ActivityRepositoryImpl) Scenes(ctx context.Context, ids []uint) (map[uint]FeedScene, error) {
	out := make(map[uint]FeedScene, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var rows []FeedScene
	err := r.DB.WithContext(ctx).Raw(`SELECT s.id, COALESCE(s.title, '') AS title, COALESCE(s.duration, 0) AS duration, s.updated_at
		FROM scenes s WHERE s.id = ANY(?::bigint[]) AND s.deleted_at IS NULL AND s.trashed_at IS NULL`, toInt64Array(ids)).Scan(&rows).Error
	for _, s := range rows {
		out[s.ID] = s
	}
	return out, err
}

func (r *ActivityRepositoryImpl) Markers(ctx context.Context, ids []uint) (map[uint]FeedMarker, error) {
	out := make(map[uint]FeedMarker, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var rows []FeedMarker
	err := r.DB.WithContext(ctx).Raw(`SELECT m.id, m.scene_id, COALESCE(s.title, '') AS scene_title, m.timestamp, m.end_timestamp,
		COALESCE(m.label, '') AS label, COALESCE(m.color, '') AS color, m.updated_at
		FROM user_scene_markers m JOIN scenes s ON s.id = m.scene_id
		WHERE m.id = ANY(?::bigint[]) AND s.deleted_at IS NULL AND s.trashed_at IS NULL`, toInt64Array(ids)).Scan(&rows).Error
	for _, m := range rows {
		out[m.ID] = m
	}
	return out, err
}

func (r *ActivityRepositoryImpl) Playlists(ctx context.Context, ids []uint) (map[uint]FeedPlaylist, error) {
	out := make(map[uint]FeedPlaylist, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var rows []FeedPlaylist
	err := r.DB.WithContext(ctx).Raw(`SELECT p.id, p.uuid::text AS uuid, p.name, p.kind, p.visibility,
		CASE p.kind WHEN 'markers' THEN (SELECT COUNT(*) FROM playlist_markers pm WHERE pm.playlist_id = p.id)
			ELSE (SELECT COUNT(*) FROM playlist_scenes ps WHERE ps.playlist_id = p.id) END AS item_count,
		CASE p.kind WHEN 'markers' THEN (SELECT m.scene_id FROM playlist_markers pm JOIN user_scene_markers m ON m.id = pm.marker_id
				JOIN scenes s ON s.id = m.scene_id AND s.deleted_at IS NULL AND s.trashed_at IS NULL
				WHERE pm.playlist_id = p.id ORDER BY pm.position LIMIT 1)
			ELSE (SELECT ps.scene_id FROM playlist_scenes ps JOIN scenes s ON s.id = ps.scene_id AND s.deleted_at IS NULL AND s.trashed_at IS NULL
				WHERE ps.playlist_id = p.id ORDER BY ps.position LIMIT 1) END AS cover_scene_id
		FROM playlists p WHERE p.id = ANY(?::bigint[])`, toInt64Array(ids)).Scan(&rows).Error
	for _, p := range rows {
		out[p.ID] = p
	}
	return out, err
}

func (r *ActivityRepositoryImpl) Lobbies(ctx context.Context, ids []uint) (map[uint]FeedLobby, error) {
	out := make(map[uint]FeedLobby, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var rows []FeedLobby
	err := r.DB.WithContext(ctx).Raw(`SELECT l.id, l.uuid::text AS uuid, l.name FROM lobbies l
		WHERE l.id = ANY(?::bigint[]) AND l.visibility = 'public'`, toInt64Array(ids)).Scan(&rows).Error
	for _, l := range rows {
		out[l.ID] = l
	}
	return out, err
}

func (r *ActivityRepositoryImpl) Lists(ctx context.Context, ids []uint) (map[uint]FeedList, error) {
	out := make(map[uint]FeedList, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var rows []FeedList
	err := r.DB.WithContext(ctx).Raw(`SELECT id, user_id, title, audience, filters FROM user_profile_lists
		WHERE id = ANY(?::bigint[])`, toInt64Array(ids)).Scan(&rows).Error
	for _, l := range rows {
		out[l.ID] = l
	}
	return out, err
}

func (r *ActivityRepositoryImpl) SeenAt(ctx context.Context, userID uint) (time.Time, error) {
	var seen []time.Time
	if err := r.DB.WithContext(ctx).Raw(`SELECT seen_at FROM user_feed_state WHERE user_id = ?`, userID).Scan(&seen).Error; err != nil {
		return time.Time{}, err
	}
	if len(seen) == 0 {
		return time.Time{}, nil
	}
	return seen[0], nil
}

// feedState is a row of user_feed_state.
type feedState struct {
	UserID uint      `gorm:"primaryKey"`
	SeenAt time.Time `gorm:"not null"`
}

func (feedState) TableName() string { return "user_feed_state" }

func (r *ActivityRepositoryImpl) MarkSeen(ctx context.Context, userID uint, at time.Time) error {
	return r.DB.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "user_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"seen_at"}),
	}).Create(&feedState{UserID: userID, SeenAt: at}).Error
}
