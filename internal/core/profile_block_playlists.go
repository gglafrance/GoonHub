package core

import (
	"context"
	"fmt"
	"time"
)

// playlists: the owner's playlists that the viewer can see (each one by its own audience,
// docs/PLAYLISTS.md). The viewer needs playlists:view_public (as for the playlists page); the
// covers (first scene thumbnail) also need scenes:view.

// ProfilePlaylistItem is a playlist of the playlists block.
type ProfilePlaylistItem struct {
	UUID string `json:"uuid"`
	Name string `json:"name"`
	// Kind: scenes, markers or smart (a smart playlist shows no count nor cover here: its scenes
	// are resolved for each viewer on the playlist page)
	Kind       string    `json:"kind"`
	SceneCount int64     `json:"scene_count"`
	CoverScene *uint     `json:"cover_scene_id,omitempty"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// ProfilePlaylistsPayload is the payload of the playlists block. OwnerID links to the owner's
// playlists on the playlists page (GET /playlists?owner=user&user_id=).
type ProfilePlaylistsPayload struct {
	OwnerID uint                  `json:"owner_id"`
	Items   []ProfilePlaylistItem `json:"items"`
}

func init() {
	registerProfileBlock(ProfileBlockSpec{
		Type:             "playlists",
		Label:            "Playlists",
		Description:      "Your playlists, each one shown only to the people it is shared with",
		PrivacyItem:      PrivacyPlaylists,
		ViewerPermission: PermPlaylistsPublic,
		Options:          []ProfileBlockOption{profileCountOption(6)},
		DefaultVisible:   true,
		Order:            90,
		Fetch:            fetchPlaylistsBlock,
	})
}

func fetchPlaylistsBlock(ctx context.Context, deps *ProfileBlockDeps, req ProfileBlockRequest) (*ProfileBlockData, error) {
	rows, total, err := deps.Repo.VisiblePlaylists(ctx, req.OwnerID, req.Viewer.UserID, req.Config.Int("count"))
	if err != nil {
		return nil, fmt.Errorf("failed to read the playlists: %w", err)
	}
	covers := req.Viewer.Has(PermScenesView)
	payload := ProfilePlaylistsPayload{OwnerID: req.OwnerID, Items: make([]ProfilePlaylistItem, len(rows))}
	for i, p := range rows {
		item := ProfilePlaylistItem{UUID: p.UUID, Name: p.Name, Kind: p.Kind, SceneCount: p.SceneCount, UpdatedAt: p.UpdatedAt}
		if covers {
			item.CoverScene = p.CoverSceneID
		}
		payload.Items[i] = item
	}
	return &ProfileBlockData{Widget: payload, Total: &total, Empty: len(rows) == 0}, nil
}
