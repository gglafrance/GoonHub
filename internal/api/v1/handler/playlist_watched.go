package handler

import (
	"slices"

	"goonhub/internal/core"
)

// WatchedSceneLookup tells which of some scenes a user watched to the end at least once
// (data.InteractionRepository).
type WatchedSceneLookup interface {
	GetWatchedBySceneIDs(userID uint, sceneIDs []uint) (map[uint]bool, error)
}

// watchedLookupBatch is the most scene IDs of one watched lookup (bounded IN lists: a smart
// playlist may list many scenes).
const watchedLookupBatch = 5000

// playlistSceneIDs returns the scenes of a playlist detail without duplicates: its scenes, or
// the scenes of its markers.
func playlistSceneIDs(detail *core.PlaylistDetail) []uint {
	seen := make(map[uint]struct{}, len(detail.Scenes)+len(detail.Markers))
	ids := make([]uint, 0, len(detail.Scenes)+len(detail.Markers))
	add := func(id uint) {
		if _, ok := seen[id]; ok {
			return
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	for _, e := range detail.Scenes {
		add(e.Scene.ID)
	}
	for _, e := range detail.Markers {
		add(e.Scene.ID)
	}
	return ids
}

// watchedSceneIDs returns the scenes of the playlist the viewer watched to the end, in
// ascending order (the playlist page marks them). The lookup is best effort: a failure leaves
// the playlist without watched marks rather than failing it.
func watchedSceneIDs(lookup WatchedSceneLookup, userID uint, detail *core.PlaylistDetail) []uint {
	out := []uint{}
	if lookup == nil || userID == 0 {
		return out
	}
	ids := playlistSceneIDs(detail)
	for start := 0; start < len(ids); start += watchedLookupBatch {
		watched, err := lookup.GetWatchedBySceneIDs(userID, ids[start:min(start+watchedLookupBatch, len(ids))])
		if err != nil {
			return []uint{}
		}
		for id, ok := range watched {
			if ok {
				out = append(out, id)
			}
		}
	}
	slices.Sort(out)
	return out
}
