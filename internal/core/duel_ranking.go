package core

import (
	"math"

	"go.uber.org/zap"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
)

// The ranking the duels give (docs/DUELS.md, "Ranking"), the items never shown again, and the
// conversion of a ranking into star ratings.

const (
	// ratingsScanMax is the most ranked items a conversion spreads over the stars
	ratingsScanMax = 20000
	// ratingsPreviewMax is the most changes previewed, then applied, at once
	ratingsPreviewMax = 500
)

// RankingEntry is an item of the ranking with its card.
type RankingEntry struct {
	data.RankedItem
	Card data.ItemCard
}

// RankingPage is a page of the ranking.
type RankingPage struct {
	Items         []RankingEntry
	Total         int64
	ReliableTotal int
}

func checkRankedType(itemType string) error {
	if !data.ValidRankedType(itemType) {
		return apperrors.NewValidationErrorWithField("type", "the type is scene, actor, studio or marker")
	}
	return nil
}

// Ranking lists the items the user compared, the reliable ones first.
func (s *DuelService) Ranking(viewer *UserAccess, itemType string, onlyReliable bool, page, limit int) (*RankingPage, error) {
	settings, err := s.enabled()
	if err != nil {
		return nil, err
	}
	if err := checkRankedType(itemType); err != nil {
		return nil, err
	}
	limit = max(1, min(limit, rankingPageMax))
	page = max(1, page)
	rows, err := s.repo.Ranking(viewer.UserID, itemType, nil, settings.Reliability(), onlyReliable, (page-1)*limit, limit)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the ranking", err)
	}
	out := &RankingPage{Items: make([]RankingEntry, 0, len(rows))}
	ids := make([]uint, len(rows))
	for i, row := range rows {
		ids[i], out.Total, out.ReliableTotal = row.ItemID, row.Total, row.ReliableTotal
	}
	cards, err := s.repo.ItemCards(viewer.UserID, itemType, ids, false)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the items", err)
	}
	for _, row := range rows {
		if card, ok := cards[row.ItemID]; ok {
			out.Items = append(out.Items, RankingEntry{RankedItem: row, Card: card})
		}
	}
	return out, nil
}

// Rank returns the place of one item, nil when it was never compared (or the duels are off).
func (s *DuelService) Rank(viewer *UserAccess, itemType string, itemID uint) (*data.RankedItem, error) {
	settings, err := s.enabled()
	if err != nil {
		return nil, err
	}
	if err := checkRankedType(itemType); err != nil {
		return nil, err
	}
	row, err := s.repo.RankOf(viewer.UserID, itemType, itemID, settings.Reliability())
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the rank", err)
	}
	return row, nil
}

// Hidden lists the items never shown again, last hidden first.
func (s *DuelService) Hidden(viewer *UserAccess, itemType string) ([]data.ItemCard, error) {
	if err := checkRankedType(itemType); err != nil {
		return nil, err
	}
	ids, err := s.repo.HiddenItems(viewer.UserID, itemType)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the hidden items", err)
	}
	cards, err := s.repo.ItemCards(viewer.UserID, itemType, ids, false)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the items", err)
	}
	out := make([]data.ItemCard, 0, len(ids))
	for _, id := range ids {
		if card, ok := cards[id]; ok {
			out = append(out, card)
		}
	}
	return out, nil
}

// Unhide lets an item be shown again.
func (s *DuelService) Unhide(viewer *UserAccess, itemType string, itemID uint) error {
	if err := checkRankedType(itemType); err != nil {
		return err
	}
	if err := s.repo.Unhide(viewer.UserID, itemType, itemID); err != nil {
		return apperrors.NewInternalError("failed to show the item again", err)
	}
	return nil
}

// RatingsInput chooses how a ranking becomes star ratings.
type RatingsInput struct {
	// Min and Max are the stars of the last and of the first item (0.5 to 5)
	Min float64
	Max float64
	// Overwrite also changes the items already rated
	Overwrite bool
}

// RatingProposal is a star rating the conversion would set.
type RatingProposal struct {
	Card    data.ItemCard
	Rank    int
	Current float64
	Rating  float64
}

// RatingsPreview is what a conversion would do; nothing is written.
type RatingsPreview struct {
	Changes []RatingProposal
	// TotalChanges counts them all, Changes stops at ratingsPreviewMax (apply, then ask again)
	TotalChanges int
	// Ranked items, and those among them left alone: already rated (Overwrite off), or already
	// at that rating
	Ranked    int
	KeptRated int
	Unchanged int
}

func validStars(v float64) bool {
	return v >= 0.5 && v <= 5 && v*2 == math.Trunc(v*2)
}

// starsForPlace spreads n ranked items evenly over the half stars between low and high: each
// value gets about the same number of items, the first ones the highest.
func starsForPlace(place, n int, low, high float64) float64 {
	steps := int(math.Round((high-low)*2)) + 1
	if n <= 0 || steps <= 1 {
		return high
	}
	return high - float64(place*steps/n)/2
}

// PreviewRatings computes the star ratings the ranking of a type would give.
func (s *DuelService) PreviewRatings(viewer *UserAccess, itemType string, in RatingsInput) (*RatingsPreview, error) {
	settings, err := s.enabled()
	if err != nil {
		return nil, err
	}
	if err := checkRankedType(itemType); err != nil {
		return nil, err
	}
	if !data.HasStarRatings(itemType) {
		return nil, apperrors.NewValidationErrorWithField("type", "markers have no star rating")
	}
	if !validStars(in.Min) || !validStars(in.Max) || in.Min > in.Max {
		return nil, apperrors.NewValidationErrorWithField("min", "the stars go from 0.5 to 5 by halves, the lowest first")
	}
	rows, err := s.repo.Ranking(viewer.UserID, itemType, nil, settings.Reliability(), true, 0, ratingsScanMax)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the ranking", err)
	}
	ids := make([]uint, len(rows))
	for i, row := range rows {
		ids[i] = row.ItemID
	}
	stars, err := s.repo.StarRatings(viewer.UserID, itemType, ids)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the ratings", err)
	}
	out := &RatingsPreview{Ranked: len(rows), Changes: []RatingProposal{}}
	var shown []uint
	for i, id := range ids {
		current, rating := stars[id], starsForPlace(i, len(ids), in.Min, in.Max)
		switch {
		case current == rating:
			out.Unchanged++
			continue
		case current != 0 && !in.Overwrite:
			out.KeptRated++
			continue
		}
		if out.TotalChanges++; out.TotalChanges <= ratingsPreviewMax {
			shown = append(shown, id)
			out.Changes = append(out.Changes, RatingProposal{Card: data.ItemCard{ID: id}, Rank: i + 1, Current: current, Rating: rating})
		}
	}
	cards, err := s.repo.ItemCards(viewer.UserID, itemType, shown, false)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the items", err)
	}
	for i := range out.Changes {
		if card, ok := cards[out.Changes[i].Card.ID]; ok {
			out.Changes[i].Card = card
		}
	}
	return out, nil
}

// ApplyRatings sets the star ratings the user confirmed: only on items they see and whose
// rating is still the one of the preview. It returns how many were set.
func (s *DuelService) ApplyRatings(viewer *UserAccess, itemType string, changes []data.RatingChange) (int, error) {
	if _, err := s.enabled(); err != nil {
		return 0, err
	}
	if err := checkRankedType(itemType); err != nil {
		return 0, err
	}
	if !data.HasStarRatings(itemType) {
		return 0, apperrors.NewValidationErrorWithField("type", "markers have no star rating")
	}
	if len(changes) == 0 || len(changes) > ratingsPreviewMax {
		return 0, apperrors.NewValidationErrorWithField("changes", "give 1 to 500 ratings")
	}
	ids := make([]uint, len(changes))
	for i, c := range changes {
		if !validStars(c.Rating) || (c.Expected != 0 && !validStars(c.Expected)) {
			return 0, apperrors.NewValidationErrorWithField("changes", "the stars go from 0.5 to 5 by halves")
		}
		ids[i] = c.ItemID
	}
	live, err := s.repo.LiveItems(viewer.UserID, itemType, ids)
	if err != nil {
		return 0, apperrors.NewInternalError("failed to read the items", err)
	}
	kept := make([]data.RatingChange, 0, len(changes))
	for _, c := range changes {
		if live[c.ItemID] {
			kept = append(kept, c)
		}
	}
	applied, err := s.repo.ApplyRatings(viewer.UserID, itemType, kept)
	if err != nil {
		return 0, apperrors.NewInternalError("failed to set the ratings", err)
	}
	s.logger.Info("Ratings set from the duels", zap.Uint("user_id", viewer.UserID), zap.String("type", itemType), zap.Int("count", len(applied)))
	return len(applied), nil
}
