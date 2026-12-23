package core

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// removeJPEGSpriteSheets deletes the {id}_sheet_NNN.jpg files of a scene, numbered from 001.
// They are looked up by name: a pattern would list the whole directory, which holds the sheets
// of every scene (minutes per deleted scene on a network share). onError may be nil.
func removeJPEGSpriteSheets(dir string, sceneID uint, onError func(path string, err error)) {
	for i := 1; ; i++ {
		path := filepath.Join(dir, fmt.Sprintf("%d_sheet_%03d.jpg", sceneID, i))
		err := os.Remove(path)
		if errors.Is(err, fs.ErrNotExist) {
			return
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
