package core

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"goonhub/internal/data"
)

// The thumbnail files of a marker go with it: when it is deleted, and when its time changes.
// A marker without files, or whose files are already gone, is not an error.
func TestMarkerThumbnailFilesRemoved(t *testing.T) {
	const static, animated, other = "marker_3.webp", "marker_3.mp4", "marker_4.webp"
	for _, c := range []struct {
		name                         string
		thumbnail, animatedThumbnail string
		create                       []string
	}{
		{"both files", static, animated, []string{static, animated, other}},
		{"static only", static, "", []string{static, animated, other}},
		{"files already gone", static, animated, []string{other}},
		{"no thumbnail", "", "", []string{other}},
	} {
		for _, action := range []string{"delete", "move", "failed delete"} {
			svc, markers, scenes := newTestMarkerService(t)
			svc.markerThumbnailDir = t.TempDir()
			for _, name := range c.create {
				if err := os.WriteFile(filepath.Join(svc.markerThumbnailDir, name), []byte("x"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			marker := &data.UserSceneMarker{ID: 3, UserID: 1, SceneID: 2, Timestamp: 10, ThumbnailPath: c.thumbnail, AnimatedThumbnailPath: c.animatedThumbnail}
			markers.EXPECT().GetByID(uint(3)).Return(marker, nil)
			removed := true
			switch action {
			case "delete":
				markers.EXPECT().Delete(uint(3)).Return(nil)
				if err := svc.DeleteMarker(1, 3); err != nil {
					t.Fatal(err)
				}
			case "failed delete":
				removed = false
				markers.EXPECT().Delete(uint(3)).Return(errors.New("db down"))
				if err := svc.DeleteMarker(1, 3); err == nil {
					t.Fatal("a failed delete must be reported")
				}
			case "move":
				// The scene has no file: no new thumbnail is made
				scenes.EXPECT().GetByID(uint(2)).Return(&data.Scene{ID: 2, Duration: 100}, nil)
				markers.EXPECT().Update(marker).Return(nil)
				if _, err := svc.UpdateMarker(1, 3, nil, nil, ptr(20), nil, false, false); err != nil {
					t.Fatal(err)
				}
			}
			for _, name := range c.create {
				_, err := os.Stat(filepath.Join(svc.markerThumbnailDir, name))
				wantGone := removed && (name == c.thumbnail || name == c.animatedThumbnail)
				if os.IsNotExist(err) != wantGone {
					t.Errorf("%s, %s: %s gone = %v, want %v", c.name, action, name, os.IsNotExist(err), wantGone)
				}
			}
		}
	}
}
