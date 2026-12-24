package core

import (
	"context"
	"fmt"
)

// exploration: how much of the library the owner explored (docs/LIBRARY_MAP.md): the overall
// share and the tags and actors they have started on. No zone is named.

// ProfileExplorationPayload is the payload of the exploration block.
type ProfileExplorationPayload struct {
	Scenes        int64 `json:"scenes"`
	Watched       int64 `json:"watched"`
	Tags          int   `json:"tags"`
	TagsStarted   int   `json:"tags_started"`
	Actors        int   `json:"actors"`
	ActorsStarted int   `json:"actors_started"`
}

func init() {
	registerProfileBlock(ProfileBlockSpec{
		Type:             "exploration",
		Label:            "Library exploration",
		Description:      "How much of the library you explored, and how many tags and actors you have started on",
		PrivacyItem:      PrivacyExploration,
		ViewerPermission: PermScenesView,
		Order:            95,
		Fetch:            fetchExplorationBlock,
	})
}

func fetchExplorationBlock(ctx context.Context, deps *ProfileBlockDeps, req ProfileBlockRequest) (*ProfileBlockData, error) {
	e, err := deps.LibraryMap.Exploration(ctx, req.OwnerID, deps.now())
	if err != nil {
		return nil, fmt.Errorf("failed to read the exploration of the library: %w", err)
	}
	if e == nil {
		return &ProfileBlockData{Widget: ProfileExplorationPayload{}, Empty: true}, nil
	}
	return &ProfileBlockData{Widget: ProfileExplorationPayload{
		Scenes: e.Total.Scenes, Watched: e.Watched.Scenes,
		Tags: e.Tags, TagsStarted: e.TagsStarted, Actors: e.Actors, ActorsStarted: e.ActorsStarted,
	}, Empty: e.Watched.Scenes == 0}, nil
}
