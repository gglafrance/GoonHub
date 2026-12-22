package swipe

import (
	"github.com/google/uuid"
	"go.uber.org/zap"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
)

const (
	defaultDeckPage = 10
	maxDeckPage     = 50
)

// Deck gives the next cards of the user, in their own order: the ones they have not voted on
// whose scene can still be watched. None once the session is over.
func (s *Service) Deck(a Actor, id uuid.UUID, limit int) (*DeckView, error) {
	sess, me, err := s.joinedSession(a.ID, id)
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = defaultDeckPage
	}
	limit = min(limit, maxDeckPage)
	progress, err := s.progress(sess.ID)
	if err != nil {
		return nil, err
	}
	out := &DeckView{Cards: []SceneCard{}, Voted: progress.Voted[a.ID], Total: progress.Total}
	if out.LastVote, err = s.lastVote(sess.ID, a.ID); err != nil {
		return nil, err
	}
	if !sess.Running(s.now()) {
		return out, nil
	}
	cards, err := s.repo.Remaining(sess.ID, a.ID)
	if err != nil {
		return nil, internalErr("failed to read the deck", err)
	}
	out.Remaining = len(cards)
	next := cardOrder(cards, me.Seed)
	next = next[:min(limit, len(next))]
	rows, err := s.repo.SceneRows(next)
	if err != nil {
		return nil, internalErr("failed to read the cards", err)
	}
	for _, sceneID := range next {
		if row, ok := rows[sceneID]; ok {
			out.Cards = append(out.Cards, toSceneCard(row))
		}
	}
	return out, nil
}

func (s *Service) lastVote(sessionID, userID uint) (*LastVote, error) {
	v, err := s.repo.LastVote(sessionID, userID)
	if err != nil {
		return nil, internalErr("failed to read the last vote", err)
	}
	if v == nil {
		return nil, nil
	}
	matches, err := s.repo.Matches(sessionID, userID)
	if err != nil {
		return nil, internalErr("failed to read the matches", err)
	}
	out := &LastVote{SceneID: v.SceneID, Vote: voteNames[v.Vote], Undoable: true}
	for _, m := range matches {
		if m.SceneID == v.SceneID {
			out.Undoable = false
		}
	}
	return out, nil
}

func (s *Service) progress(sessionID uint) (data.SwipeProgress, error) {
	p, err := s.repo.Progress([]uint{sessionID})
	if err != nil {
		return data.SwipeProgress{}, internalErr("failed to read the progress", err)
	}
	return p[sessionID], nil
}

// Vote records the vote of a member on a card. Sending the same vote again (a retry after a
// network error) changes nothing and announces nothing.
func (s *Service) Vote(a Actor, id uuid.UUID, sceneID uint, vote int) (*VoteView, error) {
	sess, _, err := s.joinedSession(a.ID, id)
	if err != nil {
		return nil, err
	}
	res, err := s.repo.Vote(sess.ID, a.ID, sceneID, vote, s.now())
	if err != nil {
		return nil, mapErr(err, "failed to record the vote")
	}
	p, err := s.progress(sess.ID)
	if err != nil {
		return nil, err
	}
	out := &VoteView{Changed: res.Changed, Matches: p.Matches, Voted: p.Voted[a.ID], Total: p.Total}
	if res.Matched && vote != data.SwipeVoteNo {
		rows, err := s.repo.SceneRows([]uint{sceneID})
		if err != nil {
			s.logger.Warn("Failed to read a matched scene", zap.Uint("scene_id", sceneID), zap.Error(err))
		} else if row, ok := rows[sceneID]; ok {
			card := toSceneCard(row)
			out.Match = &card
		}
	}
	if !res.Changed {
		return out, nil
	}
	members, err := s.members(sess.ID)
	if err != nil {
		// The vote is recorded: the others will see it when they reload
		s.logger.Warn("Failed to announce a vote", zap.String("session", id.String()), zap.Error(err))
		return out, nil
	}
	s.notifyProgress(id, members, a.ID, p)
	if res.NewMatch {
		s.notifyMatches(sess, members, []uint{sceneID}, p.Matches)
	}
	return out, nil
}

// Undo takes back the last vote of a member, on the given card. Already undone (a retry): the
// same answer, with undone false.
func (s *Service) Undo(a Actor, id uuid.UUID, sceneID uint) (*UndoView, error) {
	sess, _, err := s.joinedSession(a.ID, id)
	if err != nil {
		return nil, err
	}
	undone, err := s.repo.Undo(sess.ID, a.ID, sceneID, s.now())
	if err != nil {
		return nil, mapErr(err, "failed to undo the vote")
	}
	p, err := s.progress(sess.ID)
	if err != nil {
		return nil, err
	}
	out := &UndoView{Undone: undone, Voted: p.Voted[a.ID], Total: p.Total}
	rows, err := s.repo.SceneRows([]uint{sceneID})
	if err != nil {
		return nil, internalErr("failed to read the card", err)
	}
	if row, ok := rows[sceneID]; ok {
		card := toSceneCard(row)
		out.Card = &card
	}
	if undone {
		if members, err := s.members(sess.ID); err == nil {
			s.notifyProgress(id, members, a.ID, p)
		}
	}
	return out, nil
}

// Matches gives the matches of a session, the super liked ones first.
func (s *Service) Matches(a Actor, id uuid.UUID) ([]MatchView, error) {
	sess, _, err := s.joinedSession(a.ID, id)
	if err != nil {
		return nil, err
	}
	rows, err := s.repo.Matches(sess.ID, a.ID)
	if err != nil {
		return nil, internalErr("failed to read the matches", err)
	}
	ids := make([]uint, len(rows))
	for i, r := range rows {
		ids[i] = r.SceneID
	}
	scenes, err := s.repo.SceneRows(ids)
	if err != nil {
		return nil, internalErr("failed to read the matches", err)
	}
	out := make([]MatchView, 0, len(rows))
	for _, r := range rows {
		scene, ok := scenes[r.SceneID]
		if !ok {
			continue
		}
		v := MatchView{Scene: toSceneCard(scene), MatchedAt: r.MatchedAt, Super: r.Super}
		if r.MyVote != nil {
			v.MyVote = voteNames[*r.MyVote]
		}
		out = append(out, v)
	}
	return out, nil
}

// matchedIDs gives the scenes of the matches, ranked; with only, those of them.
func (s *Service) matchedIDs(sess *data.SwipeSession, userID uint, only []uint) ([]uint, error) {
	rows, err := s.repo.Matches(sess.ID, userID)
	if err != nil {
		return nil, internalErr("failed to read the matches", err)
	}
	wanted := make(map[uint]bool, len(only))
	for _, id := range only {
		wanted[id] = true
	}
	ids := make([]uint, 0, len(rows))
	for _, r := range rows {
		if len(only) == 0 || wanted[r.SceneID] {
			ids = append(ids, r.SceneID)
		}
	}
	if len(ids) == 0 {
		return nil, apperrors.ErrSwipeNoMatches
	}
	return ids, nil
}
