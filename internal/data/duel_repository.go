package data

import (
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"goonhub/pkg/glicko"
)

// DuelAnswer is an answer to record.
type DuelAnswer struct {
	UserID      uint
	ItemType    string
	SessionUUID uuid.UUID
	// ClientID identifies the answer: sent twice, it counts once
	ClientID uuid.UUID
	LeftID   uint
	RightID  uint
	Result   string
}

// DuelOutcome is a recorded (or undone) answer.
type DuelOutcome struct {
	Duel    Duel
	Session DuelSession
	// Repeated: the answer was already recorded, nothing changed
	Repeated bool
}

// SessionMutation checks and changes the session of an answer, in its transaction (the bracket
// of a tournament). matchIndex is the match of the answer: read by an undo, set by an answer.
type SessionMutation func(s *DuelSession, matchIndex **int) error

// RatingChange is a star rating to set: only where the user's rating is still Expected (0: not
// rated).
type RatingChange struct {
	ItemID   uint
	Rating   float64
	Expected float64
}

// DuelRepository stores the duels, the ratings they give and the duel sessions. Everything is
// scoped to a user.
type DuelRepository interface {
	// Settings returns the instance settings; SaveSettings replaces them.
	Settings() (*DuelSettingsRecord, error)
	SaveSettings(s *DuelSettingsRecord) error

	// PoolItems, PoolEntityName, LiveItems, StarRatings and ItemCards: duel_pool_repository.go
	PoolItems(q PoolQuery) ([]uint, int64, error)
	PoolEntityName(source string, id uint) (string, error)
	LiveItems(userID uint, itemType string, ids []uint) (map[uint]bool, error)
	StarRatings(userID uint, itemType string, ids []uint) (map[uint]float64, error)
	ItemCards(userID uint, itemType string, ids []uint, withClips bool) (map[uint]ItemCard, error)

	// CreateSession stores a session and forgets the oldest ones of the user beyond keep.
	CreateSession(s *DuelSession, keep int) error
	// GetSession and DeleteSession: gorm.ErrRecordNotFound for another user's.
	GetSession(userID uint, id uuid.UUID) (*DuelSession, error)
	DeleteSession(userID uint, id uuid.UUID) error
	// ListSessions returns the user's sessions, most recently used first.
	ListSessions(userID uint, limit int) ([]DuelSession, error)
	// SaveBracket changes the bracket of a session under its lock.
	SaveBracket(userID uint, id uuid.UUID, mutate SessionMutation) (*DuelSession, error)
	// SessionDuelCounts counts the answers of sessions, by session id.
	SessionDuelCounts(sessionIDs []uint) (map[uint]int64, error)

	// Record counts an answer; Undo takes one back (0: the last of the session) and restores
	// exactly the ratings there would be without it.
	Record(a DuelAnswer, mutate SessionMutation) (*DuelOutcome, error)
	Undo(userID uint, session uuid.UUID, duelID uint, mutate SessionMutation) (*DuelOutcome, error)

	// Ratings returns the ratings of some items, by id (absent: never compared).
	Ratings(userID uint, itemType string, ids []uint) (map[uint]DuelRating, error)
	// Opponents returns, for each item, the items it was compared with and the id of their last
	// duel (skipped pairs too, as math.MaxInt64: they are never comparable).
	Opponents(userID uint, itemType string, ids []uint) (map[uint]map[uint]int64, error)
	// RecentItems returns the items of the last answers of a user, most recent first.
	RecentItems(userID uint, itemType string, duels int) ([]uint, error)
	// CopyGroups maps scenes that are copies of the same video (identical members of a duplicate
	// group, directly or through others) to a common number; the others are absent.
	CopyGroups(sceneIDs []uint) (map[uint]uint, error)
	// Hidden returns the items never shown again among ids, HiddenItems all of them (last first).
	Hidden(userID uint, itemType string, ids []uint) (map[uint]bool, error)
	HiddenItems(userID uint, itemType string) ([]uint, error)
	Unhide(userID uint, itemType string, itemID uint) error

	// Ranking lists the user's compared items still visible to them: the reliable ones by
	// rating, then the others. ids limits it to some items (nil: all).
	Ranking(userID uint, itemType string, ids []uint, rel Reliability, onlyReliable bool, offset, limit int) ([]RankedItem, error)
	// RankOf returns one item of the ranking, nil when it was never compared.
	RankOf(userID uint, itemType string, itemID uint, rel Reliability) (*RankedItem, error)
	// ApplyRatings sets star ratings and returns the items changed.
	ApplyRatings(userID uint, itemType string, changes []RatingChange) ([]uint, error)
}

type DuelRepositoryImpl struct {
	DB *gorm.DB
}

func NewDuelRepository(db *gorm.DB) *DuelRepositoryImpl { return &DuelRepositoryImpl{DB: db} }

func (r *DuelRepositoryImpl) Settings() (*DuelSettingsRecord, error) {
	var s DuelSettingsRecord
	err := r.DB.Where("id = 1").Take(&s).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		def := DefaultDuelSettings()
		return &def, nil
	}
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *DuelRepositoryImpl) SaveSettings(s *DuelSettingsRecord) error {
	s.ID = 1
	s.UpdatedAt = time.Now()
	return r.DB.Save(s).Error
}

func (r *DuelRepositoryImpl) CreateSession(s *DuelSession, keep int) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(s).Error; err != nil {
			return err
		}
		return tx.Exec(`DELETE FROM duel_sessions WHERE id IN (
			SELECT id FROM duel_sessions WHERE user_id = ? ORDER BY updated_at DESC, id DESC OFFSET ?)`, s.UserID, keep).Error
	})
}

func (r *DuelRepositoryImpl) GetSession(userID uint, id uuid.UUID) (*DuelSession, error) {
	var s DuelSession
	if err := r.DB.Where("user_id = ? AND uuid = ?", userID, id).Take(&s).Error; err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *DuelRepositoryImpl) DeleteSession(userID uint, id uuid.UUID) error {
	res := r.DB.Where("user_id = ? AND uuid = ?", userID, id).Delete(&DuelSession{})
	if res.Error == nil && res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return res.Error
}

func (r *DuelRepositoryImpl) ListSessions(userID uint, limit int) ([]DuelSession, error) {
	sessions := []DuelSession{}
	err := r.DB.Where("user_id = ?", userID).Order("updated_at DESC, id DESC").Limit(limit).Find(&sessions).Error
	return sessions, err
}

// lockSession reads a session FOR UPDATE.
func lockSession(tx *gorm.DB, userID uint, id uuid.UUID) (*DuelSession, error) {
	var s DuelSession
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("user_id = ? AND uuid = ?", userID, id).Take(&s).Error; err != nil {
		return nil, err
	}
	return &s, nil
}

// saveSession stores the state of a session that is in use.
func saveSession(tx *gorm.DB, s *DuelSession, at time.Time) error {
	s.UpdatedAt = at
	updates := map[string]any{"updated_at": at, "finished_at": s.FinishedAt}
	if s.Bracket != nil {
		updates["bracket"] = *s.Bracket
	}
	return tx.Model(&DuelSession{}).Where("id = ?", s.ID).UpdateColumns(updates).Error
}

func (r *DuelRepositoryImpl) SaveBracket(userID uint, id uuid.UUID, mutate SessionMutation) (*DuelSession, error) {
	var out *DuelSession
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		s, err := lockSession(tx, userID, id)
		if err != nil {
			return err
		}
		var match *int
		if err := mutate(s, &match); err != nil {
			return err
		}
		out = s
		return saveSession(tx, s, time.Now())
	})
	return out, err
}

func (r *DuelRepositoryImpl) SessionDuelCounts(sessionIDs []uint) (map[uint]int64, error) {
	out := make(map[uint]int64, len(sessionIDs))
	if len(sessionIDs) == 0 {
		return out, nil
	}
	var rows []struct {
		SessionID uint
		Count     int64
	}
	if err := r.DB.Raw(`SELECT session_id, COUNT(*) AS count FROM duels WHERE session_id = ANY(?) AND `+countedDuelsSQL+` GROUP BY session_id`,
		uintsToInt64Array(sessionIDs)).Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.SessionID] = row.Count
	}
	return out, nil
}

// starRatings reads the user's star ratings of some items (none for the markers).
func starRatings(db *gorm.DB, userID uint, itemType string, ids []uint) (map[uint]float64, error) {
	out := make(map[uint]float64)
	stars, ok := ratingTables[itemType]
	if !ok || len(ids) == 0 {
		return out, nil
	}
	var rows []struct {
		ID     uint
		Rating float64
	}
	if err := db.Raw(`SELECT `+stars.column+` AS id, rating FROM `+stars.table+` WHERE user_id = ? AND `+stars.column+` = ANY(?)`,
		userID, uintsToInt64Array(ids)).Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.ID] = row.Rating
	}
	return out, nil
}

// currentRatings returns the rating rows of two items, seeded from the stars for an item never
// compared (Duels 0).
func currentRatings(tx *gorm.DB, userID uint, itemType string, ids ...uint) (map[uint]*DuelRating, error) {
	var rows []DuelRating
	if err := tx.Where("user_id = ? AND item_type = ? AND item_id = ANY(?)", userID, itemType, uintsToInt64Array(ids)).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make(map[uint]*DuelRating, len(ids))
	for i := range rows {
		out[rows[i].ItemID] = &rows[i]
	}
	if len(out) == len(ids) {
		return out, nil
	}
	stars, err := starRatings(tx, userID, itemType, ids)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		if out[id] == nil {
			seed := glicko.Seed(stars[id])
			out[id] = &DuelRating{UserID: userID, ItemType: itemType, ItemID: id, Rating: seed.Value, Deviation: seed.Deviation}
		}
	}
	return out, nil
}

func (r *DuelRepositoryImpl) Record(a DuelAnswer, mutate SessionMutation) (*DuelOutcome, error) {
	var out DuelOutcome
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		// Two tabs answering at once are counted one after the other
		if err := lockDuels(tx, a.UserID, a.ItemType); err != nil {
			return err
		}
		s, err := lockSession(tx, a.UserID, a.SessionUUID)
		if err != nil {
			return err
		}
		var same []Duel
		if err := tx.Where("user_id = ? AND client_id = ?", a.UserID, a.ClientID).Limit(1).Find(&same).Error; err != nil {
			return err
		}
		if len(same) > 0 {
			out = DuelOutcome{Duel: same[0], Session: *s, Repeated: true}
			return nil
		}
		// Microseconds, as stored: a replay reads the same dates
		now := time.Now().Truncate(time.Microsecond)
		var match *int
		if mutate != nil {
			if err := mutate(s, &match); err != nil {
				return err
			}
		}
		if err := saveSession(tx, s, now); err != nil {
			return err
		}
		ratings, err := currentRatings(tx, a.UserID, a.ItemType, a.LeftID, a.RightID)
		if err != nil {
			return err
		}
		left, right := ratings[a.LeftID], ratings[a.RightID]
		duel := Duel{
			UserID: a.UserID, ItemType: a.ItemType, SessionID: &s.ID, ClientID: a.ClientID,
			LeftID: a.LeftID, RightID: a.RightID, Result: a.Result,
			LeftRating: left.Rating, LeftDeviation: left.Deviation, RightRating: right.Rating, RightDeviation: right.Deviation,
			MatchIndex: match, CreatedAt: now,
		}
		if err := tx.Create(&duel).Error; err != nil {
			return err
		}
		switch {
		case DuelCounts(a.Result):
			applyDuel(left, right, a.Result, now)
			if err := saveDuelRatings(tx, []DuelRating{*left, *right}); err != nil {
				return err
			}
		case a.Result != DuelSkip:
			if err := tx.Exec(`INSERT INTO duel_hidden_items (user_id, item_type, item_id) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`,
				a.UserID, a.ItemType, hiddenItemOf(&duel)).Error; err != nil {
				return err
			}
		}
		out = DuelOutcome{Duel: duel, Session: *s}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// hiddenItemOf is the item a hide answer is about.
func hiddenItemOf(d *Duel) uint {
	if d.Result == DuelHideLeft {
		return d.LeftID
	}
	return d.RightID
}

func (r *DuelRepositoryImpl) Undo(userID uint, session uuid.UUID, duelID uint, mutate SessionMutation) (*DuelOutcome, error) {
	var out DuelOutcome
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		var itemType string
		if err := tx.Raw(`SELECT item_type FROM duel_sessions WHERE user_id = ? AND uuid = ?`, userID, session).Scan(&itemType).Error; err != nil {
			return err
		}
		if itemType == "" {
			return gorm.ErrRecordNotFound
		}
		if err := lockDuels(tx, userID, itemType); err != nil {
			return err
		}
		s, err := lockSession(tx, userID, session)
		if err != nil {
			return err
		}
		var last Duel
		if err := tx.Where("session_id = ?", s.ID).Order("id DESC").Take(&last).Error; err != nil {
			return err
		}
		duel := last
		if duelID != 0 && duelID != last.ID {
			if s.Mode == DuelModeBracket {
				return ErrDuelNotLast
			}
			duel = Duel{}
			if err := tx.Where("session_id = ? AND id = ?", s.ID, duelID).Take(&duel).Error; err != nil {
				return err
			}
		}
		if mutate != nil {
			if err := mutate(s, &duel.MatchIndex); err != nil {
				return err
			}
		}
		if err := saveSession(tx, s, time.Now()); err != nil {
			return err
		}
		out = DuelOutcome{Duel: duel, Session: *s}
		if DuelCounts(duel.Result) {
			return undoCounted(tx, &duel)
		}
		if duel.Result != DuelSkip {
			if err := tx.Exec(`DELETE FROM duel_hidden_items WHERE user_id = ? AND item_type = ? AND item_id = ?`,
				userID, itemType, hiddenItemOf(&duel)).Error; err != nil {
				return err
			}
		}
		return tx.Delete(&Duel{}, duel.ID).Error
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// undoCounted removes a duel that changed the ratings. When neither item was compared since,
// their values before it are put back; else (another tab went on) the ratings are computed
// again without it.
func undoCounted(tx *gorm.DB, d *Duel) error {
	seeds := make(map[uint]glicko.Rating, 2)
	for _, id := range []uint{d.LeftID, d.RightID} {
		seed, ok, err := duelSeed(tx, d.UserID, d.ItemType, id)
		if err != nil {
			return err
		}
		if ok {
			seeds[id] = seed
		}
	}
	var since int64
	if err := tx.Raw(`SELECT COUNT(*) FROM duels WHERE user_id = ? AND item_type = ? AND id > ? AND `+countedDuelsSQL+`
		AND (left_id IN (?, ?) OR right_id IN (?, ?))`, d.UserID, d.ItemType, d.ID, d.LeftID, d.RightID, d.LeftID, d.RightID).Scan(&since).Error; err != nil {
		return err
	}
	if err := tx.Delete(&Duel{}, d.ID).Error; err != nil {
		return err
	}
	if since > 0 {
		return replayDuels(tx, d.UserID, d.ItemType, seeds)
	}
	win, loss, tie := 0, 0, 0
	switch d.Result {
	case DuelLeft:
		win = 1
	case DuelRight:
		loss = 1
	default:
		tie = 1
	}
	for _, side := range []struct {
		id                uint
		rating, deviation float64
		win, loss         int
	}{
		{d.LeftID, d.LeftRating, d.LeftDeviation, win, loss},
		{d.RightID, d.RightRating, d.RightDeviation, loss, win},
	} {
		// The first duel of the item: it was not rated before
		if err := tx.Exec(`DELETE FROM duel_ratings WHERE user_id = ? AND item_type = ? AND item_id = ? AND duels <= 1`,
			d.UserID, d.ItemType, side.id).Error; err != nil {
			return err
		}
		if err := tx.Exec(`UPDATE duel_ratings SET rating = ?, deviation = ?, duels = duels - 1, wins = wins - ?, losses = losses - ?, ties = ties - ?,
				last_duel_at = COALESCE((SELECT created_at FROM duels WHERE user_id = ? AND item_type = ? AND `+countedDuelsSQL+`
					AND (left_id = ? OR right_id = ?) ORDER BY id DESC LIMIT 1), last_duel_at)
			WHERE user_id = ? AND item_type = ? AND item_id = ?`,
			side.rating, side.deviation, side.win, side.loss, tie,
			d.UserID, d.ItemType, side.id, side.id, d.UserID, d.ItemType, side.id).Error; err != nil {
			return err
		}
	}
	return nil
}

func (r *DuelRepositoryImpl) Ratings(userID uint, itemType string, ids []uint) (map[uint]DuelRating, error) {
	out := make(map[uint]DuelRating, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var rows []DuelRating
	if err := r.DB.Where("user_id = ? AND item_type = ? AND item_id = ANY(?)", userID, itemType, uintsToInt64Array(ids)).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.ItemID] = row
	}
	return out, nil
}

func (r *DuelRepositoryImpl) Opponents(userID uint, itemType string, ids []uint) (map[uint]map[uint]int64, error) {
	out := make(map[uint]map[uint]int64, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	arr := uintsToInt64Array(ids)
	var rows []struct {
		Item, Opponent uint
		Last           int64
	}
	// A hide answer says nothing about the pair (the item is hidden anyway)
	if err := r.DB.Raw(`SELECT item, opponent, MAX(CASE WHEN result = 'skip' THEN ?::bigint ELSE id END) AS last FROM (
			SELECT left_id AS item, right_id AS opponent, result, id FROM duels WHERE user_id = ? AND item_type = ? AND left_id = ANY(?)
			UNION ALL
			SELECT right_id, left_id, result, id FROM duels WHERE user_id = ? AND item_type = ? AND right_id = ANY(?)
		) d WHERE result NOT IN ('hide_left', 'hide_right') GROUP BY item, opponent`,
		int64(math.MaxInt64), userID, itemType, arr, userID, itemType, arr).Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		if out[row.Item] == nil {
			out[row.Item] = map[uint]int64{}
		}
		out[row.Item][row.Opponent] = row.Last
	}
	return out, nil
}

func (r *DuelRepositoryImpl) RecentItems(userID uint, itemType string, duels int) ([]uint, error) {
	var rows []Duel
	if err := r.DB.Select("id", "left_id", "right_id").Where("user_id = ? AND item_type = ?", userID, itemType).
		Order("id DESC").Limit(duels).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]uint, 0, 2*len(rows))
	for _, d := range rows {
		out = append(out, d.LeftID, d.RightID)
	}
	return out, nil
}

func (r *DuelRepositoryImpl) CopyGroups(sceneIDs []uint) (map[uint]uint, error) {
	out := make(map[uint]uint)
	if len(sceneIDs) == 0 {
		return out, nil
	}
	// Only the identical members: a group may also chain clips and compilations (partial
	// matches), which are different videos. A dismissed group is not one of duplicates.
	var edges []struct{ A, B uint }
	if err := r.DB.Raw(`SELECT m.scene_id AS a, m.ref_scene_id AS b FROM duplicate_group_members m
		JOIN duplicate_groups g ON g.id = m.group_id AND g.status <> 'dismissed'
		WHERE m.relation = ? AND m.ref_scene_id IS NOT NULL
			AND m.group_id IN (SELECT group_id FROM duplicate_group_members WHERE scene_id = ANY(?))`,
		DuplicateRelationIdentical, uintsToInt64Array(sceneIDs)).Scan(&edges).Error; err != nil {
		return nil, err
	}
	parent := make(map[uint]uint)
	var find func(uint) uint
	find = func(x uint) uint {
		p, ok := parent[x]
		if !ok || p == x {
			return x
		}
		root := find(p)
		parent[x] = root
		return root
	}
	for _, e := range edges {
		a, b := find(e.A), find(e.B)
		if a != b {
			parent[max(a, b)] = min(a, b)
		}
	}
	size := make(map[uint]int)
	for _, id := range sceneIDs {
		size[find(id)]++
	}
	for _, id := range sceneIDs {
		if root := find(id); size[root] > 1 {
			out[id] = root
		}
	}
	return out, nil
}

func (r *DuelRepositoryImpl) Hidden(userID uint, itemType string, ids []uint) (map[uint]bool, error) {
	out := map[uint]bool{}
	var hidden []uint
	if err := r.DB.Raw(`SELECT item_id FROM duel_hidden_items WHERE user_id = ? AND item_type = ? AND item_id = ANY(?)`,
		userID, itemType, uintsToInt64Array(ids)).Scan(&hidden).Error; err != nil {
		return nil, err
	}
	for _, id := range hidden {
		out[id] = true
	}
	return out, nil
}

func (r *DuelRepositoryImpl) HiddenItems(userID uint, itemType string) ([]uint, error) {
	ids := []uint{}
	err := r.DB.Raw(`SELECT item_id FROM duel_hidden_items WHERE user_id = ? AND item_type = ? ORDER BY created_at DESC, item_id DESC`,
		userID, itemType).Scan(&ids).Error
	return ids, err
}

func (r *DuelRepositoryImpl) Unhide(userID uint, itemType string, itemID uint) error {
	return r.DB.Exec(`DELETE FROM duel_hidden_items WHERE user_id = ? AND item_type = ? AND item_id = ?`, userID, itemType, itemID).Error
}

// rankingSQL is the ranking of a user (CTE "ranked") and its arguments.
func rankingSQL(userID uint, itemType string, ids []uint, rel Reliability) (string, []any) {
	live, liveArgs := liveRankedSQL(itemType, "x", userID)
	args := []any{rel.MinDuels, rel.MaxDeviation, userID, itemType}
	only := ""
	if ids != nil {
		only = " AND r.item_id = ANY(?)"
		args = append(args, uintsToInt64Array(ids))
	}
	args = append(args, liveArgs...)
	return `WITH live AS (
			SELECT r.item_id, r.rating, r.deviation, r.duels, r.wins, r.losses, r.ties, r.last_duel_at, (r.duels >= ? AND r.deviation <= ?) AS reliable
			FROM duel_ratings r JOIN ` + rankedTables[itemType] + ` x ON x.id = r.item_id
			WHERE r.user_id = ? AND r.item_type = ?` + only + ` AND ` + live + `
		), ranked AS (
			SELECT live.*, CASE WHEN reliable THEN RANK() OVER (PARTITION BY reliable ORDER BY rating DESC) END AS rank,
				COUNT(*) FILTER (WHERE reliable) OVER () AS reliable_total
			FROM live
		) `, args
}

func (r *DuelRepositoryImpl) Ranking(userID uint, itemType string, ids []uint, rel Reliability, onlyReliable bool, offset, limit int) ([]RankedItem, error) {
	sql, args := rankingSQL(userID, itemType, ids, rel)
	args = append(args, onlyReliable, limit, offset)
	rows := []RankedItem{}
	err := r.DB.Raw(sql+`SELECT *, COUNT(*) OVER () AS total FROM ranked WHERE reliable OR NOT ? ORDER BY reliable DESC, rating DESC, item_id LIMIT ? OFFSET ?`, args...).
		Scan(&rows).Error
	return rows, err
}

func (r *DuelRepositoryImpl) RankOf(userID uint, itemType string, itemID uint, rel Reliability) (*RankedItem, error) {
	// Most items were never compared: answer them without reading the ranking
	rated, err := r.Ratings(userID, itemType, []uint{itemID})
	if err != nil || len(rated) == 0 {
		return nil, err
	}
	sql, args := rankingSQL(userID, itemType, nil, rel)
	var rows []RankedItem
	if err := r.DB.Raw(sql+`SELECT * FROM ranked WHERE item_id = ?`, append(args, itemID)...).Scan(&rows).Error; err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}

func (r *DuelRepositoryImpl) ApplyRatings(userID uint, itemType string, changes []RatingChange) ([]uint, error) {
	stars, ok := ratingTables[itemType]
	if !ok {
		return nil, fmt.Errorf("items of type %q have no star rating", itemType)
	}
	var applied []uint
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		for _, c := range changes {
			var ids []uint
			var err error
			if c.Expected == 0 {
				err = tx.Raw(`INSERT INTO `+stars.table+` (user_id, `+stars.column+`, rating) VALUES (?, ?, ?)
					ON CONFLICT (user_id, `+stars.column+`) DO NOTHING RETURNING `+stars.column, userID, c.ItemID, c.Rating).Scan(&ids).Error
			} else {
				err = tx.Raw(`UPDATE `+stars.table+` SET rating = ?, updated_at = NOW()
					WHERE user_id = ? AND `+stars.column+` = ? AND rating = ?::numeric RETURNING `+stars.column, c.Rating, userID, c.ItemID, c.Expected).Scan(&ids).Error
			}
			if err != nil {
				return err
			}
			applied = append(applied, ids...)
		}
		return nil
	})
	return applied, err
}

// Ensure DuelRepositoryImpl implements DuelRepository
var _ DuelRepository = (*DuelRepositoryImpl)(nil)
