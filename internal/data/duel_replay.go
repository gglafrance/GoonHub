package data

import (
	"fmt"
	"time"

	"github.com/lib/pq"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"goonhub/pkg/glicko"
)

// Computing ratings from the duels (docs/DUELS.md, "Undo and recomputation"). Every write of the
// duels of a user and type runs under lockDuels, so their ids follow the order in which they
// were counted, and replaying them gives exactly the stored ratings.

// duelLockClass is the first key of the advisory lock taken by every change of the duels of a
// user (the second one is the user): one class per item type, from this value.
const duelLockClass = 0x4455

func duelTypeIndex(itemType string) int {
	for i, t := range RankedTypes {
		if t == itemType {
			return i
		}
	}
	return len(RankedTypes)
}

// lockDuels serializes the changes of the duels of a user for a type until the end of the
// transaction (two tabs answering at once, an undo, a merge).
func lockDuels(tx *gorm.DB, userID uint, itemType string) error {
	return tx.Exec("SELECT pg_advisory_xact_lock(?::int, ?::int)", duelLockClass+duelTypeIndex(itemType), int32(userID)).Error
}

// countedDuelsSQL keeps the answers that change the ratings.
const countedDuelsSQL = "result IN ('left', 'right', 'tie')"

func duelScore(result string) float64 {
	switch result {
	case DuelLeft:
		return glicko.Win
	case DuelRight:
		return glicko.Loss
	default:
		return glicko.Draw
	}
}

// applyDuel counts one answer into the ratings of its two items.
func applyDuel(left, right *DuelRating, result string, at time.Time) {
	l, r := glicko.Update(
		glicko.Rating{Value: left.Rating, Deviation: left.Deviation},
		glicko.Rating{Value: right.Rating, Deviation: right.Deviation},
		duelScore(result))
	left.Rating, left.Deviation = l.Value, l.Deviation
	right.Rating, right.Deviation = r.Value, r.Deviation
	left.Duels++
	right.Duels++
	switch result {
	case DuelLeft:
		left.Wins++
		right.Losses++
	case DuelRight:
		left.Losses++
		right.Wins++
	default:
		left.Ties++
		right.Ties++
	}
	left.LastDuelAt, right.LastDuelAt = at, at
}

// duelSeed returns the rating an item started from: its rating before its first counted duel.
// ok is false when it has none.
func duelSeed(tx *gorm.DB, userID uint, itemType string, itemID uint) (glicko.Rating, bool, error) {
	var rows []Duel
	if err := tx.Raw(`SELECT * FROM duels WHERE user_id = ? AND item_type = ? AND `+countedDuelsSQL+`
		AND (left_id = ? OR right_id = ?) ORDER BY id LIMIT 1`, userID, itemType, itemID, itemID).Scan(&rows).Error; err != nil {
		return glicko.Rating{}, false, err
	}
	if len(rows) == 0 {
		return glicko.Rating{}, false, nil
	}
	if rows[0].LeftID == itemID {
		return glicko.Rating{Value: rows[0].LeftRating, Deviation: rows[0].LeftDeviation}, true, nil
	}
	return glicko.Rating{Value: rows[0].RightRating, Deviation: rows[0].RightDeviation}, true, nil
}

// replayDuels computes the ratings of a user and type again from their duels and stores what
// changed: the ratings and the "before" values of the duels. Items start from seeds when given,
// else from the values before their first duel. Items without a rating row are only stored when
// listed in ensure (a deleted item keeps its duels, not its rating). Needs lockDuels.
func replayDuels(tx *gorm.DB, userID uint, itemType string, seeds map[uint]glicko.Rating, ensure ...uint) error {
	var duels []Duel
	if err := tx.Raw(`SELECT id, left_id, right_id, result, left_rating, left_deviation, right_rating, right_deviation, created_at
		FROM duels WHERE user_id = ? AND item_type = ? AND `+countedDuelsSQL+` ORDER BY id`, userID, itemType).
		Scan(&duels).Error; err != nil {
		return fmt.Errorf("read duels: %w", err)
	}
	state := make(map[uint]*DuelRating)
	item := func(id uint, value, deviation float64) *DuelRating {
		if s := state[id]; s != nil {
			return s
		}
		if seed, ok := seeds[id]; ok {
			value, deviation = seed.Value, seed.Deviation
		}
		s := &DuelRating{UserID: userID, ItemType: itemType, ItemID: id, Rating: value, Deviation: deviation}
		state[id] = s
		return s
	}
	var ids pq.Int64Array
	var lr, ld, rr, rd pq.Float64Array
	for _, d := range duels {
		left, right := item(d.LeftID, d.LeftRating, d.LeftDeviation), item(d.RightID, d.RightRating, d.RightDeviation)
		if left.Rating != d.LeftRating || left.Deviation != d.LeftDeviation || right.Rating != d.RightRating || right.Deviation != d.RightDeviation {
			ids = append(ids, int64(d.ID))
			lr, ld = append(lr, left.Rating), append(ld, left.Deviation)
			rr, rd = append(rr, right.Rating), append(rd, right.Deviation)
		}
		applyDuel(left, right, d.Result, d.CreatedAt)
	}
	if len(ids) > 0 {
		if err := tx.Exec(`UPDATE duels d SET left_rating = v.lr, left_deviation = v.ld, right_rating = v.rr, right_deviation = v.rd
			FROM unnest(?::bigint[], ?::float8[], ?::float8[], ?::float8[], ?::float8[]) AS v(id, lr, ld, rr, rd)
			WHERE d.id = v.id`, ids, lr, ld, rr, rd).Error; err != nil {
			return fmt.Errorf("update duels: %w", err)
		}
	}

	var existing []uint
	if err := tx.Raw(`SELECT item_id FROM duel_ratings WHERE user_id = ? AND item_type = ?`, userID, itemType).Scan(&existing).Error; err != nil {
		return fmt.Errorf("read ratings: %w", err)
	}
	var gone []uint
	var rows []DuelRating
	stored := make(map[uint]bool, len(existing)+len(ensure))
	for _, id := range append(existing, ensure...) {
		if stored[id] {
			continue
		}
		stored[id] = true
		if s := state[id]; s != nil {
			rows = append(rows, *s)
		} else {
			gone = append(gone, id)
		}
	}
	if err := saveDuelRatings(tx, rows); err != nil {
		return err
	}
	if len(gone) > 0 {
		if err := tx.Exec(`DELETE FROM duel_ratings WHERE user_id = ? AND item_type = ? AND item_id = ANY(?)`,
			userID, itemType, uintsToInt64Array(gone)).Error; err != nil {
			return fmt.Errorf("drop ratings: %w", err)
		}
	}
	return nil
}

func saveDuelRatings(tx *gorm.DB, rows []DuelRating) error {
	if len(rows) == 0 {
		return nil
	}
	if err := tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "user_id"}, {Name: "item_type"}, {Name: "item_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"rating", "deviation", "duels", "wins", "losses", "ties", "last_duel_at"}),
	}).CreateInBatches(&rows, 500).Error; err != nil {
		return fmt.Errorf("save ratings: %w", err)
	}
	return nil
}

// mergeRankedItem carries what the users decided about an item over to the one it is merged
// into, in the transaction of the merge (actors, studios, duplicate scenes, folded markers):
//   - its duels go to the kept item and the ratings are computed again; duels between the two
//     disappear. The kept item starts from its own first rating when it had one;
//   - "never show again" follows;
//   - its tier list entries follow; a list holding both keeps the entry of the kept item, with
//     the tier of the other one when the kept item was still in the tray;
//   - open duel sessions and brackets follow.
func mergeRankedItem(tx *gorm.DB, itemType string, from, to uint) error {
	if from == to {
		return nil
	}
	ids := map[string]any{"type": itemType, "src": from, "dst": to}
	var users []uint
	if err := tx.Raw(`SELECT user_id FROM duels WHERE item_type = @type AND left_id = @src
		UNION SELECT user_id FROM duels WHERE item_type = @type AND right_id = @src ORDER BY user_id`, ids).Scan(&users).Error; err != nil {
		return fmt.Errorf("list the users of the duels: %w", err)
	}
	for _, userID := range users {
		if err := lockDuels(tx, userID, itemType); err != nil {
			return err
		}
		seeds := map[uint]glicko.Rating{}
		for _, id := range []uint{to, from} {
			seed, ok, err := duelSeed(tx, userID, itemType, id)
			if err != nil {
				return fmt.Errorf("read the first rating: %w", err)
			}
			if ok {
				seeds[to] = seed
				break
			}
		}
		args := map[string]any{"user": userID, "type": itemType, "src": from, "dst": to}
		for _, sql := range []string{
			`DELETE FROM duels WHERE user_id = @user AND item_type = @type
				AND ((left_id = @src AND right_id = @dst) OR (left_id = @dst AND right_id = @src))`,
			`UPDATE duels SET left_id = @dst WHERE user_id = @user AND item_type = @type AND left_id = @src`,
			`UPDATE duels SET right_id = @dst WHERE user_id = @user AND item_type = @type AND right_id = @src`,
			`DELETE FROM duel_ratings WHERE user_id = @user AND item_type = @type AND item_id = @src`,
		} {
			if err := tx.Exec(sql, args).Error; err != nil {
				return fmt.Errorf("move duels: %w", err)
			}
		}
		if err := replayDuels(tx, userID, itemType, seeds, to); err != nil {
			return fmt.Errorf("compute the ratings again: %w", err)
		}
	}
	for _, step := range []struct{ name, sql string }{
		{"move hidden items", `INSERT INTO duel_hidden_items (user_id, item_type, item_id, created_at)
			SELECT user_id, item_type, @dst, created_at FROM duel_hidden_items WHERE item_type = @type AND item_id = @src
			ON CONFLICT DO NOTHING`},
		{"drop source hidden items", `DELETE FROM duel_hidden_items WHERE item_type = @type AND item_id = @src`},
		{"bump tier lists", `UPDATE tier_lists l SET version = version + 1 FROM tier_list_items i
			WHERE i.tier_list_id = l.id AND i.item_id = @src AND l.item_type = @type`},
		{"place tier entries", `UPDATE tier_list_items k SET tier_key = s.tier_key, position = s.position, manual = s.manual
			FROM tier_list_items s, tier_lists l
			WHERE s.item_id = @src AND k.item_id = @dst AND k.tier_list_id = s.tier_list_id
				AND l.id = s.tier_list_id AND l.item_type = @type
				AND k.tier_key IS NULL AND NOT k.manual AND s.tier_key IS NOT NULL`},
		{"move tier entries", `UPDATE tier_list_items s SET item_id = @dst FROM tier_lists l
			WHERE s.item_id = @src AND l.id = s.tier_list_id AND l.item_type = @type
				AND NOT EXISTS (SELECT 1 FROM tier_list_items k WHERE k.tier_list_id = s.tier_list_id AND k.item_id = @dst)`},
		{"drop source tier entries", `DELETE FROM tier_list_items s USING tier_lists l
			WHERE s.item_id = @src AND l.id = s.tier_list_id AND l.item_type = @type`},
	} {
		if err := tx.Exec(step.sql, ids).Error; err != nil {
			return fmt.Errorf("%s: %w", step.name, err)
		}
	}
	return mergeInDuelSessions(tx, itemType, from, to)
}

// mergeInDuelSessions replaces an item in the pools and brackets of the sessions. A bracket
// already holding the kept item keeps the other one, which then loses by walkover.
func mergeInDuelSessions(tx *gorm.DB, itemType string, from, to uint) error {
	var sessions []DuelSession
	if err := tx.Raw(`SELECT * FROM duel_sessions WHERE item_type = ? AND item_ids @> ARRAY[?::bigint] ORDER BY id FOR UPDATE`,
		itemType, from).Scan(&sessions).Error; err != nil {
		return fmt.Errorf("list duel sessions: %w", err)
	}
	for _, s := range sessions {
		items := s.Items()
		for i, id := range items {
			if id == from {
				items[i] = to
			}
		}
		updates := map[string]any{"item_ids": uintsToInt64Array(uniqueUints(items))}
		if b := s.Bracket; b != nil && !containsUint(b.Entrants, to) {
			for _, list := range [][]uint{b.Entrants, b.Winners} {
				for i, id := range list {
					if id == from {
						list[i] = to
					}
				}
			}
			updates["bracket"] = *b
		}
		if err := tx.Model(&DuelSession{}).Where("id = ?", s.ID).UpdateColumns(updates).Error; err != nil {
			return fmt.Errorf("update duel session %d: %w", s.ID, err)
		}
	}
	return nil
}

func containsUint(values []uint, v uint) bool {
	for _, x := range values {
		if x == v {
			return true
		}
	}
	return false
}
