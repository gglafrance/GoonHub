package response

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"goonhub/internal/core"
	"goonhub/internal/data"
)

func TestToIntegrityItemRedaction(t *testing.T) {
	status, mode, summary, excerpt, suspect := "corrupt", "quick", "the file holds 1 MiB of 2 MiB", "[h264] error", "video file is corrupted"
	size := int64(1 << 20)
	now := time.Now()
	it := core.IntegrityItem{IntegrityListRow: data.IntegrityListRow{
		SceneID: 1, Title: "t", StoredPath: "/secret/path.mp4", SceneSize: size, Status: &status, Mode: &mode,
		Summary: &summary, ErrorExcerpt: &excerpt, FileSize: &size, FileModTime: &now, SuspectError: &suspect,
	}}

	hidden, err := json.Marshal(ToIntegrityItem(it, FileVisibility{}))
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"summary", "error_excerpt", "file_size", "file_mod_time", "suspect_error", "stored_path", "/secret"} {
		if strings.Contains(string(hidden), key) {
			t.Errorf("hidden payload leaks %q: %s", key, hidden)
		}
	}
	if !strings.Contains(string(hidden), `"status":"corrupt"`) || !strings.Contains(string(hidden), `"suspect":true`) {
		t.Fatalf("status missing: %s", hidden)
	}

	full, _ := json.Marshal(ToIntegrityItem(it, FullFileVisibility))
	for _, key := range []string{"summary", "error_excerpt", "file_size", "suspect_error"} {
		if !strings.Contains(string(full), key) {
			t.Errorf("full payload misses %q: %s", key, full)
		}
	}
	if strings.Contains(string(full), "/secret") {
		t.Fatalf("the stored path is never sent: %s", full)
	}
}
