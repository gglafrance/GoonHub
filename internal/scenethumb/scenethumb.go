// Package scenethumb knows how the scene thumbnails are stored: {id}_thumb_sm.webp and
// {id}_thumb_lg.webp. Older versions stored one {id}_thumb.webp, which became the small
// size: such a file is renamed the first time anything needs it (Open, AdoptLegacy), and
// MigrateLegacy renames all of them once, so that nothing waits for a full listing of the
// directory (minutes with hundreds of thousands of files on a network share).
package scenethumb

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

// Sizes of a scene thumbnail.
const (
	Small = "sm"
	Large = "lg"
)

const legacySuffix = "_thumb.webp"

// doneMarker is written in the thumbnail directory once all its legacy files are renamed. It
// lives with the files: a directory restored from an old backup comes without it.
const doneMarker = ".legacy-thumbnails-renamed"

// readBatch bounds the names read at once from the directory.
const readBatch = 4096

// adoptMu serializes the renames. The jobs writing a thumbnail call AdoptLegacy first, so no
// later rename can replace what they write.
var adoptMu sync.Mutex

// Path is where the thumbnail of a scene is stored.
func Path(dir, id, size string) string {
	return filepath.Join(dir, fmt.Sprintf("%s_thumb_%s.webp", id, size))
}

// AdoptLegacy renames the legacy thumbnail of a scene to the small size, unless the scene
// already has one. Returns whether a file was renamed.
func AdoptLegacy(dir, id string) (bool, error) {
	if _, err := strconv.ParseUint(id, 10, 64); err != nil {
		return false, nil
	}
	legacy, current := filepath.Join(dir, id+legacySuffix), Path(dir, id, Small)
	adoptMu.Lock()
	defer adoptMu.Unlock()
	if _, err := os.Lstat(legacy); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	if _, err := os.Lstat(current); err == nil || !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}
	if err := os.Rename(legacy, current); err != nil {
		return false, err
	}
	return true, nil
}

// ServeFile answers with a thumbnail like http.ServeFile (same system calls when the file is
// there), adopting a legacy file when the small size is missing.
func ServeFile(w http.ResponseWriter, r *http.Request, dir, id, size string) {
	path := Path(dir, id, size)
	if f, err := os.Open(path); err == nil {
		defer f.Close()
		if st, err := f.Stat(); err == nil && st.Mode().IsRegular() {
			http.ServeContent(w, r, st.Name(), st.ModTime(), f)
			return
		}
	} else if size == Small && errors.Is(err, fs.ErrNotExist) {
		_, _ = AdoptLegacy(dir, id)
	}
	http.ServeFile(w, r, path)
}

// MigrateLegacy renames every legacy thumbnail of the directory, then leaves a marker so that
// the next calls return at once. The marker is not written when ctx ends or a rename fails.
// onRename is called for each file (err nil when it was renamed).
func MigrateLegacy(ctx context.Context, dir string, onRename func(id string, err error)) (scanned bool, err error) {
	marker := filepath.Join(dir, doneMarker)
	if _, err := os.Lstat(marker); err == nil {
		return false, nil
	}
	ids, err := legacyIDs(ctx, dir)
	if err != nil {
		return true, err
	}
	var failed error
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return true, err
		}
		renamed, err := AdoptLegacy(dir, id)
		if err != nil {
			failed = errors.Join(failed, err)
		}
		if (renamed || err != nil) && onRename != nil {
			onRename(id, err)
		}
	}
	if failed != nil {
		return true, failed
	}
	return true, os.WriteFile(marker, nil, 0o644)
}

// legacyIDs lists the scenes with a legacy thumbnail, reading the directory by batches.
func legacyIDs(ctx context.Context, dir string) ([]string, error) {
	d, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	defer d.Close()
	var ids []string
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		names, err := d.Readdirnames(readBatch)
		for _, name := range names {
			if id, ok := strings.CutSuffix(name, legacySuffix); ok {
				ids = append(ids, id)
			}
		}
		if errors.Is(err, io.EOF) {
			return ids, nil
		}
		if err != nil {
			return nil, err
		}
	}
}
