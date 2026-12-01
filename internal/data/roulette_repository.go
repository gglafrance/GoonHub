package data

import (
	"fmt"
	"math"
	"strings"

	"github.com/lib/pq"
	"gorm.io/gorm"
)

// What the Goon2gether roulette draws from (docs/GOON2GETHER.md "Roulette"): the tastes of the
// members present (their liked and highly rated scenes, the tags and actors of those scenes,
// their liked and highly rated actors) and the candidate scenes. Read only; every query is
// bounded by the limits it gets (no scan of the library per spin).

// Values of RouletteFilters.Watched.
const (
	RouletteWatchedAny    = "any"     // no watch filter
	RouletteWatchedNotAll = "not_all" // skip the scenes every member present already watched
	RouletteWatchedNone   = "none"    // only the scenes no member present watched
)

// ValidRouletteWatched tells whether a watched filter value is known ("" counts as any).
func ValidRouletteWatched(v string) bool {
	switch v {
	case "", RouletteWatchedAny, RouletteWatchedNotAll, RouletteWatchedNone:
		return true
	}
	return false
}

// TasteLimits bound the taste profile of one member.
type TasteLimits struct {
	Scenes    int     // positive scenes kept, the most recent first
	Tags      int     // tags kept (by number of positive scenes)
	Actors    int     // actors kept (by weight)
	MinRating float64 // a scene or actor rating at least this counts as liked
}

// TasteItem is a tag, actor or scene of a taste, with its weight. For tags, DF is the number
// of scenes with the tag (its frequency in the library, for the IDF weighting).
type TasteItem struct {
	ID     uint
	Name   string
	Weight float64
	DF     int
}

// TasteProfile is the taste of one member: their positive scenes (liked, or rated at least
// MinRating), the tags of those scenes (Weight: how many have it) and the actors (Weight: how
// many of the scenes have them, plus a bonus when the member likes or rates the actor).
type TasteProfile struct {
	UserID uint
	Scenes []uint
	Tags   []TasteItem
	Actors []TasteItem
}

// RouletteFilters are the optional filters of a spin.
type RouletteFilters struct {
	IncludeTags []uint  // the scene has every one of them
	ExcludeTags []uint  // the scene has none of them
	MinDuration int     // seconds, 0: none
	MaxDuration int     // seconds, 0: none
	MinRating   float64 // mean rating of the members present who rated the scene (0: none; unrated scenes are left out)
	Watched     string  // RouletteWatched*
}

// RouletteQuery asks for candidate scenes: the scenes with the weighted tags, actors or
// scenes (pre-ranked by the sum of the weights they match), live, with a thumbnail, not
// excluded, matching the filters.
type RouletteQuery struct {
	UserIDs []uint // the members present (their likes, ratings and watches)
	Tags    []TasteItem
	Actors  []TasteItem
	Scenes  []TasteItem
	Exclude []uint
	Filters RouletteFilters
	Limit   int
}

// RouletteCandidate is a candidate scene with what the scoring needs: its tags and actors,
// and how the members present liked, rated and watched it.
type RouletteCandidate struct {
	SceneID   uint
	Title     string
	Duration  int
	TagIDs    []uint  `gorm:"-"`
	ActorIDs  []uint  `gorm:"-"`
	Likes     int     // members present who like it
	Ratings   int     // members present who rated it
	RatingSum float64 // sum of their ratings
	Watched   int     // members present who watched it
}

// TagRef is a tag ID and name.
type TagRef struct {
	ID   uint   `json:"id"`
	Name string `json:"name"`
}

// RouletteRepository reads the tastes and candidates of the roulette.
type RouletteRepository interface {
	// TasteProfiles gives the taste of each user (same order) and the number of live scenes.
	TasteProfiles(userIDs []uint, limits TasteLimits) ([]TasteProfile, int, error)
	// Candidates gives at most q.Limit candidates, best pre-rank first (ties by scene ID).
	Candidates(q RouletteQuery) ([]RouletteCandidate, error)
	// RandomCandidates gives about n live scenes matching the filters, read from the scene
	// IDs at the given fractions (0 to 1) of the ID range: the fallback when the tastes give
	// too few candidates.
	RandomCandidates(q RouletteQuery, n int, fractions []float64) ([]RouletteCandidate, error)
	// TagRefs gives the tags of the IDs that exist (by name).
	TagRefs(ids []uint) ([]TagRef, error)
}

type RouletteRepositoryImpl struct {
	DB *gorm.DB
}

func NewRouletteRepository(db *gorm.DB) *RouletteRepositoryImpl {
	return &RouletteRepositoryImpl{DB: db}
}

func (r *RouletteRepositoryImpl) TasteProfiles(userIDs []uint, limits TasteLimits) ([]TasteProfile, int, error) {
	var live int64
	if err := r.DB.Raw(`SELECT COUNT(*) FROM scenes WHERE deleted_at IS NULL AND trashed_at IS NULL`).Scan(&live).Error; err != nil {
		return nil, 0, fmt.Errorf("count live scenes: %w", err)
	}
	out := make([]TasteProfile, 0, len(userIDs))
	for _, id := range userIDs {
		p, err := r.tasteProfile(id, limits)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, p)
	}
	return out, int(live), nil
}

func (r *RouletteRepositoryImpl) tasteProfile(userID uint, limits TasteLimits) (TasteProfile, error) {
	p := TasteProfile{UserID: userID}
	if limits.Scenes > 0 {
		// Liked or highly rated live scenes, the most recent first
		if err := r.DB.Raw(`
			SELECT p.scene_id FROM (
				SELECT l.scene_id, l.created_at AS at FROM user_scene_likes l WHERE l.user_id = ?
				UNION ALL
				SELECT sr.scene_id, sr.updated_at FROM user_scene_ratings sr WHERE sr.user_id = ? AND sr.rating >= ?
			) p
			WHERE `+liveSceneRefSQL("p.scene_id")+`
			GROUP BY p.scene_id
			ORDER BY MAX(p.at) DESC, p.scene_id
			LIMIT ?`, userID, userID, limits.MinRating, limits.Scenes).Scan(&p.Scenes).Error; err != nil {
			return p, fmt.Errorf("taste scenes: %w", err)
		}
	}
	if len(p.Scenes) > 0 && limits.Tags > 0 {
		if err := r.DB.Raw(`
			SELECT t.id, t.name, c.n AS weight,
				(SELECT COUNT(*) FROM scene_tags x WHERE x.tag_id = t.id) AS df
			FROM (
				SELECT st.tag_id, COUNT(*) AS n FROM scene_tags st
				WHERE st.scene_id = ANY(?::bigint[])
				GROUP BY st.tag_id ORDER BY n DESC, st.tag_id LIMIT ?
			) c
			JOIN tags t ON t.id = c.tag_id
			ORDER BY c.n DESC, t.id`, toInt64s(p.Scenes), limits.Tags).Scan(&p.Tags).Error; err != nil {
			return p, fmt.Errorf("taste tags: %w", err)
		}
	}
	if limits.Actors > 0 {
		scenes := toInt64s(p.Scenes)
		if err := r.DB.Raw(`
			SELECT a.id, a.name, SUM(x.w) AS weight FROM (
				SELECT sa.actor_id AS id, 1.0::float8 AS w FROM scene_actors sa WHERE sa.scene_id = ANY(?::bigint[])
				UNION ALL
				SELECT al.actor_id, 3.0::float8 FROM user_actor_likes al WHERE al.user_id = ?
				UNION ALL
				SELECT ar.actor_id, ((ar.rating - 3) * 2)::float8 FROM user_actor_ratings ar WHERE ar.user_id = ? AND ar.rating >= ?
			) x
			JOIN actors a ON a.id = x.id AND a.deleted_at IS NULL
			GROUP BY a.id, a.name
			ORDER BY weight DESC, a.id
			LIMIT ?`, scenes, userID, userID, limits.MinRating, limits.Actors).Scan(&p.Actors).Error; err != nil {
			return p, fmt.Errorf("taste actors: %w", err)
		}
	}
	return p, nil
}

// weightArrays splits taste items into the ID and weight arrays of the candidate query.
func weightArrays(items []TasteItem) (pq.Int64Array, pq.Float64Array) {
	ids := make(pq.Int64Array, 0, len(items))
	ws := make(pq.Float64Array, 0, len(items))
	for _, it := range items {
		if it.ID == 0 || math.IsNaN(it.Weight) || it.Weight <= 0 {
			continue
		}
		ids = append(ids, int64(it.ID))
		ws = append(ws, it.Weight)
	}
	return ids, ws
}

// rouletteFilterSQL is the WHERE part of the candidate queries (scenes aliased scenes): live
// with a thumbnail (the visible scenes predicate, matching idx_scenes_visible), not excluded,
// and the filters (the included tags only with withInclude).
func rouletteFilterSQL(q RouletteQuery, withInclude bool) (string, []any) {
	var b strings.Builder
	b.WriteString(visibleScenesSQL)
	var args []any
	if len(q.Exclude) > 0 {
		b.WriteString(" AND NOT (scenes.id = ANY(?::bigint[]))")
		args = append(args, toInt64s(q.Exclude))
	}
	f := q.Filters
	if f.MinDuration > 0 {
		b.WriteString(" AND scenes.duration >= ?")
		args = append(args, f.MinDuration)
	}
	if f.MaxDuration > 0 {
		b.WriteString(" AND scenes.duration <= ?")
		args = append(args, f.MaxDuration)
	}
	if inc := uniqueUints(f.IncludeTags); withInclude && len(inc) > 0 {
		b.WriteString(" AND (SELECT COUNT(*) FROM scene_tags it WHERE it.scene_id = scenes.id AND it.tag_id = ANY(?::bigint[])) = ?")
		args = append(args, toInt64s(inc), len(inc))
	}
	if len(f.ExcludeTags) > 0 {
		b.WriteString(" AND NOT EXISTS (SELECT 1 FROM scene_tags et WHERE et.scene_id = scenes.id AND et.tag_id = ANY(?::bigint[]))")
		args = append(args, toInt64s(f.ExcludeTags))
	}
	users := toInt64s(uniqueUints(q.UserIDs))
	if f.MinRating > 0 {
		b.WriteString(" AND (SELECT AVG(mr.rating) FROM user_scene_ratings mr WHERE mr.scene_id = scenes.id AND mr.user_id = ANY(?::bigint[])) >= ?")
		args = append(args, users, f.MinRating)
	}
	switch f.Watched {
	case RouletteWatchedNone:
		b.WriteString(" AND NOT EXISTS (SELECT 1 FROM user_scene_watches mw WHERE mw.scene_id = scenes.id AND mw.user_id = ANY(?::bigint[]))")
		args = append(args, users)
	case RouletteWatchedNotAll:
		if len(users) > 0 {
			b.WriteString(" AND (SELECT COUNT(DISTINCT mw.user_id) FROM user_scene_watches mw WHERE mw.scene_id = scenes.id AND mw.user_id = ANY(?::bigint[])) < ?")
			args = append(args, users, len(users))
		}
	}
	return b.String(), args
}

// candidateShortlist: the candidate query keeps this many times its limit of the best pre-ranked
// scenes before the per-scene filters (tags, rating, watches): those run on a bounded list.
const candidateShortlist = 4

func (r *RouletteRepositoryImpl) Candidates(q RouletteQuery) ([]RouletteCandidate, error) {
	if q.Limit <= 0 {
		return nil, nil
	}
	tagIDs, tagWs := weightArrays(q.Tags)
	actorIDs, actorWs := weightArrays(q.Actors)
	sceneIDs, sceneWs := weightArrays(q.Scenes)
	if len(tagIDs)+len(actorIDs)+len(sceneIDs) == 0 {
		return nil, nil
	}
	args := []any{tagIDs, tagWs, actorIDs, actorWs, sceneIDs, sceneWs}
	// With included tags, only their scenes are ranked (found from those tags' rows)
	incJoin := ""
	if inc := uniqueUints(q.Filters.IncludeTags); len(inc) > 0 {
		incJoin = ` WHERE hits.scene_id IN (SELECT it.scene_id FROM scene_tags it WHERE it.tag_id = ANY(?::bigint[])
			GROUP BY it.scene_id HAVING COUNT(DISTINCT it.tag_id) = ?)`
		args = append(args, toInt64s(inc), len(inc))
	}
	args = append(args, q.Limit*candidateShortlist)
	where, fargs := rouletteFilterSQL(q, false)
	args = append(append(args, fargs...), q.Limit)
	sql := `
		WITH tw AS (SELECT * FROM unnest(?::bigint[], ?::float8[]) AS v(id, w)),
		aw AS (SELECT * FROM unnest(?::bigint[], ?::float8[]) AS v(id, w)),
		sw AS (SELECT * FROM unnest(?::bigint[], ?::float8[]) AS v(id, w)),
		hits AS (
			SELECT st.scene_id, tw.w FROM scene_tags st JOIN tw ON tw.id = st.tag_id
			UNION ALL
			SELECT sa.scene_id, aw.w FROM scene_actors sa JOIN aw ON aw.id = sa.actor_id
			UNION ALL
			SELECT sw.id, sw.w FROM sw
		),
		pre AS (SELECT hits.scene_id, SUM(hits.w) AS s FROM hits` + incJoin + ` GROUP BY hits.scene_id),
		top AS (SELECT scene_id, s FROM pre ORDER BY s DESC, scene_id LIMIT ?)
		SELECT scenes.id AS scene_id, COALESCE(scenes.title, '') AS title, COALESCE(scenes.duration, 0) AS duration
		FROM top JOIN scenes ON scenes.id = top.scene_id
		WHERE ` + where + `
		ORDER BY top.s DESC, scenes.id
		LIMIT ?`
	var out []RouletteCandidate
	if err := r.DB.Raw(sql, args...).Scan(&out).Error; err != nil {
		return nil, fmt.Errorf("roulette candidates: %w", err)
	}
	if err := r.fillFeatures(out, q.UserIDs); err != nil {
		return nil, err
	}
	return out, nil
}

// randomWindow bounds the scene IDs one probe of RandomCandidates looks at: restrictive
// filters cannot make a probe read the whole library.
const randomWindow = 2500

func (r *RouletteRepositoryImpl) RandomCandidates(q RouletteQuery, n int, fractions []float64) ([]RouletteCandidate, error) {
	if n <= 0 || len(fractions) == 0 {
		return nil, nil
	}
	var bounds struct {
		Lo, Hi int64
	}
	if err := r.DB.Raw(`SELECT COALESCE(MIN(id), 0) AS lo, COALESCE(MAX(id), 0) AS hi FROM scenes
		WHERE ` + visibleScenesSQL).Scan(&bounds).Error; err != nil {
		return nil, fmt.Errorf("roulette id range: %w", err)
	}
	if bounds.Hi == 0 {
		return nil, nil
	}
	per := (n + len(fractions) - 1) / len(fractions)
	where, args := rouletteFilterSQL(q, true)
	seen := make(map[uint]bool)
	var out []RouletteCandidate
	// probe reads the matching scenes of IDs [from, from + randomWindow)
	probe := func(from int64, limit int) (int, error) {
		var rows []RouletteCandidate
		all := append(append([]any{}, args...), from, from+randomWindow, limit)
		if err := r.DB.Raw(`SELECT scenes.id AS scene_id, COALESCE(scenes.title, '') AS title, COALESCE(scenes.duration, 0) AS duration
			FROM scenes WHERE `+where+` AND scenes.id >= ? AND scenes.id < ? ORDER BY scenes.id LIMIT ?`, all...).Scan(&rows).Error; err != nil {
			return 0, fmt.Errorf("roulette random candidates: %w", err)
		}
		for _, c := range rows {
			if !seen[c.SceneID] {
				seen[c.SceneID] = true
				out = append(out, c)
			}
		}
		return len(rows), nil
	}
	span := bounds.Hi - bounds.Lo + 1
	for _, f := range fractions {
		if len(out) >= n {
			break
		}
		f = math.Min(math.Max(f, 0), 1)
		from := bounds.Lo + int64(f*float64(span))
		if from+randomWindow > bounds.Hi+1 {
			from = max(bounds.Hi+1-randomWindow, bounds.Lo)
		}
		if _, err := probe(from, per); err != nil {
			return nil, err
		}
	}
	if len(out) > n {
		out = out[:n]
	}
	if err := r.fillFeatures(out, q.UserIDs); err != nil {
		return nil, err
	}
	return out, nil
}

// fillFeatures loads the tags and actors of the candidates and how the members present liked,
// rated and watched them (one query each, bounded by the candidates).
func (r *RouletteRepositoryImpl) fillFeatures(cands []RouletteCandidate, userIDs []uint) error {
	if len(cands) == 0 {
		return nil
	}
	index := make(map[uint]int, len(cands))
	ids := make([]uint, len(cands))
	for i, c := range cands {
		index[c.SceneID] = i
		ids[i] = c.SceneID
	}
	sceneArr := toInt64s(ids)
	var pairs []struct {
		SceneID uint
		RefID   uint
	}
	if err := r.DB.Raw(`SELECT scene_id, tag_id AS ref_id FROM scene_tags WHERE scene_id = ANY(?::bigint[]) ORDER BY scene_id, tag_id`, sceneArr).Scan(&pairs).Error; err != nil {
		return fmt.Errorf("roulette candidate tags: %w", err)
	}
	for _, p := range pairs {
		c := &cands[index[p.SceneID]]
		c.TagIDs = append(c.TagIDs, p.RefID)
	}
	pairs = nil
	if err := r.DB.Raw(`SELECT scene_id, actor_id AS ref_id FROM scene_actors WHERE scene_id = ANY(?::bigint[]) ORDER BY scene_id, actor_id`, sceneArr).Scan(&pairs).Error; err != nil {
		return fmt.Errorf("roulette candidate actors: %w", err)
	}
	for _, p := range pairs {
		c := &cands[index[p.SceneID]]
		c.ActorIDs = append(c.ActorIDs, p.RefID)
	}
	users := toInt64s(uniqueUints(userIDs))
	if len(users) == 0 {
		return nil
	}
	var stats []struct {
		SceneID uint
		Likes   int
		Ratings int
		Sum     float64
		Watched int
	}
	if err := r.DB.Raw(`
		SELECT s.id AS scene_id,
			(SELECT COUNT(*) FROM user_scene_likes l WHERE l.scene_id = s.id AND l.user_id = ANY(?::bigint[])) AS likes,
			(SELECT COUNT(*) FROM user_scene_ratings sr WHERE sr.scene_id = s.id AND sr.user_id = ANY(?::bigint[])) AS ratings,
			(SELECT COALESCE(SUM(sr.rating), 0) FROM user_scene_ratings sr WHERE sr.scene_id = s.id AND sr.user_id = ANY(?::bigint[]))::float8 AS sum,
			(SELECT COUNT(DISTINCT w.user_id) FROM user_scene_watches w WHERE w.scene_id = s.id AND w.user_id = ANY(?::bigint[])) AS watched
		FROM unnest(?::bigint[]) AS s(id)`, users, users, users, users, sceneArr).Scan(&stats).Error; err != nil {
		return fmt.Errorf("roulette candidate interactions: %w", err)
	}
	for _, s := range stats {
		c := &cands[index[s.SceneID]]
		c.Likes, c.Ratings, c.RatingSum, c.Watched = s.Likes, s.Ratings, s.Sum, s.Watched
	}
	return nil
}

func (r *RouletteRepositoryImpl) TagRefs(ids []uint) ([]TagRef, error) {
	ids = uniqueUints(ids)
	out := []TagRef{}
	if len(ids) == 0 {
		return out, nil
	}
	if err := r.DB.Raw(`SELECT id, name FROM tags WHERE id = ANY(?::bigint[]) ORDER BY name, id`, toInt64s(ids)).Scan(&out).Error; err != nil {
		return nil, fmt.Errorf("roulette tags: %w", err)
	}
	return out, nil
}
