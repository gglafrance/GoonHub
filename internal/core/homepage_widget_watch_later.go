package core

import (
	"fmt"

	"goonhub/internal/data"
)

// watch_later: the next scenes of the user's watch later queue (docs/WATCH_LATER.md), in queue
// order; a marker item shows its scene (once per scene). Hidden items (trashed scenes, markers
// no longer shared) are left out like on the queue page.
// Config: hide_watched (bool, default true): leave out the items marked watched (kept in the
// queue when the user turned off "Remove once watched").
// Widget payload: {"total": items listed, "markers": marker items among them, "first": the
// first item to play {"pos", "scene_id", "start": marker start or null} | null, "forbidden": true
// without watch_later:use}

type watchLaterWidgetFirst struct {
	// Pos is the index of the item in the whole queue (the play mode of the watch page)
	Pos     int  `json:"pos"`
	SceneID uint `json:"scene_id"`
	Start   *int `json:"start"`
}

type watchLaterWidgetPayload struct {
	Total     int                    `json:"total"`
	Markers   int                    `json:"markers"`
	First     *watchLaterWidgetFirst `json:"first"`
	Forbidden bool                   `json:"forbidden,omitempty"`
}

func init() {
	registerHomepageWidget("watch_later", HomepageWidgetSpec{Fetch: fetchWatchLaterWidget})
}

func fetchWatchLaterWidget(s *HomepageService, userID uint, section data.HomepageSection) (*HomepageSectionData, error) {
	if !s.userHas(userID, PermWatchLaterUse) {
		return emptyWidgetData(section, watchLaterWidgetPayload{Forbidden: true}), nil
	}
	db := s.WidgetDeps().DB
	if db == nil {
		return nil, fmt.Errorf("homepage widgets: database not available")
	}
	rows, err := data.NewWatchLaterRepository(db).List(userID, s.userHas(userID, PermWatchLaterMarkers))
	if err != nil {
		return nil, fmt.Errorf("failed to list the watch later queue: %w", err)
	}
	hideWatched := widgetConfigBool(section.Config, "hide_watched", true)
	payload, ids := watchLaterWidgetScenes(rows, hideWatched, sceneWidgetLimit(section, 12))
	scenes, err := loadWidgetScenes(s, ids)
	if err != nil {
		return nil, err
	}
	return &HomepageSectionData{Section: section, Scenes: scenes, Total: int64(payload.Total), Widget: payload}, nil
}

// watchLaterWidgetScenes returns the counts of the queue, its first item and its first limit
// scenes (each scene once, in queue order); hideWatched leaves out the items marked watched.
func watchLaterWidgetScenes(rows []data.WatchLaterRow, hideWatched bool, limit int) (watchLaterWidgetPayload, []uint) {
	payload := watchLaterWidgetPayload{}
	seen := map[uint]bool{}
	ids := []uint{}
	for i, row := range rows {
		if hideWatched && row.WatchedAt != nil {
			continue
		}
		payload.Total++
		if row.MarkerID != nil {
			payload.Markers++
		}
		if payload.First == nil {
			payload.First = &watchLaterWidgetFirst{Pos: i, SceneID: row.SceneID}
			if row.MarkerID != nil {
				payload.First.Start = row.Timestamp
			}
		}
		if len(ids) < limit && !seen[row.SceneID] {
			seen[row.SceneID] = true
			ids = append(ids, row.SceneID)
		}
	}
	return payload, ids
}
