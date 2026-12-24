package data

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Errors of the Swipe Match repository, mapped to API errors by the service.
var (
	ErrSwipeActiveLimit   = errors.New("too many running sessions")
	ErrSwipeEnded         = errors.New("the session is over")
	ErrSwipeNotMember     = errors.New("not a member of the session")
	ErrSwipeNotInDeck     = errors.New("the scene is not in the deck")
	ErrSwipeSceneGone     = errors.New("the scene is no longer available")
	ErrSwipeAlreadyVoted  = errors.New("already voted differently on this scene")
	ErrSwipeNotLastVote   = errors.New("not the last vote")
	ErrSwipeMatchFinal    = errors.New("the scene is a match")
	ErrSwipeMembersFull   = errors.New("too many members")
	ErrSwipeAlreadyMember = errors.New("already a member")
)

// SwipeRepository stores the Swipe Match sessions (docs/SWIPE_MATCH.md).
//
// Locks, always taken in this order: the session row (shared by the votes, exclusive for what
// changes its members, deck or status), the member's own row (one vote of a user at a time),
// then the card row (the votes of all the members on a card run one after the other). The vote
// that completes a match therefore sees every vote before it, and exactly one creates it.
type SwipeRepository interface {
	// GetSettings returns the instance settings (the defaults when none is stored).
	GetSettings() (*SwipeSettings, error)
	SaveSettings(s *SwipeSettings) error

	// Create inserts a session with its members and its deck. ErrSwipeActiveLimit when the
	// creator already has maxActive running sessions (concurrent creations are serialized).
	Create(s *SwipeSession, members []SwipeParticipant, sceneIDs []uint, maxActive int, now time.Time) error
	// Get returns a session (gorm.ErrRecordNotFound when unknown).
	Get(id uuid.UUID) (*SwipeSession, error)
	// ListForUser returns the sessions the user is invited to or a member of: the running ones
	// first, then the most recent.
	ListForUser(userID uint, limit int) ([]SwipeSession, error)
	// Members returns the current members (invited, joined) of the sessions, the creator first.
	Members(sessionIDs []uint) (map[uint][]SwipeMember, error)
	// Member returns the member row of a user, nil when they are not a current member.
	Member(sessionID, userID uint) (*SwipeParticipant, error)
	// Progress counts the cards, votes and matches of the sessions, live scenes only.
	Progress(sessionIDs []uint) (map[uint]SwipeProgress, error)
	// CountInvitations counts the pending invitations of a user to running sessions.
	CountInvitations(userID uint, now time.Time) (int64, error)

	// Remaining returns the cards of the deck the user has not voted on, live scenes only.
	Remaining(sessionID, userID uint) ([]SwipeCardRef, error)
	// DeckSceneIDs returns every scene of the deck.
	DeckSceneIDs(sessionID uint) ([]uint, error)
	// LastVote returns the last vote of a user (nil: none).
	LastVote(sessionID, userID uint) (*SwipeVote, error)
	// SceneRows returns what the cards of the scenes show (live scenes only).
	SceneRows(ids []uint) (map[uint]SwipeSceneRow, error)
	// Matches returns the matches of the session as the user sees them (live scenes only), the
	// super liked ones first.
	Matches(sessionID, userID uint) ([]SwipeMatchRow, error)

	// Vote records a vote of a joined member and creates the match it completes. The same vote
	// again changes nothing; a different one is refused (ErrSwipeAlreadyVoted: undo it first).
	Vote(sessionID, userID, sceneID uint, vote int, now time.Time) (*SwipeVoteResult, error)
	// Undo removes the last vote of the user, which must be on the scene. False when there is
	// no vote on it (already undone). ErrSwipeMatchFinal when the scene is a match.
	Undo(sessionID, userID, sceneID uint, now time.Time) (bool, error)

	// AddMembers invites users (again, for those who left). ErrSwipeMembersFull above maxMembers,
	// ErrSwipeAlreadyMember when one of them is a current member.
	AddMembers(sessionID uint, members []SwipeParticipant, maxMembers int, now time.Time) error
	// Join accepts the invitation of a user (false: they had already joined).
	Join(sessionID, userID uint, now time.Time) (bool, error)
	// Leave removes a current member, then looks for the matches the remaining ones agree on;
	// the session ends when fewer than two are left.
	Leave(sessionID, userID uint, now time.Time) (*SwipeLeaveResult, error)
	// Extend adds cards at the end of the deck, up to maxCards cards; returns how many were added.
	Extend(sessionID uint, sceneIDs []uint, maxCards int, now time.Time) (int, error)
	// End closes a running session (false: it was already over).
	End(sessionID uint, reason string, now time.Time) (bool, error)
	Delete(sessionID uint) error
	SetRoom(sessionID uint, lobby uuid.UUID, userID uint) error
	// SessionsBetween returns the running sessions one of the two users created and the other
	// is a current member of.
	SessionsBetween(a, b uint) ([]SwipeSession, error)
	// EndDue closes the sessions past their expiry, and those left with fewer than two members
	// (deleted accounts), and returns them.
	EndDue(now time.Time) ([]SwipeSession, error)
	// PurgeEnded deletes the sessions ended before the given time.
	PurgeEnded(before time.Time) (int64, error)

	// RandomScenes draws up to n live scenes matching the query.
	RandomScenes(q SwipePoolQuery, n int) ([]uint, error)
	// FilterScenes keeps the live scenes matching the query, in the order of ids.
	FilterScenes(ids []uint, q SwipePoolQuery) ([]uint, error)
	// IdenticalLinks returns the pairs of near-identical scenes (duplicate groups, relation
	// identical) around the scenes.
	IdenticalLinks(ids []uint) ([][2]uint, error)
}

// swipeLockClass is the high half of the advisory lock key taken while creating a session (the
// low half is the user ID).
const swipeLockClass int64 = 0x5357

type SwipeRepositoryImpl struct {
	DB *gorm.DB
}

func NewSwipeRepository(db *gorm.DB) *SwipeRepositoryImpl {
	return &SwipeRepositoryImpl{DB: db}
}

func (r *SwipeRepositoryImpl) GetSettings() (*SwipeSettings, error) {
	var row SwipeSettings
	if err := r.DB.Where("id = ?", 1).Take(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			def := DefaultSwipeSettings()
			return &def, nil
		}
		return nil, fmt.Errorf("failed to read the swipe settings: %w", err)
	}
	return &row, nil
}

func (r *SwipeRepositoryImpl) SaveSettings(s *SwipeSettings) error {
	row := *s
	row.ID = 1
	row.UpdatedAt = time.Now()
	return r.DB.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "id"}},
		DoUpdates: clause.AssignmentColumns([]string{"enabled", "max_participants", "max_deck_size", "default_deck_size",
			"default_min_duration", "session_lifetime_hours", "max_active_sessions", "retention_days", "updated_by", "updated_at"}),
	}).Create(&row).Error
}

func (r *SwipeRepositoryImpl) Create(s *SwipeSession, members []SwipeParticipant, sceneIDs []uint, maxActive int, now time.Time) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(?::bigint)", swipeLockClass<<32|int64(s.CreatorID)).Error; err != nil {
			return err
		}
		if maxActive > 0 {
			var count int64
			if err := tx.Model(&SwipeSession{}).
				Where("creator_id = ? AND status = ? AND expires_at > ?", s.CreatorID, SwipeSessionActive, now).
				Count(&count).Error; err != nil {
				return err
			}
			if count >= int64(maxActive) {
				return ErrSwipeActiveLimit
			}
		}
		if s.UUID == uuid.Nil {
			s.UUID = uuid.New()
		}
		s.Status = SwipeSessionActive
		if err := tx.Create(s).Error; err != nil {
			return err
		}
		for i := range members {
			members[i].SessionID = s.ID
		}
		if err := tx.Create(&members).Error; err != nil {
			return err
		}
		return insertSwipeCards(tx, s.ID, sceneIDs, 0)
	})
}

// insertSwipeCards adds the scenes to a deck (scenes deleted meanwhile and those already there
// are skipped).
func insertSwipeCards(tx *gorm.DB, sessionID uint, sceneIDs []uint, batch int) error {
	return tx.Exec(`INSERT INTO swipe_cards (session_id, scene_id, batch)
		SELECT ?, s.id, ? FROM scenes s WHERE s.id = ANY(?::bigint[]) AND s.deleted_at IS NULL AND s.trashed_at IS NULL
		ON CONFLICT DO NOTHING`, sessionID, batch, toInt64s(sceneIDs)).Error
}

func (r *SwipeRepositoryImpl) Get(id uuid.UUID) (*SwipeSession, error) {
	var s SwipeSession
	if err := r.DB.Where("uuid = ?", id).Take(&s).Error; err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *SwipeRepositoryImpl) ListForUser(userID uint, limit int) ([]SwipeSession, error) {
	out := []SwipeSession{}
	err := r.DB.Where(`id IN (SELECT p.session_id FROM swipe_participants p WHERE p.user_id = ? AND p.status IN ?)`,
		userID, []string{SwipeMemberInvited, SwipeMemberJoined}).
		Order("(status = 'active' AND expires_at > NOW()) DESC, created_at DESC, id DESC").Limit(limit).Find(&out).Error
	return out, err
}

func (r *SwipeRepositoryImpl) Members(sessionIDs []uint) (map[uint][]SwipeMember, error) {
	out := make(map[uint][]SwipeMember, len(sessionIDs))
	if len(sessionIDs) == 0 {
		return out, nil
	}
	var rows []SwipeMember
	if err := r.DB.Raw(`SELECT p.session_id, p.user_id, p.status, p.seed, p.joined_at, u.username,
			COALESCE(up.display_name, '') AS display_name, COALESCE(up.avatar_version, 0) AS avatar_version
		FROM swipe_participants p
		JOIN swipe_sessions s ON s.id = p.session_id
		JOIN users u ON u.id = p.user_id
		LEFT JOIN user_profiles up ON up.user_id = u.id
		WHERE p.session_id IN ? AND p.status IN ('invited', 'joined')
		ORDER BY p.session_id, (p.user_id = s.creator_id) DESC, p.invited_at, p.user_id`, sessionIDs).Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, m := range rows {
		out[m.SessionID] = append(out[m.SessionID], m)
	}
	return out, nil
}

func (r *SwipeRepositoryImpl) Member(sessionID, userID uint) (*SwipeParticipant, error) {
	var p SwipeParticipant
	err := r.DB.Where("session_id = ? AND user_id = ? AND status IN ?", sessionID, userID,
		[]string{SwipeMemberInvited, SwipeMemberJoined}).Take(&p).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *SwipeRepositoryImpl) Progress(sessionIDs []uint) (map[uint]SwipeProgress, error) {
	out := make(map[uint]SwipeProgress, len(sessionIDs))
	if len(sessionIDs) == 0 {
		return out, nil
	}
	for _, id := range sessionIDs {
		out[id] = SwipeProgress{Voted: map[uint]int{}}
	}
	var totals []struct {
		SessionID uint
		Total     int
		Matches   int
	}
	if err := r.DB.Raw(`SELECT c.session_id, COUNT(*) AS total, COUNT(m.scene_id) AS matches
		FROM swipe_cards c LEFT JOIN swipe_matches m ON m.session_id = c.session_id AND m.scene_id = c.scene_id
		WHERE c.session_id IN ? AND `+liveSceneRefSQL("c.scene_id")+`
		GROUP BY c.session_id`, sessionIDs).Scan(&totals).Error; err != nil {
		return nil, err
	}
	for _, t := range totals {
		p := out[t.SessionID]
		p.Total, p.Matches = t.Total, t.Matches
		out[t.SessionID] = p
	}
	var voted []struct {
		SessionID uint
		UserID    uint
		Voted     int
	}
	if err := r.DB.Raw(`SELECT v.session_id, v.user_id, COUNT(*) AS voted FROM swipe_votes v
		WHERE v.session_id IN ? AND v.user_id IS NOT NULL AND `+liveSceneRefSQL("v.scene_id")+`
		GROUP BY v.session_id, v.user_id`, sessionIDs).Scan(&voted).Error; err != nil {
		return nil, err
	}
	for _, v := range voted {
		out[v.SessionID].Voted[v.UserID] = v.Voted
	}
	return out, nil
}

func (r *SwipeRepositoryImpl) CountInvitations(userID uint, now time.Time) (int64, error) {
	var n int64
	err := r.DB.Raw(`SELECT COUNT(*) FROM swipe_participants p JOIN swipe_sessions s ON s.id = p.session_id
		WHERE p.user_id = ? AND p.status = 'invited' AND s.status = 'active' AND s.expires_at > ?`, userID, now).Scan(&n).Error
	return n, err
}

func (r *SwipeRepositoryImpl) Remaining(sessionID, userID uint) ([]SwipeCardRef, error) {
	out := []SwipeCardRef{}
	err := r.DB.Raw(`SELECT c.scene_id, c.batch FROM swipe_cards c
		WHERE c.session_id = ? AND `+liveSceneRefSQL("c.scene_id")+`
		AND NOT EXISTS (SELECT 1 FROM swipe_votes v WHERE v.session_id = c.session_id AND v.scene_id = c.scene_id AND v.user_id = ?)
		ORDER BY c.batch, c.scene_id`, sessionID, userID).Scan(&out).Error
	return out, err
}

func (r *SwipeRepositoryImpl) DeckSceneIDs(sessionID uint) ([]uint, error) {
	ids := []uint{}
	err := r.DB.Raw(`SELECT scene_id FROM swipe_cards WHERE session_id = ? ORDER BY scene_id`, sessionID).Scan(&ids).Error
	return ids, err
}

func (r *SwipeRepositoryImpl) LastVote(sessionID, userID uint) (*SwipeVote, error) {
	return lastSwipeVote(r.DB, sessionID, userID)
}

func lastSwipeVote(db *gorm.DB, sessionID, userID uint) (*SwipeVote, error) {
	var rows []SwipeVote
	if err := db.Raw(`SELECT id, scene_id, vote FROM swipe_votes WHERE session_id = ? AND user_id = ?
		ORDER BY id DESC LIMIT 1`, sessionID, userID).Scan(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return &rows[0], nil
}

func (r *SwipeRepositoryImpl) SceneRows(ids []uint) (map[uint]SwipeSceneRow, error) {
	ids = uniqueUints(ids)
	out := make(map[uint]SwipeSceneRow, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	arr := toInt64s(ids)
	var rows []SwipeSceneRow
	if err := r.DB.Raw(`SELECT id, COALESCE(title, '') AS title, COALESCE(duration, 0) AS duration, COALESCE(width, 0) AS width,
			COALESCE(height, 0) AS height, COALESCE(thumbnail_path, '') AS thumbnail_path,
			COALESCE(preview_video_path, '') AS preview_video_path, COALESCE(studio, '') AS studio, updated_at
		FROM scenes WHERE id = ANY(?::bigint[]) AND deleted_at IS NULL AND trashed_at IS NULL`, arr).Scan(&rows).Error; err != nil {
		return nil, err
	}
	names := func(sql string) (map[uint][]string, error) {
		var pairs []struct {
			SceneID uint
			Name    string
		}
		if err := r.DB.Raw(sql, arr).Scan(&pairs).Error; err != nil {
			return nil, err
		}
		m := make(map[uint][]string)
		for _, p := range pairs {
			m[p.SceneID] = append(m[p.SceneID], p.Name)
		}
		return m, nil
	}
	tags, err := names(`SELECT st.scene_id, t.name FROM scene_tags st JOIN tags t ON t.id = st.tag_id
		WHERE st.scene_id = ANY(?::bigint[]) ORDER BY st.scene_id, t.name`)
	if err != nil {
		return nil, err
	}
	actors, err := names(`SELECT sa.scene_id, a.name FROM scene_actors sa JOIN actors a ON a.id = sa.actor_id AND a.deleted_at IS NULL
		WHERE sa.scene_id = ANY(?::bigint[]) ORDER BY sa.scene_id, a.name`)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		row.Tags, row.Actors = tags[row.ID], actors[row.ID]
		out[row.ID] = row
	}
	return out, nil
}

func (r *SwipeRepositoryImpl) Matches(sessionID, userID uint) ([]SwipeMatchRow, error) {
	out := []SwipeMatchRow{}
	err := r.DB.Raw(`SELECT m.scene_id, m.matched_at, s.supers > 0 AS super, mine.vote AS my_vote
		FROM swipe_matches m
		CROSS JOIN LATERAL (SELECT COUNT(*) AS supers FROM swipe_votes v
			WHERE v.session_id = m.session_id AND v.scene_id = m.scene_id AND v.vote = 2) s
		LEFT JOIN swipe_votes mine ON mine.session_id = m.session_id AND mine.scene_id = m.scene_id AND mine.user_id = ?
		WHERE m.session_id = ? AND `+liveSceneRefSQL("m.scene_id")+`
		ORDER BY s.supers DESC, m.matched_at, m.scene_id`, userID, sessionID).Scan(&out).Error
	return out, err
}

// lockRunning locks the session row ("SHARE" or "UPDATE") and checks that it still runs.
func lockRunning(tx *gorm.DB, sessionID uint, strength string, now time.Time) (*SwipeSession, error) {
	var s SwipeSession
	if err := tx.Clauses(clause.Locking{Strength: strength}).Where("id = ?", sessionID).Take(&s).Error; err != nil {
		return nil, err
	}
	if !s.Running(now) {
		return nil, ErrSwipeEnded
	}
	return &s, nil
}

// lockVoter locks the member row of a user who joined, so their votes run one at a time.
func lockVoter(tx *gorm.DB, sessionID, userID uint) error {
	var p SwipeParticipant
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("session_id = ? AND user_id = ? AND status = ?", sessionID, userID, SwipeMemberJoined).Take(&p).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrSwipeNotMember
	}
	return err
}

func lockCard(tx *gorm.DB, sessionID, sceneID uint) error {
	var ids []uint
	if err := tx.Raw(`SELECT scene_id FROM swipe_cards WHERE session_id = ? AND scene_id = ? FOR UPDATE`, sessionID, sceneID).Scan(&ids).Error; err != nil {
		return err
	}
	if len(ids) == 0 {
		return ErrSwipeNotInDeck
	}
	return nil
}

func isSwipeMatch(tx *gorm.DB, sessionID, sceneID uint) (bool, error) {
	var n int64
	err := tx.Raw(`SELECT COUNT(*) FROM swipe_matches WHERE session_id = ? AND scene_id = ?`, sessionID, sceneID).Scan(&n).Error
	return n > 0, err
}

func (r *SwipeRepositoryImpl) Vote(sessionID, userID, sceneID uint, vote int, now time.Time) (*SwipeVoteResult, error) {
	res := &SwipeVoteResult{}
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		s, err := lockRunning(tx, sessionID, "SHARE", now)
		if err != nil {
			return err
		}
		if err := lockVoter(tx, sessionID, userID); err != nil {
			return err
		}
		if err := lockCard(tx, sessionID, sceneID); err != nil {
			return err
		}
		if res.Matched, err = isSwipeMatch(tx, sessionID, sceneID); err != nil {
			return err
		}
		var mine []int
		if err := tx.Raw(`SELECT vote FROM swipe_votes WHERE session_id = ? AND scene_id = ? AND user_id = ?`,
			sessionID, sceneID, userID).Scan(&mine).Error; err != nil {
			return err
		}
		if len(mine) > 0 {
			if mine[0] != vote {
				return ErrSwipeAlreadyVoted
			}
			return nil // a retry: already recorded
		}
		var live int64
		if err := tx.Raw(`SELECT COUNT(*) FROM scenes WHERE id = ? AND deleted_at IS NULL AND trashed_at IS NULL`, sceneID).Scan(&live).Error; err != nil {
			return err
		}
		if live == 0 {
			return ErrSwipeSceneGone
		}
		if err := tx.Exec(`INSERT INTO swipe_votes (session_id, scene_id, user_id, vote, created_at) VALUES (?, ?, ?, ?, ?)`,
			sessionID, sceneID, userID, vote, now).Error; err != nil {
			return err
		}
		res.Changed = true
		if res.Matched {
			return nil
		}
		made, err := makeSwipeMatches(tx, s, sceneID, now)
		if err != nil {
			return err
		}
		if len(made) > 0 {
			res.Matched, res.NewMatch = true, true
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// makeSwipeMatches applies the match rule to a card (or, with sceneID 0, to every card of the
// deck) that is not a match yet and records the new matches. The caller holds the lock of the
// card, or the exclusive lock of the session.
func makeSwipeMatches(tx *gorm.DB, s *SwipeSession, sceneID uint, now time.Time) ([]uint, error) {
	var members int
	if err := tx.Raw(`SELECT COUNT(*) FROM swipe_participants WHERE session_id = ? AND status IN ('invited', 'joined')`, s.ID).Scan(&members).Error; err != nil {
		return nil, err
	}
	where, args := "", []any{s.ID}
	if sceneID != 0 {
		where = " AND v.scene_id = ?"
		args = append(args, sceneID)
	}
	var rows []struct {
		SceneID uint
		SwipeTally
	}
	if err := tx.Raw(`SELECT v.scene_id,
			COUNT(*) FILTER (WHERE v.vote > 0 AND p.user_id IS NOT NULL) AS active_yes,
			COUNT(*) FILTER (WHERE v.vote = 0 AND p.user_id IS NOT NULL) AS active_no,
			COUNT(*) FILTER (WHERE v.vote > 0 AND p.user_id IS NULL) AS gone_yes,
			COUNT(*) FILTER (WHERE v.vote = 0 AND p.user_id IS NULL) AS gone_no
		FROM swipe_votes v
		LEFT JOIN swipe_participants p ON p.session_id = v.session_id AND p.user_id = v.user_id AND p.status IN ('invited', 'joined')
		WHERE v.session_id = ?`+where+` AND `+liveSceneRefSQL("v.scene_id")+`
			AND NOT EXISTS (SELECT 1 FROM swipe_matches m WHERE m.session_id = v.session_id AND m.scene_id = v.scene_id)
		GROUP BY v.scene_id ORDER BY v.scene_id`, args...).Scan(&rows).Error; err != nil {
		return nil, err
	}
	var made []uint
	for _, row := range rows {
		if !SwipeIsMatch(s.Rule, members, row.SwipeTally) {
			continue
		}
		res := tx.Exec(`INSERT INTO swipe_matches (session_id, scene_id, matched_at) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`, s.ID, row.SceneID, now)
		if res.Error != nil {
			return nil, res.Error
		}
		if res.RowsAffected > 0 {
			made = append(made, row.SceneID)
		}
	}
	return made, nil
}

func (r *SwipeRepositoryImpl) Undo(sessionID, userID, sceneID uint, now time.Time) (bool, error) {
	undone := false
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		if _, err := lockRunning(tx, sessionID, "SHARE", now); err != nil {
			return err
		}
		if err := lockVoter(tx, sessionID, userID); err != nil {
			return err
		}
		if err := lockCard(tx, sessionID, sceneID); err != nil {
			return err
		}
		last, err := lastSwipeVote(tx, sessionID, userID)
		if err != nil {
			return err
		}
		if last == nil || last.SceneID != sceneID {
			var n int64
			if err := tx.Raw(`SELECT COUNT(*) FROM swipe_votes WHERE session_id = ? AND scene_id = ? AND user_id = ?`,
				sessionID, sceneID, userID).Scan(&n).Error; err != nil {
				return err
			}
			if n > 0 {
				return ErrSwipeNotLastVote
			}
			return nil // already undone
		}
		// A match is final, whatever my vote on it: refusing only when the match depends on it
		// would tell how the others voted
		matched, err := isSwipeMatch(tx, sessionID, sceneID)
		if err != nil {
			return err
		}
		if matched {
			return ErrSwipeMatchFinal
		}
		undone = true
		return tx.Exec(`DELETE FROM swipe_votes WHERE id = ?`, last.ID).Error
	})
	if err != nil {
		return false, err
	}
	return undone, nil
}

func (r *SwipeRepositoryImpl) AddMembers(sessionID uint, members []SwipeParticipant, maxMembers int, now time.Time) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		if _, err := lockRunning(tx, sessionID, "UPDATE", now); err != nil {
			return err
		}
		var current []uint
		if err := tx.Raw(`SELECT user_id FROM swipe_participants WHERE session_id = ? AND status IN ('invited', 'joined')`, sessionID).Scan(&current).Error; err != nil {
			return err
		}
		for _, m := range members {
			for _, id := range current {
				if id == m.UserID {
					return ErrSwipeAlreadyMember
				}
			}
		}
		if maxMembers > 0 && len(current)+len(members) > maxMembers {
			return ErrSwipeMembersFull
		}
		for i := range members {
			members[i].SessionID = sessionID
			members[i].Status = SwipeMemberInvited
		}
		// The seed of a user invited again is kept: same order of the cards
		return tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "session_id"}, {Name: "user_id"}},
			DoUpdates: clause.Assignments(map[string]any{"status": SwipeMemberInvited, "invited_at": now, "joined_at": nil, "left_at": nil}),
		}).Create(&members).Error
	})
}

func (r *SwipeRepositoryImpl) Join(sessionID, userID uint, now time.Time) (bool, error) {
	joined := false
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		if _, err := lockRunning(tx, sessionID, "UPDATE", now); err != nil {
			return err
		}
		res := tx.Exec(`UPDATE swipe_participants SET status = 'joined', joined_at = ? WHERE session_id = ? AND user_id = ? AND status = 'invited'`,
			now, sessionID, userID)
		if res.Error != nil {
			return res.Error
		}
		if joined = res.RowsAffected > 0; joined {
			return nil
		}
		return lockVoter(tx, sessionID, userID) // already joined, or not a member
	})
	return joined && err == nil, err
}

func (r *SwipeRepositoryImpl) Leave(sessionID, userID uint, now time.Time) (*SwipeLeaveResult, error) {
	out := &SwipeLeaveResult{}
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		s, err := lockRunning(tx, sessionID, "UPDATE", now)
		if err != nil && !errors.Is(err, ErrSwipeEnded) {
			return err
		}
		res := tx.Exec(`UPDATE swipe_participants SET status = 'left', left_at = ? WHERE session_id = ? AND user_id = ? AND status IN ('invited', 'joined')`,
			now, sessionID, userID)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrSwipeNotMember
		}
		if s == nil {
			return nil // over already: only gone from their list
		}
		var left int64
		if err := tx.Raw(`SELECT COUNT(*) FROM swipe_participants WHERE session_id = ? AND status IN ('invited', 'joined')`, sessionID).Scan(&left).Error; err != nil {
			return err
		}
		if left < 2 {
			out.Ended = true
			return endSwipeSession(tx, sessionID, SwipeEndAlone, now).Error
		}
		out.NewMatches, err = makeSwipeMatches(tx, s, 0, now)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func endSwipeSession(tx *gorm.DB, sessionID uint, reason string, now time.Time) *gorm.DB {
	return tx.Exec(`UPDATE swipe_sessions SET status = 'ended', end_reason = ?, ended_at = ?, updated_at = ? WHERE id = ? AND status = 'active'`,
		reason, now, now, sessionID)
}

func (r *SwipeRepositoryImpl) Extend(sessionID uint, sceneIDs []uint, maxCards int, now time.Time) (int, error) {
	added := 0
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		if _, err := lockRunning(tx, sessionID, "UPDATE", now); err != nil {
			return err
		}
		var deck struct {
			Cards int
			Batch int
		}
		count := func() error {
			return tx.Raw(`SELECT COUNT(*) AS cards, COALESCE(MAX(batch), 0) AS batch FROM swipe_cards WHERE session_id = ?`, sessionID).Scan(&deck).Error
		}
		if err := count(); err != nil {
			return err
		}
		before := deck.Cards
		if room := max(maxCards-before, 0); len(sceneIDs) > room {
			sceneIDs = sceneIDs[:room]
		}
		if len(sceneIDs) == 0 {
			return nil
		}
		if err := insertSwipeCards(tx, sessionID, sceneIDs, deck.Batch+1); err != nil {
			return err
		}
		if err := count(); err != nil {
			return err
		}
		added = deck.Cards - before
		return tx.Exec(`UPDATE swipe_sessions SET updated_at = ? WHERE id = ?`, now, sessionID).Error
	})
	return added, err
}

func (r *SwipeRepositoryImpl) End(sessionID uint, reason string, now time.Time) (bool, error) {
	res := endSwipeSession(r.DB, sessionID, reason, now)
	return res.RowsAffected > 0, res.Error
}

func (r *SwipeRepositoryImpl) Delete(sessionID uint) error {
	return r.DB.Where("id = ?", sessionID).Delete(&SwipeSession{}).Error
}

func (r *SwipeRepositoryImpl) SetRoom(sessionID uint, lobby uuid.UUID, userID uint) error {
	return r.DB.Exec(`UPDATE swipe_sessions SET room_lobby_uuid = ?, room_user_id = ?, updated_at = NOW() WHERE id = ?`, lobby, userID, sessionID).Error
}

func (r *SwipeRepositoryImpl) SessionsBetween(a, b uint) ([]SwipeSession, error) {
	out := []SwipeSession{}
	err := r.DB.Raw(`SELECT s.* FROM swipe_sessions s
		JOIN swipe_participants p ON p.session_id = s.id AND p.status IN ('invited', 'joined')
		WHERE s.status = 'active' AND ((s.creator_id = ? AND p.user_id = ?) OR (s.creator_id = ? AND p.user_id = ?))
		ORDER BY s.id`, a, b, b, a).Scan(&out).Error
	return out, err
}

func (r *SwipeRepositoryImpl) EndDue(now time.Time) ([]SwipeSession, error) {
	out := []SwipeSession{}
	err := r.DB.Raw(`UPDATE swipe_sessions s SET status = 'ended', ended_at = ?, updated_at = ?,
			end_reason = CASE WHEN s.expires_at <= ? THEN 'expired' ELSE 'alone' END
		WHERE s.status = 'active' AND (s.expires_at <= ? OR (SELECT COUNT(*) FROM swipe_participants p
			WHERE p.session_id = s.id AND p.status IN ('invited', 'joined')) < 2)
		RETURNING s.*`, now, now, now, now).Scan(&out).Error
	return out, err
}

func (r *SwipeRepositoryImpl) PurgeEnded(before time.Time) (int64, error) {
	res := r.DB.Where("status = ? AND ended_at < ?", SwipeSessionEnded, before).Delete(&SwipeSession{})
	return res.RowsAffected, res.Error
}

// swipePoolSQL is the WHERE part of the pool queries: scenes that can be shown (the predicate
// of the partial index idx_scenes_visible) matching the query.
func swipePoolSQL(q SwipePoolQuery) (string, []any) {
	var b strings.Builder
	b.WriteString(visibleScenesSQL)
	var args []any
	if q.MinDuration > 0 {
		b.WriteString(" AND scenes.duration >= ?")
		args = append(args, q.MinDuration)
	}
	if q.MaxDuration > 0 {
		b.WriteString(" AND scenes.duration <= ?")
		args = append(args, q.MaxDuration)
	}
	if len(q.Exclude) > 0 {
		b.WriteString(" AND NOT (scenes.id = ANY(?::bigint[]))")
		args = append(args, toInt64s(q.Exclude))
	}
	if len(q.UnwatchedBy) > 0 {
		b.WriteString(" AND NOT EXISTS (SELECT 1 FROM user_scene_watches w WHERE w.scene_id = scenes.id AND w.user_id = ANY(?::bigint[]))")
		args = append(args, toInt64s(q.UnwatchedBy))
	}
	return b.String(), args
}

const (
	swipeProbeRounds = 3
	swipeProbeMin    = 400
	swipeProbeFactor = 6
)

func (r *SwipeRepositoryImpl) RandomScenes(q SwipePoolQuery, n int) ([]uint, error) {
	if n <= 0 {
		return []uint{}, nil
	}
	where, args := swipePoolSQL(q)
	var bounds struct{ Lo, Hi int64 }
	if err := r.DB.Raw(`SELECT COALESCE(MIN(id), 0) AS lo, COALESCE(MAX(id), 0) AS hi FROM scenes WHERE ` + visibleScenesSQL).Scan(&bounds).Error; err != nil {
		return nil, fmt.Errorf("swipe id range: %w", err)
	}
	if bounds.Hi == 0 {
		return []uint{}, nil
	}
	// Random IDs looked up by primary key: every scene has the same chance, and only a few
	// hundred rows are read whatever the size of the library
	seen := make(map[uint]bool, n)
	out := make([]uint, 0, n)
	probe := max(n*swipeProbeFactor, swipeProbeMin)
	for round := 0; round < swipeProbeRounds && len(out) < n; round++ {
		rank := make(map[uint]int, probe)
		ids := make([]uint, 0, probe)
		for i := 0; i < probe; i++ {
			id := uint(bounds.Lo + rand.Int64N(bounds.Hi-bounds.Lo+1))
			if _, dup := rank[id]; !dup && !seen[id] {
				rank[id] = i
				ids = append(ids, id)
			}
		}
		var found []uint
		if err := r.DB.Raw(`SELECT scenes.id FROM scenes WHERE scenes.id = ANY(?::bigint[]) AND `+where,
			append([]any{toInt64s(ids)}, args...)...).Scan(&found).Error; err != nil {
			return nil, fmt.Errorf("swipe random scenes: %w", err)
		}
		sort.Slice(found, func(i, j int) bool { return rank[found[i]] < rank[found[j]] })
		for _, id := range found {
			if len(out) < n {
				seen[id] = true
				out = append(out, id)
			}
		}
	}
	if len(out) >= n {
		return out, nil
	}
	// Few scenes match: draw among all of them (one read of the visible scenes index)
	out = []uint{}
	if err := r.DB.Raw(`SELECT scenes.id FROM scenes WHERE `+where+` ORDER BY random() LIMIT ?`, append(args, n)...).Scan(&out).Error; err != nil {
		return nil, fmt.Errorf("swipe scenes: %w", err)
	}
	return out, nil
}

func (r *SwipeRepositoryImpl) FilterScenes(ids []uint, q SwipePoolQuery) ([]uint, error) {
	ids = uniqueUints(ids)
	out := make([]uint, 0, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	where, args := swipePoolSQL(q)
	var found []uint
	if err := r.DB.Raw(`SELECT scenes.id FROM scenes WHERE scenes.id = ANY(?::bigint[]) AND `+where,
		append([]any{toInt64s(ids)}, args...)...).Scan(&found).Error; err != nil {
		return nil, fmt.Errorf("swipe filter scenes: %w", err)
	}
	keep := make(map[uint]bool, len(found))
	for _, id := range found {
		keep[id] = true
	}
	for _, id := range ids {
		if keep[id] {
			out = append(out, id)
		}
	}
	return out, nil
}

func (r *SwipeRepositoryImpl) IdenticalLinks(ids []uint) ([][2]uint, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var rows []struct {
		SceneID    uint
		RefSceneID uint
	}
	// Every identical link of the groups of these scenes: two scenes may be linked through a
	// third one that is not in the deck
	if err := r.DB.Raw(`SELECT m.scene_id, m.ref_scene_id FROM duplicate_group_members m
		WHERE m.relation = 'identical' AND m.ref_scene_id IS NOT NULL
		AND m.group_id IN (SELECT g.group_id FROM duplicate_group_members g WHERE g.scene_id = ANY(?::bigint[]))`,
		toInt64s(uniqueUints(ids))).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("swipe identical scenes: %w", err)
	}
	out := make([][2]uint, len(rows))
	for i, row := range rows {
		out[i] = [2]uint{row.SceneID, row.RefSceneID}
	}
	return out, nil
}
