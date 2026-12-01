package data

import (
	"fmt"
	"strings"

	"github.com/lib/pq"
	"gorm.io/gorm"
)

// claimFlag is a boolean ordering key of a claim, after the job priority: the jobs for which it
// holds are claimed first. Its SQL must never be NULL.
type claimFlag struct {
	sql  string
	args []any
}

// claimQuery describes a claim of pending jobs: the rows of from matching where, ordered by
//
//	jh.priority DESC, flags[0] DESC, flags[1] DESC, ..., jh.created_at ASC
//
// and locked FOR UPDATE OF jh SKIP LOCKED. from aliases job_history as jh.
type claimQuery struct {
	from      string
	where     string
	whereArgs []any
	flags     []claimFlag
}

// lockOrderedPending locks, in tx, up to limit job rows in the claim order and returns their
// IDs in that order. The result is the one of the single query
//
//	SELECT jh.id FROM <from> WHERE <where> ORDER BY <claim order> LIMIT n FOR UPDATE OF jh SKIP LOCKED
//
// (fallbackSQL), which sorts every pending job of the phase when an ordering key is an
// expression: with a backlog of tens of thousands of jobs, each claim joined them all to scenes
// and sorted them. Here the jobs are split by the value of the flags into branches that each
// follow the pending poll index (priority DESC, created_at): the first limit jobs of each
// branch, merged in the claim order, hold the first limit jobs of the whole order. Those are
// then locked in that order, skipping the locked ones, like the single query does; when some
// could not be locked (claimed or changed meanwhile) and more jobs may follow, the single query
// completes the claim, excluding the rows already locked.
func lockOrderedPending(tx *gorm.DB, q claimQuery, limit int) ([]uint, error) {
	if limit <= 0 {
		return nil, nil
	}
	m := len(q.flags)
	if m == 0 {
		// The order follows the pending poll index already: the single query is the fast one.
		sql, args := q.fallbackSQL(pq.Int64Array{}, limit)
		var ids []uint
		if err := tx.Raw(sql, args...).Scan(&ids).Error; err != nil {
			return nil, err
		}
		return ids, nil
	}
	var branches []string
	var args []any
	for combo := 0; combo < 1<<m; combo++ {
		var where strings.Builder
		where.WriteString(q.where)
		args = append(args, q.whereArgs...)
		for i, f := range q.flags {
			// bit set = flag false; rank order = flags DESC, the first flag the most significant
			if combo&(1<<(m-1-i)) != 0 {
				where.WriteString(" AND NOT (" + f.sql + ")")
			} else {
				where.WriteString(" AND (" + f.sql + ")")
			}
			args = append(args, f.args...)
		}
		branches = append(branches, fmt.Sprintf(
			"(SELECT jh.id, jh.priority, jh.created_at, %d AS claim_rank FROM %s WHERE %s ORDER BY jh.priority DESC, jh.created_at ASC LIMIT ?)",
			combo, q.from, where.String()))
		args = append(args, limit)
	}
	candidatesSQL := "SELECT id FROM (" + strings.Join(branches, " UNION ALL ") +
		") c ORDER BY priority DESC, claim_rank ASC, created_at ASC, id ASC LIMIT ?"
	args = append(args, limit)

	var candidates []int64
	if err := tx.Raw(candidatesSQL, args...).Scan(&candidates).Error; err != nil {
		return nil, err
	}
	if len(candidates) == 0 {
		return nil, nil
	}

	// Lock in the candidates' order; LockRows sits under the LIMIT, so only the returned rows
	// are locked, and the ones locked by another transaction are skipped.
	var locked []uint
	if err := tx.Raw(`
		SELECT jh.id FROM job_history jh
		JOIN unnest(?::bigint[]) WITH ORDINALITY AS c(id, ord) ON jh.id = c.id
		WHERE jh.status = 'pending'
		ORDER BY c.ord
		LIMIT ?
		FOR UPDATE OF jh SKIP LOCKED`, pq.Int64Array(candidates), limit).Scan(&locked).Error; err != nil {
		return nil, err
	}
	// Fewer candidates than limit: they were every matching job, nothing else to claim.
	if len(locked) == limit || len(candidates) < limit {
		return locked, nil
	}

	exclude := make(pq.Int64Array, len(locked))
	for i, id := range locked {
		exclude[i] = int64(id)
	}
	sql, fargs := q.fallbackSQL(exclude, limit-len(locked))
	var more []uint
	if err := tx.Raw(sql, fargs...).Scan(&more).Error; err != nil {
		return nil, err
	}
	return append(locked, more...), nil
}

// fallbackSQL is the single-statement claim (claim order, SKIP LOCKED) of up to limit rows,
// excluding the IDs in exclude.
func (q claimQuery) fallbackSQL(exclude pq.Int64Array, limit int) (string, []any) {
	var order strings.Builder
	order.WriteString("jh.priority DESC")
	args := append([]any{}, q.whereArgs...)
	args = append(args, exclude)
	for _, f := range q.flags {
		order.WriteString(", (" + f.sql + ") DESC")
		args = append(args, f.args...)
	}
	order.WriteString(", jh.created_at ASC")
	args = append(args, limit)
	return "SELECT jh.id FROM " + q.from + " WHERE " + q.where +
		" AND jh.id <> ALL(?::bigint[]) ORDER BY " + order.String() +
		" LIMIT ? FOR UPDATE OF jh SKIP LOCKED", args
}
