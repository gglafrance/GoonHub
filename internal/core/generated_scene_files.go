package core

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"

	"goonhub/internal/data"
	"goonhub/internal/scenethumb"
	"goonhub/pkg/workerproto"
)

// spriteSheetExts are the formats of the sprite sheets: WebP, and JPEG in older versions.
var spriteSheetExts = []string{".webp", ".jpg"}

// removeGeneratedSceneFiles deletes the files GoonHub generated for a scene: thumbnails, sprite
// sheets, VTT and preview video. It never touches the video of the scene. A missing file is not
// an error; the other failures go to onError, which may be nil.
func removeGeneratedSceneFiles(metadataPath string, scene *data.Scene, onError func(path string, err error)) {
	remove := func(path string) {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) && onError != nil {
			onError(path, err)
		}
	}
	id := strconv.FormatUint(uint64(scene.ID), 10)

	if scene.ThumbnailPath != "" {
		_, _ = scenethumb.AdoptLegacy(filepath.Dir(scene.ThumbnailPath), id)
		remove(scene.ThumbnailPath)
	}
	spriteDir := ""
	if metadataPath != "" {
		thumbnailDir := filepath.Join(metadataPath, "thumbnails")
		_, _ = scenethumb.AdoptLegacy(thumbnailDir, id)
		remove(scenethumb.Path(thumbnailDir, id, scenethumb.Small))
		remove(scenethumb.Path(thumbnailDir, id, scenethumb.Large))
		remove(filepath.Join(metadataPath, "scene-previews", workerproto.ScenePreviewName(scene.ID)))
		spriteDir = filepath.Join(metadataPath, "sprites")
		removeSpriteSheets(spriteDir, scene.ID, onError)
	}
	// processing.sprite_dir may be another directory
	if scene.SpriteSheetPath != "" {
		if dir := filepath.Dir(scene.SpriteSheetPath); dir != spriteDir {
			removeSpriteSheets(dir, scene.ID, onError)
		}
	}
	if scene.VttPath != "" {
		remove(scene.VttPath)
	}
}

// removeSpriteSheets deletes the {id}_sheet_NNN files of a scene, numbered from 001. They are
// looked up by name: a pattern would list the whole directory, which holds the sheets of every
// scene (minutes per deleted scene on a network share). onError may be nil.
func removeSpriteSheets(dir string, sceneID uint, onError func(path string, err error)) {
	for _, ext := range spriteSheetExts {
		for i := 1; ; i++ {
			path := filepath.Join(dir, fmt.Sprintf("%d_sheet_%03d%s", sceneID, i, ext))
			err := os.Remove(path)
			if errors.Is(err, fs.ErrNotExist) {
				break
			}
			if err != nil {
				if onError != nil {
					onError(path, err)
				}
				if _, serr := os.Lstat(path); serr != nil {
					return // unreadable directory: the next ones would fail the same way
				}
			}
		}
	}
}
