package core

import (
	"fmt"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
)

// Instance settings of the duels and tier lists (docs/DUELS.md, "Settings"; duel_settings,
// Settings > Instance > Duels & tier lists).

// DuelSettingBound is the range of a number of the settings, shown by the UI.
type DuelSettingBound struct {
	Min int `json:"min"`
	Max int `json:"max"`
}

// DuelSettingBounds bounds the numbers of the settings, by JSON name.
var DuelSettingBounds = map[string]DuelSettingBound{
	"max_pool_items":         {Min: 10, Max: 5000},
	"reliable_min_duels":     {Min: 1, Max: 50},
	"reliable_max_deviation": {Min: 50, Max: 340},
	"max_lists_per_user":     {Min: 0, Max: 1000},
	"max_items_per_list":     {Min: 10, Max: 2000},
}

// DuelSettingsUpdate changes the settings given.
type DuelSettingsUpdate struct {
	DuelsEnabled         *bool `json:"duels_enabled"`
	TierListsEnabled     *bool `json:"tier_lists_enabled"`
	MaxPoolItems         *int  `json:"max_pool_items"`
	ReliableMinDuels     *int  `json:"reliable_min_duels"`
	ReliableMaxDeviation *int  `json:"reliable_max_deviation"`
	MaxListsPerUser      *int  `json:"max_lists_per_user"`
	MaxItemsPerList      *int  `json:"max_items_per_list"`
}

// Settings returns the instance settings.
func (s *DuelService) Settings() (*data.DuelSettingsRecord, error) {
	settings, err := s.repo.Settings()
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read the duel settings", err)
	}
	return settings, nil
}

// UpdateSettings changes the instance settings.
func (s *DuelService) UpdateSettings(in DuelSettingsUpdate) (*data.DuelSettingsRecord, error) {
	settings, err := s.Settings()
	if err != nil {
		return nil, err
	}
	if in.DuelsEnabled != nil {
		settings.DuelsEnabled = *in.DuelsEnabled
	}
	if in.TierListsEnabled != nil {
		settings.TierListsEnabled = *in.TierListsEnabled
	}
	for _, n := range []struct {
		name string
		in   *int
		out  *int
	}{
		{"max_pool_items", in.MaxPoolItems, &settings.MaxPoolItems},
		{"reliable_min_duels", in.ReliableMinDuels, &settings.ReliableMinDuels},
		{"reliable_max_deviation", in.ReliableMaxDeviation, &settings.ReliableMaxDeviation},
		{"max_lists_per_user", in.MaxListsPerUser, &settings.MaxListsPerUser},
		{"max_items_per_list", in.MaxItemsPerList, &settings.MaxItemsPerList},
	} {
		if n.in == nil {
			continue
		}
		if b := DuelSettingBounds[n.name]; *n.in < b.Min || *n.in > b.Max {
			return nil, apperrors.NewValidationErrorWithField(n.name, fmt.Sprintf("must be between %d and %d", b.Min, b.Max))
		}
		*n.out = *n.in
	}
	if err := s.repo.SaveSettings(settings); err != nil {
		return nil, apperrors.NewInternalError("failed to save the duel settings", err)
	}
	return settings, nil
}

// enabled returns the settings when the duels are on.
func (s *DuelService) enabled() (*data.DuelSettingsRecord, error) {
	settings, err := s.Settings()
	if err != nil {
		return nil, err
	}
	if !settings.DuelsEnabled {
		return nil, apperrors.ErrDuelsDisabled
	}
	return settings, nil
}
