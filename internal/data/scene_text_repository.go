package data

import (
	"fmt"
	"slices"
	"strings"

	"github.com/lib/pq"
	"gorm.io/gorm"

	"goonhub/internal/searchquery"
)

// SceneTextRepository runs the "Exact text" mode of the scene search in PostgreSQL: a literal,
// case-insensitive substring (symbols included) in the scene fields. The scene IDs it returns
// then go through the normal search (filters, sorts, pages) as a pre-filter. See
// docs/SEARCH.md. The ILIKE patterns are served by the pg_trgm GIN indexes of migration 135.
type SceneTextRepository interface {
	// ExactSceneIDs returns the live scenes (not deleted, not trashed) matching every positive
	// clause of q and none of its excluded ones. q must have a positive clause. Ranked: ordered
	// by relevance (title matches first, then file name and path, then the other fields, then
	// the newest); else by ID.
	ExactSceneIDs(q ExactTextQuery) ([]uint, error)
	// ExactExcludedSceneIDs returns the live scenes matching any excluded clause of q (a query
	// made of exclusions only: these scenes are removed from the search).
	ExactExcludedSceneIDs(q ExactTextQuery) ([]uint, error)
}

// ExactTextQuery is a parsed search text for the exact mode.
type ExactTextQuery struct {
	Clauses []searchquery.Clause
	// Scope is where terms without a field prefix are searched (never empty: the caller removes
	// the fields the user may not search)
	Scope  []searchquery.Field
	Ranked bool
}

type SceneTextRepositoryImpl struct {
	DB *gorm.DB
}

func NewSceneTextRepository(db *gorm.DB) *SceneTextRepositoryImpl {
	return &SceneTextRepositoryImpl{DB: db}
}

var _ SceneTextRepository = (*SceneTextRepositoryImpl)(nil)

// liveScenes is the condition of the scenes the search shows (and of the partial trigram
// indexes).
const liveScenes = "deleted_at IS NULL AND trashed_at IS NULL"

// exactSceneColumns are the scenes columns of each field (searched in one scan, so that
// PostgreSQL combines their trigram indexes, or reads the table once for short texts).
var exactSceneColumns = map[searchquery.Field][]string{
	searchquery.FieldTitle:       {"title"},
	searchquery.FieldFile:        {"original_filename", "stored_path"},
	searchquery.FieldDescription: {"description"},
	searchquery.FieldStudio:      {"studio"},
}

// exactJoinedQueries are, per field, the queries of the live scene IDs whose related rows
// contain a pattern: each "?" is the same ILIKE pattern.
var exactJoinedQueries = map[searchquery.Field][]string{
	searchquery.FieldFile: {
		`SELECT sat.scene_id AS id FROM scene_alternative_titles sat
			JOIN scenes ls ON ls.id = sat.scene_id AND ls.deleted_at IS NULL AND ls.trashed_at IS NULL
			WHERE sat.title ILIKE ? ESCAPE '\'`,
	},
	searchquery.FieldActors: {
		`SELECT sa.scene_id AS id FROM scene_actors sa JOIN actors a ON a.id = sa.actor_id
			JOIN scenes ls ON ls.id = sa.scene_id AND ls.deleted_at IS NULL AND ls.trashed_at IS NULL
			WHERE a.deleted_at IS NULL AND (a.name ILIKE ? ESCAPE '\'
				OR EXISTS (SELECT 1 FROM unnest(a.aliases) AS al(v) WHERE al.v ILIKE ? ESCAPE '\'))`,
	},
	searchquery.FieldTags: {
		`SELECT st.scene_id AS id FROM scene_tags st JOIN tags tg ON tg.id = st.tag_id
			JOIN scenes ls ON ls.id = st.scene_id AND ls.deleted_at IS NULL AND ls.trashed_at IS NULL
			WHERE tg.name ILIKE ? ESCAPE '\'`,
	},
}

// LikeContains is the ILIKE pattern of a literal substring: %, _ and \ are escaped (ESCAPE '\').
func LikeContains(text string) string {
	return "%" + escapeLike(text) + "%"
}

// clauseIDsSQL is the query of the live scene IDs matching a clause (any of its terms, each in
// its field or in the scope), as a parenthesized SELECT of one column "id".
func clauseIDsSQL(c searchquery.Clause, scope []searchquery.Field) (string, []any) {
	var parts []string
	var args []any
	for _, t := range c.Terms {
		fields := scope
		if t.Field != searchquery.FieldAny {
			fields = []searchquery.Field{t.Field}
		}
		pattern := LikeContains(t.Text)
		var conds []string
		for _, f := range fields {
			for _, col := range exactSceneColumns[f] {
				conds = append(conds, col+` ILIKE ? ESCAPE '\'`)
				args = append(args, pattern)
			}
		}
		if len(conds) > 0 {
			// the scenes conditions come first in args: keep the part first too
			parts = append(parts, "SELECT id FROM scenes WHERE "+liveScenes+" AND ("+strings.Join(conds, " OR ")+")")
		}
		for _, f := range fields {
			for _, q := range exactJoinedQueries[f] {
				parts = append(parts, q)
				for i := strings.Count(q, "?"); i > 0; i-- {
					args = append(args, pattern)
				}
			}
		}
	}
	if len(parts) == 0 {
		// no searchable field: matches nothing
		return "(SELECT NULL::bigint AS id WHERE false)", nil
	}
	return "(" + strings.Join(parts, " UNION ") + ")", args
}

// exactIDsSQL is the query of the live scene IDs matching every positive clause and no
// excluded one (set operations: each clause is served by its own indexes, no scan of the
// scenes to join them).
func exactIDsSQL(q ExactTextQuery) (string, []any, bool) {
	var pos, neg []string
	var posArgs, negArgs []any
	for _, c := range q.Clauses {
		sub, subArgs := clauseIDsSQL(c, q.Scope)
		if c.Exclude {
			neg = append(neg, sub)
			negArgs = append(negArgs, subArgs...)
		} else {
			pos = append(pos, sub)
			posArgs = append(posArgs, subArgs...)
		}
	}
	if len(pos) == 0 {
		return "", nil, false
	}
	sql := strings.Join(pos, " INTERSECT ")
	for _, n := range neg {
		sql += " EXCEPT " + n
	}
	return sql, append(posArgs, negArgs...), true
}

func (r *SceneTextRepositoryImpl) ExactSceneIDs(q ExactTextQuery) ([]uint, error) {
	sql, args, ok := exactIDsSQL(q)
	if !ok {
		return nil, fmt.Errorf("exact text search needs a term to look for")
	}
	var ids []uint
	if err := r.DB.Raw(sql, args...).Scan(&ids).Error; err != nil {
		return nil, fmt.Errorf("failed to run the exact text search: %w", err)
	}
	if len(ids) == 0 {
		return []uint{}, nil
	}
	if !q.Ranked {
		slices.Sort(ids)
		return ids, nil
	}
	// The relevance order of the matches (second query: by primary key)
	order := "s.created_at DESC, s.id DESC"
	var orderArgs []any
	if rank, rankArgs := exactRankSQL(q); rank != "" {
		order = rank + ", " + order
		orderArgs = rankArgs
	}
	keys := make(pq.Int64Array, len(ids))
	for i, id := range ids {
		keys[i] = int64(id)
	}
	var ranked []uint
	if err := r.DB.Raw("SELECT s.id FROM scenes s WHERE s.id = ANY(?) ORDER BY "+order,
		append([]any{keys}, orderArgs...)...).Scan(&ranked).Error; err != nil {
		return nil, fmt.Errorf("failed to rank the exact text matches: %w", err)
	}
	return ranked, nil
}

func (r *SceneTextRepositoryImpl) ExactExcludedSceneIDs(q ExactTextQuery) ([]uint, error) {
	var parts []string
	var args []any
	for _, c := range q.Clauses {
		if !c.Exclude {
			continue
		}
		sub, subArgs := clauseIDsSQL(c, q.Scope)
		parts = append(parts, sub)
		args = append(args, subArgs...)
	}
	if len(parts) == 0 {
		return []uint{}, nil
	}
	var ids []uint
	if err := r.DB.Raw(strings.Join(parts, " UNION ")+" ORDER BY 1", args...).Scan(&ids).Error; err != nil {
		return nil, fmt.Errorf("failed to run the exact text exclusions: %w", err)
	}
	if ids == nil {
		ids = []uint{}
	}
	return ids, nil
}

// exactRankSQL is the relevance of a scene for the terms searched in the scope: for each such
// term, 0 when the title contains it, 1 when the file name, path or an alternative title does,
// 2 otherwise; the lower the sum, the better. Terms with a field prefix rank nothing (every
// result has them in that field). "" when no term ranks.
func exactRankSQL(q ExactTextQuery) (string, []any) {
	inScope := map[searchquery.Field]bool{}
	for _, f := range q.Scope {
		inScope[f] = true
	}
	var parts []string
	var args []any
	for _, c := range q.Clauses {
		if c.Exclude || len(c.Terms) != 1 || c.Terms[0].Field != searchquery.FieldAny {
			continue
		}
		pattern := LikeContains(c.Terms[0].Text)
		var cases []string
		if inScope[searchquery.FieldTitle] {
			cases = append(cases, `WHEN COALESCE(s.title, '') ILIKE ? ESCAPE '\' THEN 0`)
			args = append(args, pattern)
		}
		if inScope[searchquery.FieldFile] {
			cases = append(cases, `WHEN COALESCE(s.original_filename, '') ILIKE ? ESCAPE '\'
				OR COALESCE(s.stored_path, '') ILIKE ? ESCAPE '\'
				OR EXISTS (SELECT 1 FROM scene_alternative_titles sat WHERE sat.scene_id = s.id AND sat.title ILIKE ? ESCAPE '\') THEN 1`)
			args = append(args, pattern, pattern, pattern)
		}
		if len(cases) == 0 {
			continue
		}
		parts = append(parts, "(CASE "+strings.Join(cases, " ")+" ELSE 2 END)")
	}
	if len(parts) == 0 {
		return "", nil
	}
	return "(" + strings.Join(parts, " + ") + ")", args
}
