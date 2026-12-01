package core

import (
	"fmt"
	"strings"
)

// torrentSceneEditor implements TorrentSceneEditor with the scene, tag and studio services
// (the same paths as the user's edits: search index kept up to date).
type torrentSceneEditor struct {
	scenes  *SceneService
	tags    *TagService
	studios *StudioService
}

// NewTorrentSceneEditor creates the editor of the metadata inherited from torrents.
func NewTorrentSceneEditor(scenes *SceneService, tags *TagService, studios *StudioService) TorrentSceneEditor {
	return &torrentSceneEditor{scenes: scenes, tags: tags, studios: studios}
}

// AddSceneTags adds tags (created when missing) to a scene, keeping its other tags.
func (e *torrentSceneEditor) AddSceneTags(sceneID uint, names []string) error {
	if e.tags == nil || len(names) == 0 {
		return nil
	}
	existing, err := e.tags.GetTagsByNames(names)
	if err != nil {
		return fmt.Errorf("failed to read tags: %w", err)
	}
	ids := map[uint]bool{}
	have := map[string]bool{}
	for _, t := range existing {
		have[strings.ToLower(t.Name)] = true
		ids[t.ID] = true
	}
	for _, n := range names {
		if have[strings.ToLower(n)] {
			continue
		}
		tag, err := e.tags.CreateTag(n, "")
		if err != nil {
			// created meanwhile: read it again
			again, rerr := e.tags.GetTagsByNames([]string{n})
			if rerr != nil || len(again) == 0 {
				return fmt.Errorf("failed to create tag %q: %w", n, err)
			}
			tag = &again[0]
		}
		ids[tag.ID] = true
		have[strings.ToLower(n)] = true
	}
	current, err := e.tags.GetSceneTags(sceneID)
	if err != nil {
		return fmt.Errorf("failed to read the scene tags: %w", err)
	}
	for _, t := range current {
		ids[t.ID] = true
	}
	all := make([]uint, 0, len(ids))
	for id := range ids {
		all = append(all, id)
	}
	_, err = e.tags.SetSceneTags(sceneID, all)
	return err
}

// SetSceneStudio sets the studio (created when missing).
func (e *torrentSceneEditor) SetSceneStudio(sceneID uint, name string) error {
	if e.studios == nil {
		return nil
	}
	studio, err := e.studios.GetOrCreateByName(name)
	if err != nil {
		return err
	}
	_, err = e.studios.SetSceneStudio(sceneID, &studio.ID)
	return err
}

// SetSceneSourceURL sets the source URL.
func (e *torrentSceneEditor) SetSceneSourceURL(sceneID uint, sourceURL string) error {
	_, err := e.scenes.UpdateSceneSourceURL(sceneID, sourceURL)
	return err
}

// SetSceneTitle sets the title, keeping the description and release date.
func (e *torrentSceneEditor) SetSceneTitle(sceneID uint, title string) error {
	scene, err := e.scenes.GetScene(sceneID)
	if err != nil {
		return err
	}
	_, err = e.scenes.UpdateSceneDetails(sceneID, title, scene.Description, scene.ReleaseDate)
	return err
}

// SetSceneDescription sets the description when the scene has none.
func (e *torrentSceneEditor) SetSceneDescription(sceneID uint, description string) error {
	scene, err := e.scenes.GetScene(sceneID)
	if err != nil {
		return err
	}
	if strings.TrimSpace(scene.Description) != "" {
		return nil
	}
	_, err = e.scenes.UpdateSceneDetails(sceneID, scene.Title, description, scene.ReleaseDate)
	return err
}
