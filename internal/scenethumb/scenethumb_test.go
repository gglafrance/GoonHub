package scenethumb

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, dir, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, name))
	if errors.Is(err, os.ErrNotExist) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func migrate(t *testing.T, dir string) (scanned bool, renamed []string) {
	t.Helper()
	scanned, err := MigrateLegacy(context.Background(), dir, func(id string, err error) {
		if err != nil {
			t.Fatalf("rename %s: %v", id, err)
		}
		renamed = append(renamed, id)
	})
	if err != nil {
		t.Fatal(err)
	}
	return scanned, renamed
}

func TestMigrateLegacyOnce(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "1_thumb.webp", "old1")
	write(t, dir, "2_thumb.webp", "old2")
	write(t, dir, "2_thumb_sm.webp", "current2")
	write(t, dir, "3_thumb_sm.webp", "sm3")
	write(t, dir, "3_thumb_lg.webp", "lg3")
	write(t, dir, "notes_thumb.webp", "not a scene")

	if scanned, renamed := migrate(t, dir); !scanned || len(renamed) != 1 || renamed[0] != "1" {
		t.Fatalf("first run: scanned %v renamed %v", scanned, renamed)
	}
	if read(t, dir, "1_thumb_sm.webp") != "old1" || read(t, dir, "1_thumb.webp") != "" {
		t.Fatal("legacy file not renamed")
	}
	if read(t, dir, "2_thumb_sm.webp") != "current2" || read(t, dir, "3_thumb_lg.webp") != "lg3" {
		t.Fatal("a current thumbnail was changed")
	}
	if scanned, _ := migrate(t, dir); scanned {
		t.Fatal("the directory was listed again")
	}
	// a directory restored from an old backup has no marker
	restored := t.TempDir()
	write(t, restored, "9_thumb.webp", "old9")
	if scanned, renamed := migrate(t, restored); !scanned || len(renamed) != 1 {
		t.Fatalf("restored directory: scanned %v renamed %v", scanned, renamed)
	}
}

func TestMigrateLegacyInterrupted(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "1_thumb.webp", "old1")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := MigrateLegacy(ctx, dir, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
	if scanned, renamed := migrate(t, dir); !scanned || len(renamed) != 1 {
		t.Fatalf("not resumed: scanned %v renamed %v", scanned, renamed)
	}
	if _, err := MigrateLegacy(context.Background(), filepath.Join(dir, "missing"), nil); err == nil {
		t.Fatal("no error for a missing directory")
	}
}

// Files restored one by one after the migration are renamed by whoever needs them first.
func TestLegacyFileAfterTheMigration(t *testing.T) {
	dir := t.TempDir()
	migrate(t, dir)
	get := func(id, size string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		ServeFile(rec, httptest.NewRequest(http.MethodGet, "/thumbnails/"+id, nil), dir, id, size)
		return rec
	}
	write(t, dir, "5_thumb.webp", "old5")
	if rec := get("5", Large); rec.Code != http.StatusNotFound {
		t.Fatalf("large size: %d", rec.Code)
	}
	if rec := get("5", Small); rec.Code != http.StatusOK || rec.Body.String() != "old5" {
		t.Fatalf("small size: %d %q", rec.Code, rec.Body.String())
	}
	if read(t, dir, "5_thumb_sm.webp") != "old5" || read(t, dir, "5_thumb.webp") != "" {
		t.Fatal("not renamed when served")
	}
	if rec := get("6", Small); rec.Code != http.StatusNotFound {
		t.Fatalf("missing thumbnail: %d", rec.Code)
	}
}

// ServeFile answers exactly like http.ServeFile.
func TestServeFileLikeHTTP(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "1_thumb_sm.webp", "0123456789")
	st, err := os.Stat(filepath.Join(dir, "1_thumb_sm.webp"))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ name, method, url, id, header, value string }{
		{"plain", "GET", "/thumbnails/1", "1", "", ""},
		{"head", "HEAD", "/thumbnails/1", "1", "", ""},
		{"range", "GET", "/thumbnails/1", "1", "Range", "bytes=2-4"},
		{"bad range", "GET", "/thumbnails/1", "1", "Range", "bytes=90-"},
		{"not modified", "GET", "/thumbnails/1", "1", "If-Modified-Since", st.ModTime().UTC().Format(http.TimeFormat)},
		{"missing", "GET", "/thumbnails/2", "2", "", ""},
		{"dots", "GET", "/thumbnails/..", "..", "", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			req := func() *http.Request {
				r := httptest.NewRequest(c.method, c.url, nil)
				if c.header != "" {
					r.Header.Set(c.header, c.value)
				}
				return r
			}
			want, got := httptest.NewRecorder(), httptest.NewRecorder()
			http.ServeFile(want, req(), Path(dir, c.id, Small))
			ServeFile(got, req(), dir, c.id, Small)
			if got.Code != want.Code || got.Body.String() != want.Body.String() || fmt.Sprint(got.Header()) != fmt.Sprint(want.Header()) {
				t.Fatalf("got %d %v %q, want %d %v %q", got.Code, got.Header(), got.Body, want.Code, want.Header(), want.Body)
			}
		})
	}
}

// A job adopts the legacy file before writing: whatever is served meanwhile, what it writes stays.
func TestAdoptLegacyNeverReplacesANewThumbnail(t *testing.T) {
	for i := range 50 {
		dir, id := t.TempDir(), fmt.Sprint(i)
		write(t, dir, id+"_thumb.webp", "old")
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			for range 20 {
				ServeFile(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil), dir, id, Small)
			}
		}()
		go func() {
			defer wg.Done()
			if _, err := AdoptLegacy(dir, id); err != nil {
				t.Error(err)
			}
			if err := os.WriteFile(Path(dir, id, Small), []byte("new"), 0o644); err != nil {
				t.Error(err)
			}
		}()
		wg.Wait()
		if got := read(t, dir, id+"_thumb_sm.webp"); got != "new" {
			t.Fatalf("thumbnail = %q", got)
		}
	}
}
