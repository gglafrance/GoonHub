package core

import (
	"context"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
	"goonhub/internal/tv"
)

// TVTemplate is a ready-made channel, added in one click (none is created by itself).
type TVTemplate struct {
	Key         string                `json:"key"`
	Name        string                `json:"name"`
	Description string                `json:"description"`
	Icon        string                `json:"icon"`
	Color       string                `json:"color"`
	Rules       data.TVRules          `json:"rules"`
	Slots       data.TVSlots          `json:"slots"`
	Options     data.TVChannelOptions `json:"options"`
}

func ptrTo[T any](v T) *T { return &v }

var everyDay = []int{0, 1, 2, 3, 4, 5, 6}

// TVTemplates returns the ready-made channels.
func TVTemplates() []TVTemplate {
	random := data.TVRules{Order: TVOrderRandom}
	return []TVTemplate{
		{Key: "vertical", Name: "Vertical", Description: "Videos filmed upright.", Icon: "heroicons:device-phone-mobile", Color: "#e879a6",
			Rules: data.TVRules{Orientation: TVOrientationPortrait, Order: TVOrderRandom}},
		{Key: "2000s", Name: "2000s", Description: "Released from 2000 to 2009.", Icon: "heroicons:clock", Color: "#f5a524",
			Rules: data.TVRules{MinYear: 2000, MaxYear: 2009, Order: TVOrderRandom}},
		{Key: "night", Name: "Night", Description: "Anything by day, long videos from 22:00 to 06:00.", Icon: "heroicons:moon", Color: "#7c83fd",
			Rules: random, Slots: data.TVSlots{{Name: "Night", Days: everyDay, Start: "22:00", End: "06:00",
				Rules: data.TVRules{Filters: data.Filters{MinDuration: ptrTo(20 * 60)}, Order: TVOrderRandom}}}},
		{Key: "fresh", Name: "Fresh", Description: "The latest additions, newest first.", Icon: "heroicons:sparkles", Color: "#2dd4bf",
			Rules: data.TVRules{Order: TVOrderNewest}},
		{Key: "clips", Name: "Short clips", Description: "One short video after the other.", Icon: "heroicons:bolt", Color: "#fb7185",
			Rules: data.TVRules{Filters: data.Filters{MaxDuration: ptrTo(60)}, Order: TVOrderRandom}, Options: data.TVChannelOptions{ShortMode: ptrTo(tv.ShortBlock)}},
		{Key: "features", Name: "Feature length", Description: "Forty minutes and more.", Icon: "heroicons:film", Color: "#60a5fa",
			Rules: random, Options: data.TVChannelOptions{MinDuration: ptrTo(40 * 60)}},
		{Key: "4k", Name: "4K", Description: "Only 4K videos.", Icon: "heroicons:tv", Color: "#a3e635",
			Rules: data.TVRules{Filters: data.Filters{Resolution: "4k"}, Order: TVOrderRandom}},
		{Key: "popular", Name: "Most viewed", Description: "The most viewed videos first.", Icon: "heroicons:fire", Color: "#f97316",
			Rules: data.TVRules{Order: TVOrderMostViewed}},
	}
}

// CreateFromTemplate adds a ready-made channel to a scope.
func (s *TVService) CreateFromTemplate(ctx context.Context, scope TVScope, userID uint, key string) (*data.TVChannel, error) {
	for _, t := range TVTemplates() {
		if t.Key == key {
			slots := []data.TVSlot(t.Slots)
			return s.CreateChannel(ctx, scope, userID, TVChannelInput{Name: &t.Name, Description: &t.Description, Icon: &t.Icon,
				Color: &t.Color, Rules: &t.Rules, Slots: &slots, Options: &t.Options})
		}
	}
	return nil, apperrors.NewValidationErrorWithField("template", "unknown template")
}
