package core

import (
	"context"
	"fmt"
	"time"

	"goonhub/internal/data"
)

// library_map: how much of the library the user explored and one large zone they hardly know, to
// send an expedition to (docs/LIBRARY_MAP.md). Another zone is suggested each day.
// Widget payload: {"scenes", "watched", "zone": {"ref", "name", "scenes", "watched"} | null,
// "forbidden": true without library_map:use, "disabled": true while the map is off}

type libraryMapWidgetZone struct {
	Ref     string `json:"ref"`
	Name    string `json:"name"`
	Scenes  int64  `json:"scenes"`
	Watched int64  `json:"watched"`
}

type libraryMapWidgetPayload struct {
	Scenes    int64                 `json:"scenes"`
	Watched   int64                 `json:"watched"`
	Zone      *libraryMapWidgetZone `json:"zone"`
	Forbidden bool                  `json:"forbidden,omitempty"`
	Disabled  bool                  `json:"disabled,omitempty"`
}

func init() {
	registerHomepageWidget("library_map", HomepageWidgetSpec{Fetch: fetchLibraryMapWidget})
}

func fetchLibraryMapWidget(s *HomepageService, userID uint, section data.HomepageSection) (*HomepageSectionData, error) {
	if !s.userHas(userID, PermLibraryMapUse) || !s.userHas(userID, PermScenesView) {
		return emptyWidgetData(section, libraryMapWidgetPayload{Forbidden: true}), nil
	}
	e, err := s.WidgetDeps().LibraryMap.Exploration(context.Background(), userID, time.Now())
	if err != nil {
		return nil, fmt.Errorf("failed to read the exploration of the library: %w", err)
	}
	if e == nil {
		return emptyWidgetData(section, libraryMapWidgetPayload{Disabled: true}), nil
	}
	payload := libraryMapWidgetPayload{Scenes: e.Total.Scenes, Watched: e.Watched.Scenes}
	if z := e.Suggestion; z != nil {
		payload.Zone = &libraryMapWidgetZone{Ref: z.Ref, Name: z.Name, Scenes: z.Scenes, Watched: z.Watched}
	}
	return emptyWidgetData(section, payload), nil
}
