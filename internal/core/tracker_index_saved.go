package core

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"

	"gorm.io/gorm"
)

// Saved searches of Torrents > Search (docs/TRACKER_INDEX.md, "Saved searches"): the URL query
// of the page under a name, per user, one of them the default of the page.

const (
	maxTrackerSavedSearches   = 100
	maxTrackerSavedParamBytes = 8 << 10
)

// TrackerSavedSearchView is a saved search.
type TrackerSavedSearchView struct {
	ID        uint                `json:"id"`
	Name      string              `json:"name"`
	Params    map[string][]string `json:"params"`
	IsDefault bool                `json:"is_default"`
	UpdatedAt time.Time           `json:"updated_at"`
}

// TrackerSavedSearchInput is the body of a create or an update.
type TrackerSavedSearchInput struct {
	Name      string              `json:"name"`
	Params    map[string][]string `json:"params"`
	IsDefault bool                `json:"is_default"`
}

// trackerSavedParamKeys are the query keys of the search page a saved search may hold (page and
// live cursors are not saved).
var trackerSavedParamKeys = map[string]bool{
	"q": true, "mode": true, "trackers": true, "source": true, "categories": true, "tags": true,
	"exclude_tags": true, "size_min": true, "size_max": true, "added_after": true, "added_before": true,
	"min_seeders": true, "freeleech": true, "hide_dead": true, "show_excluded": true, "sort": true,
	"order": true, "per_page": true,
}

func savedSearchView(s data.TrackerSavedSearch) TrackerSavedSearchView {
	v := TrackerSavedSearchView{ID: s.ID, Name: s.Name, IsDefault: s.IsDefault, UpdatedAt: s.UpdatedAt, Params: map[string][]string{}}
	_ = json.Unmarshal(s.Params, &v.Params)
	return v
}

func cleanSavedParams(in map[string][]string) (map[string][]string, []byte, error) {
	out := map[string][]string{}
	for k, vals := range in {
		if !trackerSavedParamKeys[k] {
			continue
		}
		var keep []string
		for _, v := range vals {
			if v = strings.TrimSpace(v); v != "" && len(keep) < 200 {
				keep = append(keep, v)
			}
		}
		if len(keep) > 0 {
			out[k] = keep
		}
	}
	raw, err := json.Marshal(out)
	if err != nil {
		return nil, nil, apperrors.NewValidationError("invalid filters")
	}
	if len(raw) > maxTrackerSavedParamBytes {
		return nil, nil, apperrors.NewValidationError("these filters are too long to be saved")
	}
	return out, raw, nil
}

// SavedSearches lists the saved searches of a user.
func (s *TrackerIndexService) SavedSearches(ctx context.Context, userID uint) ([]TrackerSavedSearchView, error) {
	rows, err := s.repo.ListSavedSearches(userID)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to list the saved searches", err)
	}
	out := make([]TrackerSavedSearchView, 0, len(rows))
	for _, r := range rows {
		out = append(out, savedSearchView(r))
	}
	return out, nil
}

// SaveSearch creates (id 0) or updates a saved search of a user.
func (s *TrackerIndexService) SaveSearch(ctx context.Context, userID, id uint, in TrackerSavedSearchInput) (*TrackerSavedSearchView, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" || len([]rune(name)) > 100 {
		return nil, apperrors.NewValidationError("the name must have 1 to 100 characters")
	}
	_, raw, err := cleanSavedParams(in.Params)
	if err != nil {
		return nil, err
	}
	row := &data.TrackerSavedSearch{UserID: userID}
	if id != 0 {
		got, err := s.repo.GetSavedSearch(userID, id)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperrors.NewNotFoundError("saved search", id)
		}
		if err != nil {
			return nil, apperrors.NewInternalError("failed to read the saved search", err)
		}
		row = got
	} else {
		n, err := s.repo.CountSavedSearches(userID)
		if err != nil {
			return nil, apperrors.NewInternalError("failed to count the saved searches", err)
		}
		if n >= maxTrackerSavedSearches {
			return nil, apperrors.NewValidationError("100 saved searches at most: delete one first")
		}
	}
	row.Name, row.Params, row.IsDefault = name, raw, in.IsDefault
	if err := s.repo.SaveSavedSearch(row); err != nil {
		if strings.Contains(err.Error(), "idx_tracker_saved_searches_name") {
			return nil, apperrors.NewConflictError("saved search", "you already have a saved search with this name")
		}
		return nil, apperrors.NewInternalError("failed to save the search", err)
	}
	v := savedSearchView(*row)
	return &v, nil
}

// DeleteSearch deletes a saved search of a user.
func (s *TrackerIndexService) DeleteSearch(ctx context.Context, userID, id uint) error {
	err := s.repo.DeleteSavedSearch(userID, id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return apperrors.NewNotFoundError("saved search", id)
	}
	if err != nil {
		return apperrors.NewInternalError("failed to delete the saved search", err)
	}
	return nil
}
