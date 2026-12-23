package data

import (
	"fmt"

	"github.com/lib/pq"
)

// Pools of items (docs/DUELS.md, "Pools"). A source is a query giving the ids of the items and
// a date that orders them (at); the live and visible items are kept by joining the item table.

// Pool sources.
const (
	PoolWatched     = "watched"
	PoolLiked       = "liked"
	PoolRated       = "rated"
	PoolRanked      = "ranked"
	PoolAll         = "all"
	PoolPlaylist    = "playlist"
	PoolSavedSearch = "saved_search"
	PoolActor       = "actor"
	PoolStudio      = "studio"
	PoolTag         = "tag"
	PoolTierList    = "tier_list"
	PoolMine        = "mine"
	PoolLabel       = "label"
)

// Orders of a pool and the scope of the tray of a tier list.
const (
	PoolOrderRecent = "recent"
	PoolOrderTop    = "top"
	PoolOrderRandom = "random"
	PoolScopeTray   = "tray"
)

// poolArg names what a source needs besides the user.
type poolArg int

const (
	poolArgNone poolArg = iota
	poolArgID
	poolArgPlaylist
	poolArgTierList
	poolArgScenes
)

// poolSource is a source of a type: its query, with @user, and @ref for its entity.
type poolSource struct {
	sql string
	arg poolArg
}

const rankedPoolSQL = `SELECT item_id AS id, last_duel_at AS at FROM duel_ratings WHERE user_id = @user AND item_type = @type`

// tierListPoolSQL: the items not placed yet are the business of the owner of the list
const tierListPoolSQL = `SELECT i.item_id AS id, i.added_at AS at FROM tier_list_items i JOIN tier_lists l ON l.id = i.tier_list_id
			WHERE l.id = @ref AND (NOT @tray OR i.tier_key IS NULL) AND (l.user_id = @user OR i.tier_key IS NOT NULL)`

// poolSources lists the sources of each type. "all" is only offered where the table is small
// (actors, studios) or bounded by what the user sees (markers).
var poolSources = map[string]map[string]poolSource{
	RankedScene: {
		PoolWatched:     {sql: `SELECT scene_id AS id, MAX(watched_at) AS at FROM user_scene_watches WHERE user_id = @user GROUP BY scene_id`},
		PoolLiked:       {sql: `SELECT scene_id AS id, created_at AS at FROM user_scene_likes WHERE user_id = @user`},
		PoolRated:       {sql: `SELECT scene_id AS id, updated_at AS at FROM user_scene_ratings WHERE user_id = @user`},
		PoolRanked:      {sql: rankedPoolSQL},
		PoolPlaylist:    {sql: `SELECT scene_id AS id, added_at AS at FROM playlist_scenes WHERE playlist_id = @ref`, arg: poolArgPlaylist},
		PoolSavedSearch: {sql: `SELECT id, NOW() - ord * INTERVAL '1 second' AS at FROM unnest(CAST(@scenes AS bigint[])) WITH ORDINALITY AS u(id, ord)`, arg: poolArgScenes},
		PoolActor:       {sql: `SELECT sa.scene_id AS id, s.created_at AS at FROM scene_actors sa JOIN scenes s ON s.id = sa.scene_id WHERE sa.actor_id = @ref`, arg: poolArgID},
		PoolStudio:      {sql: `SELECT id, created_at AS at FROM scenes WHERE studio_id = @ref`, arg: poolArgID},
		PoolTag:         {sql: `SELECT st.scene_id AS id, s.created_at AS at FROM scene_tags st JOIN scenes s ON s.id = st.scene_id WHERE st.tag_id = @ref`, arg: poolArgID},
		PoolTierList:    {sql: tierListPoolSQL, arg: poolArgTierList},
	},
	RankedActor: {
		PoolWatched: {sql: `SELECT sa.actor_id AS id, MAX(w.watched_at) AS at FROM user_scene_watches w JOIN scene_actors sa ON sa.scene_id = w.scene_id
			WHERE w.user_id = @user GROUP BY sa.actor_id`},
		PoolLiked: {sql: `SELECT actor_id AS id, created_at AS at FROM user_actor_likes WHERE user_id = @user`},
		PoolRated: {sql: `SELECT actor_id AS id, updated_at AS at FROM user_actor_ratings WHERE user_id = @user`},
		PoolAll:   {sql: `SELECT id, created_at AS at FROM actors`},
		PoolPlaylist: {sql: `SELECT sa.actor_id AS id, MAX(ps.added_at) AS at FROM playlist_scenes ps JOIN scene_actors sa ON sa.scene_id = ps.scene_id
			WHERE ps.playlist_id = @ref GROUP BY sa.actor_id`, arg: poolArgPlaylist},
		PoolStudio: {sql: `SELECT sa.actor_id AS id, MAX(s.created_at) AS at FROM scenes s JOIN scene_actors sa ON sa.scene_id = s.id
			WHERE s.studio_id = @ref AND s.deleted_at IS NULL GROUP BY sa.actor_id`, arg: poolArgID},
		PoolRanked:   {sql: rankedPoolSQL},
		PoolTierList: {sql: tierListPoolSQL, arg: poolArgTierList},
	},
	RankedStudio: {
		PoolWatched: {sql: `SELECT s.studio_id AS id, MAX(w.watched_at) AS at FROM user_scene_watches w JOIN scenes s ON s.id = w.scene_id
			WHERE w.user_id = @user AND s.studio_id IS NOT NULL GROUP BY s.studio_id`},
		PoolLiked:    {sql: `SELECT studio_id AS id, created_at AS at FROM user_studio_likes WHERE user_id = @user`},
		PoolRated:    {sql: `SELECT studio_id AS id, updated_at AS at FROM user_studio_ratings WHERE user_id = @user`},
		PoolAll:      {sql: `SELECT id, created_at AS at FROM studios`},
		PoolRanked:   {sql: rankedPoolSQL},
		PoolTierList: {sql: tierListPoolSQL, arg: poolArgTierList},
	},
	RankedMarker: {
		PoolMine:     {sql: `SELECT id, created_at AS at FROM user_scene_markers WHERE user_id = @user`},
		PoolAll:      {sql: `SELECT id, created_at AS at FROM user_scene_markers`},
		PoolLiked:    {sql: `SELECT m.id, m.created_at AS at FROM user_scene_markers m JOIN user_scene_likes l ON l.scene_id = m.scene_id AND l.user_id = @user`},
		PoolPlaylist: {sql: `SELECT marker_id AS id, added_at AS at FROM playlist_markers WHERE playlist_id = @ref`, arg: poolArgPlaylist},
		PoolActor:    {sql: `SELECT m.id, m.created_at AS at FROM user_scene_markers m JOIN scene_actors sa ON sa.scene_id = m.scene_id WHERE sa.actor_id = @ref`, arg: poolArgID},
		PoolLabel:    {sql: `SELECT id, created_at AS at FROM user_scene_markers WHERE label_id = @ref`, arg: poolArgID},
		PoolRanked:   {sql: rankedPoolSQL},
		PoolTierList: {sql: tierListPoolSQL, arg: poolArgTierList},
	},
}

// ValidPoolSource reports whether a type can be taken from a source.
func ValidPoolSource(itemType, source string) bool {
	_, ok := poolSources[itemType][source]
	return ok
}

// PoolSourceNeedsID reports whether a source is about an actor, studio, tag or label (ItemPool.ID).
func PoolSourceNeedsID(itemType, source string) bool {
	return poolSources[itemType][source].arg == poolArgID
}

// rankedTables maps a type to its table.
var rankedTables = map[string]string{
	RankedScene:  "scenes",
	RankedActor:  "actors",
	RankedStudio: "studios",
	RankedMarker: "user_scene_markers",
}

// ratingTables maps a type to its star ratings; the markers have none.
var ratingTables = map[string]struct{ table, column string }{
	RankedScene:  {"user_scene_ratings", "scene_id"},
	RankedActor:  {"user_actor_ratings", "actor_id"},
	RankedStudio: {"user_studio_ratings", "studio_id"},
}

// HasStarRatings reports whether the items of a type can be rated with stars.
func HasStarRatings(itemType string) bool {
	_, ok := ratingTables[itemType]
	return ok
}

// liveRankedSQL keeps the items (rows of their own table, under alias) the user can see: a scene
// neither trashed nor deleted, an actor or studio not deleted, a marker the user sees
// (VisibleMarkersSQL) on a live scene.
func liveRankedSQL(itemType, alias string, userID uint) (string, []any) {
	switch itemType {
	case RankedScene:
		return alias + ".deleted_at IS NULL AND " + alias + ".trashed_at IS NULL", nil
	case RankedMarker:
		return VisibleMarkersSQL(alias) + " AND " + liveSceneRefSQL(alias+".scene_id"), []any{userID}
	default:
		return alias + ".deleted_at IS NULL", nil
	}
}

// PoolQuery is a pool ready to be read: the entity of its source found and checked by the
// caller.
type PoolQuery struct {
	UserID   uint
	ItemType string
	Pool     ItemPool
	// RefID is the internal id of the playlist or tier list of Pool.UUID
	RefID uint
	// SceneIDs are the scenes of a saved search, in its order
	SceneIDs []uint
	Limit    int
}

// PoolItems returns the ids of the live items of a pool the user sees, at most Limit of them in
// the order of the pool, and how many there are in all.
func (r *DuelRepositoryImpl) PoolItems(q PoolQuery) ([]uint, int64, error) {
	src, ok := poolSources[q.ItemType][q.Pool.Source]
	if !ok {
		return nil, 0, fmt.Errorf("unknown pool source %q for %q", q.Pool.Source, q.ItemType)
	}
	if q.ItemType == RankedScene && q.Pool.Source == PoolWatched && q.Pool.Order != PoolOrderRandom && q.Pool.Order != PoolOrderTop {
		if ids, total, ok, err := r.latestWatchedScenes(q.UserID, q.Limit); ok || err != nil {
			return ids, total, err
		}
	}
	ref := q.RefID
	if src.arg == poolArgID {
		ref = q.Pool.ID
	}
	args := map[string]any{
		"user": q.UserID, "type": q.ItemType, "ref": ref, "tray": q.Pool.Scope == PoolScopeTray,
		"scenes": uintsToInt64Array(q.SceneIDs),
	}
	join, order := "", "p.at DESC, x.id DESC"
	switch q.Pool.Order {
	case PoolOrderRandom:
		order = "random()"
	case PoolOrderTop:
		// The duel rating first (what the user compared), else the stars
		join = ` LEFT JOIN duel_ratings dr ON dr.user_id = @user AND dr.item_type = @type AND dr.item_id = x.id`
		order = "dr.rating DESC NULLS LAST, " + order
		if stars, ok := ratingTables[q.ItemType]; ok {
			join += fmt.Sprintf(` LEFT JOIN %s st ON st.user_id = @user AND st.%s = x.id`, stars.table, stars.column)
			// The seed scale of pkg/glicko
			order = "COALESCE(dr.rating, 1500 + (st.rating * 2 - 5.5) * 100) DESC NULLS LAST, p.at DESC, x.id DESC"
		}
	}
	live := "x.deleted_at IS NULL"
	switch q.ItemType {
	case RankedScene:
		live += " AND x.trashed_at IS NULL"
	case RankedMarker:
		live = "(x.user_id = @user OR x.user_id IN (SELECT id FROM users WHERE share_markers)) AND " + liveSceneRefSQL("x.scene_id")
	}
	args["limit"] = q.Limit
	var rows []struct {
		ID    uint
		Total int64
	}
	if err := r.DB.Raw(`SELECT x.id, COUNT(*) OVER () AS total FROM (`+src.sql+`) p JOIN `+rankedTables[q.ItemType]+` x ON x.id = p.id`+join+`
		WHERE `+live+` ORDER BY `+order+` LIMIT @limit`, args).Scan(&rows).Error; err != nil {
		return nil, 0, err
	}
	ids := make([]uint, len(rows))
	var total int64
	for i, row := range rows {
		ids[i], total = row.ID, row.Total
	}
	return ids, total, nil
}

// latestWatchedScenes is PoolItems for the live scenes the user watched, the last watched first.
// Their number comes from the scene index of the history, and the first ones from its newest
// watches: the whole history is not grouped nor sorted. ok is false when too many are asked for.
func (r *DuelRepositoryImpl) latestWatchedScenes(userID uint, limit int) (ids []uint, total int64, ok bool, err error) {
	if limit <= 0 || limit > recentWatchesMaxScenes {
		return nil, 0, false, nil
	}
	watches, ok, err := recentWatchesBy(r.DB, "w.watched_at DESC, w.scene_id DESC", userID, limit, liveSceneRefSQL("w.scene_id"))
	if err != nil || !ok {
		return nil, 0, false, err
	}
	if err := r.DB.Raw(`SELECT COUNT(DISTINCT w.scene_id) FROM user_scene_watches w WHERE w.user_id = ? AND `+
		liveSceneRefSQL("w.scene_id"), userID).Scan(&total).Error; err != nil {
		return nil, 0, false, err
	}
	return sceneIDsOfWatches(watches), total, true, nil
}

// PoolEntityName returns the name of the actor, studio, tag or label of a pool ("" when it does
// not exist).
func (r *DuelRepositoryImpl) PoolEntityName(source string, id uint) (string, error) {
	sql := map[string]string{
		PoolActor:  `SELECT name FROM actors WHERE id = ? AND deleted_at IS NULL`,
		PoolStudio: `SELECT name FROM studios WHERE id = ? AND deleted_at IS NULL`,
		PoolTag:    `SELECT name FROM tags WHERE id = ?`,
		PoolLabel:  `SELECT name FROM marker_labels WHERE id = ?`,
	}[source]
	if sql == "" {
		return "", fmt.Errorf("pool source %q has no entity", source)
	}
	var names []string
	if err := r.DB.Raw(sql, id).Scan(&names).Error; err != nil || len(names) == 0 {
		return "", err
	}
	return names[0], nil
}

// LiveItems returns, among ids, the items the user can see.
func (r *DuelRepositoryImpl) LiveItems(userID uint, itemType string, ids []uint) (map[uint]bool, error) {
	out := make(map[uint]bool, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	table, ok := rankedTables[itemType]
	if !ok {
		return nil, fmt.Errorf("unknown item type %q", itemType)
	}
	live, args := liveRankedSQL(itemType, "x", userID)
	var found []uint
	if err := r.DB.Raw(`SELECT x.id FROM `+table+` x WHERE x.id = ANY(?) AND `+live, append([]any{uintsToInt64Array(ids)}, args...)...).
		Scan(&found).Error; err != nil {
		return nil, err
	}
	for _, id := range found {
		out[id] = true
	}
	return out, nil
}

// StarRatings returns the user's star ratings of some items (absent: not rated).
func (r *DuelRepositoryImpl) StarRatings(userID uint, itemType string, ids []uint) (map[uint]float64, error) {
	return starRatings(r.DB, userID, itemType, ids)
}

// ItemCards returns the cards of the items the user can see, by id. withClips also picks, for
// an actor or a studio, a scene of theirs with a preview clip (the most viewed), to show them
// in motion: only for a few items at a time.
func (r *DuelRepositoryImpl) ItemCards(userID uint, itemType string, ids []uint, withClips bool) (map[uint]ItemCard, error) {
	out := make(map[uint]ItemCard, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	live, args := liveRankedSQL(itemType, "x", userID)
	args = append([]any{pq.Int64Array(uintsToInt64Array(ids))}, args...)
	// The clip of an actor or studio
	clip, clipCols := "", "0 AS scene_id, '' AS scene_title, false AS has_preview"
	if withClips && (itemType == RankedActor || itemType == RankedStudio) {
		of := "s.studio_id = x.id"
		if itemType == RankedActor {
			of = "s.id IN (SELECT sa.scene_id FROM scene_actors sa WHERE sa.actor_id = x.id)"
		}
		clip = ` LEFT JOIN LATERAL (SELECT s.id, s.title FROM scenes s WHERE ` + of + ` AND s.deleted_at IS NULL AND s.trashed_at IS NULL
			AND COALESCE(s.preview_video_path, '') <> '' ORDER BY s.view_count DESC, s.id DESC LIMIT 1) c ON true`
		clipCols = "COALESCE(c.id, 0) AS scene_id, COALESCE(c.title, '') AS scene_title, c.id IS NOT NULL AS has_preview"
	}
	var sql string
	switch itemType {
	case RankedScene:
		sql = `SELECT x.id, x.title AS name, x.id AS scene_id, x.title AS scene_title, x.duration, x.width, x.height, x.updated_at,
			COALESCE(x.thumbnail_path, '') <> '' AS has_thumbnail, COALESCE(x.preview_video_path, '') <> '' AS has_preview
			FROM scenes x`
	case RankedActor:
		sql = `SELECT x.id, x.uuid, x.name, COALESCE(x.image_url, '') AS image_url, x.updated_at, COALESCE(x.image_url, '') <> '' AS has_thumbnail, ` + clipCols + `
			FROM actors x` + clip
	case RankedStudio:
		sql = `SELECT x.id, x.uuid, x.name, COALESCE(x.logo, '') AS image_url, x.updated_at, COALESCE(x.logo, '') <> '' AS has_thumbnail, ` + clipCols + `
			FROM studios x` + clip
	case RankedMarker:
		sql = `SELECT x.id, COALESCE(x.label, '') AS name, x.scene_id, s.title AS scene_title, x.timestamp AS start, x.end_timestamp AS "end",
			COALESCE(x.color, '') AS color, s.width, s.height, x.updated_at,
			COALESCE(x.thumbnail_path, '') <> '' AS has_thumbnail, COALESCE(x.animated_thumbnail_path, '') <> '' AS has_preview
			FROM user_scene_markers x JOIN scenes s ON s.id = x.scene_id`
	default:
		return nil, fmt.Errorf("unknown item type %q", itemType)
	}
	var rows []ItemCard
	if err := r.DB.Raw(sql+` WHERE x.id = ANY(?) AND `+live, args...).Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.ID] = row
	}
	return out, nil
}
