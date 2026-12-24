package core

import (
	"context"
	"errors"
	"math"
	"os"
	"runtime/debug"
	"slices"
	"strconv"
	"testing"
	"time"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"

	"go.uber.org/zap"
)

// fakeSegments keeps the passages in memory; the scenes come from the library.
type fakeSegments struct {
	lib  *fpLibrary
	cfg  data.SegmentSettings
	rows []data.SceneSegment
	next uint
}

func (f *fakeSegments) GetSettings() (data.SegmentSettings, error) { return f.cfg, nil }
func (f *fakeSegments) SaveSettings(s data.SegmentSettings) error  { f.cfg = s; return nil }

func (f *fakeSegments) ReplaceSceneSegments(id uint, segments []data.SceneSegment) (int, error) {
	f.rows = slices.DeleteFunc(f.rows, func(s data.SceneSegment) bool { return s.SceneAID == id || s.SceneBID == id })
	for _, s := range segments {
		f.next++
		s.ID = f.next
		f.rows = append(f.rows, s)
	}
	return len(segments), nil
}

func (f *fakeSegments) ListTouching(ids []uint, _ int) ([]data.SceneSegment, error) {
	var out []data.SceneSegment
	for _, s := range f.rows {
		if slices.Contains(ids, s.SceneAID) || slices.Contains(ids, s.SceneBID) {
			out = append(out, s)
		}
	}
	return out, nil
}

func (f *fakeSegments) GetScenes(ids []uint) ([]data.SegmentScene, error) {
	var out []data.SegmentScene
	for _, id := range ids {
		if s := f.lib.scenes[id]; s != nil && !s.deleted {
			out = append(out, data.SegmentScene{ID: id, Title: "Scene " + strconv.Itoa(int(id)), Duration: int(s.duration()), Height: 720, Width: 1280})
		}
	}
	return out, nil
}

func (f *fakeSegments) SetCompilation(uint, *bool, uint) error { return nil }

func (f *fakeSegments) HideSegments(ids []uint, _ bool, _ uint) (int64, error) {
	return int64(len(ids)), nil
}
func (f *fakeSegments) ListHidden(int, int) ([]data.HiddenSegment, int64, error) { return nil, 0, nil }
func (f *fakeSegments) CountSegments() (int64, int64, error)                     { return int64(len(f.rows)), 0, nil }

func newSegmentTest(lib *fpLibrary) (*SegmentService, *fakeSegments) {
	repo := &fakeSegments{lib: lib, cfg: data.DefaultSegmentSettings()}
	repo.cfg.PauseMs = 0
	return NewSegmentService(repo, lib, lib, nil, nil, zap.NewNop()), repo
}

func analyzeAll(t *testing.T, s *SegmentService, lib *fpLibrary) {
	t.Helper()
	var scenes []data.AnalysisScene
	for _, id := range lib.sceneIDs() {
		scenes = append(scenes, lib.analysisScene(lib.scenes[id]))
	}
	if _, err := s.process(context.Background(), scenes); err != nil {
		t.Fatal(err)
	}
}

func mustTracklist(t *testing.T, s *SegmentService, id uint) *Tracklist {
	t.Helper()
	got, err := s.GetTracklist(id)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// segmentLibrary: 50 is a compilation of 1, 2 and 3 (one only visible, one only audible), 11 a
// copy of 1, 9 an unrelated scene.
func segmentLibrary() *fpLibrary {
	lib := newFPLibrary()
	lib.add(1, part(100, 0, 900))
	lib.add(2, part(200, 0, 600)).noAudio = true
	lib.add(3, part(300, 0, 1200)).noVisual = true
	lib.add(9, part(900, 0, 700))
	lib.add(11, part(100, 0, 900))
	lib.add(50, part(100, 300, 60), part(200, 100, 80), part(501, 0, 40), part(300, 700, 30), part(100, 800, 20))
	return lib
}

func TestSegmentServiceFindsTheParts(t *testing.T) {
	lib := segmentLibrary()
	s, _ := newSegmentTest(lib)
	analyzeAll(t, s, lib)

	got := mustTracklist(t, s, 50)
	type want struct {
		scene      uint
		start, src float64
		match      string
	}
	for i, w := range []want{{1, 0, 300, "both"}, {2, 60, 100, "visual"}, {3, 180, 700, "audio"}, {1, 210, 800, "both"}} {
		if len(got.Entries) != 4 {
			t.Fatalf("entries = %+v", got.Entries)
		}
		e := got.Entries[i]
		if e.Scene.ID != w.scene || math.Abs(e.Start-w.start) > 2.5 || math.Abs(e.SceneStart-w.src) > 2.5 || e.MatchType != w.match {
			t.Errorf("entry %d = %+v, want %+v", i, e, w)
		}
		if w.scene == 1 && (len(e.Copies) != 1 || e.Copies[0].Scene.ID != 11) {
			t.Errorf("entry %d: copies = %+v", i, e.Copies)
		}
	}
	if len(got.Gaps) != 1 || got.Parts != 5 {
		t.Errorf("gaps = %+v", got.Gaps)
	}
	if orig := mustTracklist(t, s, 1); len(orig.Appearances) != 1 || len(orig.Appearances[0].Passages) != 2 || len(orig.Shared) != 0 {
		t.Errorf("original = %+v", orig)
	}
	if other := mustTracklist(t, s, 9); len(other.Entries)+len(other.Appearances)+len(other.Shared) != 0 {
		t.Errorf("unrelated scene = %+v", other)
	}
}

func TestSegmentServiceAnalyzesOneSceneOnly(t *testing.T) {
	lib := segmentLibrary()
	s, repo := newSegmentTest(lib)
	// Only the compilation: both sides are known from it
	if _, err := s.process(context.Background(), []data.AnalysisScene{lib.analysisScene(lib.scenes[50])}); err != nil {
		t.Fatal(err)
	}
	if got := mustTracklist(t, s, 3); len(got.Appearances) != 1 {
		t.Errorf("original not analyzed itself = %+v", got)
	}
	// Fingerprinted again with another content (the file was replaced): its passages go away
	before := len(repo.rows)
	lib.add(3, part(301, 0, 1200))
	if _, err := s.process(context.Background(), []data.AnalysisScene{lib.analysisScene(lib.scenes[3])}); err != nil {
		t.Fatal(err)
	}
	if len(repo.rows) != before-1 || len(mustTracklist(t, s, 50).Entries) != 3 {
		t.Errorf("%d passages, then %d", before, len(repo.rows))
	}
}

func TestSegmentServiceRespectsExclusions(t *testing.T) {
	lib := segmentLibrary()
	lib.exclusions = []data.DuplicateExclusion{{SceneIDA: 2, SceneIDB: 50}}
	s, _ := newSegmentTest(lib)
	analyzeAll(t, s, lib)
	for _, e := range mustTracklist(t, s, 50).Entries {
		if e.Scene.ID == 2 {
			t.Error("a pair marked as unrelated is listed")
		}
	}
}

func TestSegmentServiceIgnoresSilenceAndCommonMusic(t *testing.T) {
	lib := newFPLibrary()
	for id := uint(1); id <= 100; id++ {
		// Silence and black, then a jingle present in every scene
		lib.add(id, part(fpSilence, 0, 60), part(77, 0, 20), part(1000+uint64(id), 0, 30))
	}
	s, repo := newSegmentTest(lib)
	repo.cfg.VisualEnabled = false
	analyzeAll(t, s, lib)
	if len(repo.rows) != 0 {
		t.Errorf("%d passages found, first %+v", len(repo.rows), repo.rows[0])
	}
}

func TestSegmentServiceWithoutIndex(t *testing.T) {
	lib := segmentLibrary()
	s, repo := newSegmentTest(lib)
	analyzeAll(t, s, lib)
	off := NewSegmentService(repo, lib, nil, nil, nil, zap.NewNop())
	if got := mustTracklist(t, off, 50); len(got.Entries) != 4 || got.Analysis != data.AnalysisSceneOff {
		t.Errorf("stored results must stay readable: %+v", got)
	}
	if st, err := off.Status(); err != nil || st.Available || st.Reason == "" {
		t.Errorf("status = %+v, %v", st, err)
	}
	if _, err := off.Runner().StartRun(data.AnalysisScopeAll, 1); !apperrors.IsConflict(err) {
		t.Errorf("a run must be refused, got %v", err)
	}
	off.Runner().FingerprintCompleted(1)
	if len(lib.kind(data.AnalysisKindSegments)) != 0 {
		t.Error("nothing must be queued without an index")
	}
}

func TestSegmentServiceErrors(t *testing.T) {
	lib := segmentLibrary()
	s, repo := newSegmentTest(lib)
	lib.lookupErr = errors.New("clickhouse is down")
	if _, err := s.process(context.Background(), []data.AnalysisScene{lib.analysisScene(lib.scenes[50])}); !errors.Is(err, lib.lookupErr) {
		t.Errorf("err = %v", err)
	}
	if len(repo.rows) != 0 {
		t.Error("nothing must be stored after a failed lookup")
	}
	if _, err := s.GetTracklist(404); !apperrors.IsNotFound(err) {
		t.Errorf("unknown scene: %v", err)
	}
}

func TestSegmentSettingsValidation(t *testing.T) {
	s, _ := newSegmentTest(newFPLibrary())
	cases := map[string]func(*data.SegmentSettings){
		"min_audio_seconds":   func(c *data.SegmentSettings) { c.MinAudioSeconds = 1 },
		"min_visual_seconds":  func(c *data.SegmentSettings) { c.MinVisualSeconds = math.NaN() },
		"audio_max_bit_error": func(c *data.SegmentSettings) { c.AudioMaxBitError = 20 },
		"visual_max_distance": func(c *data.SegmentSettings) { c.VisualMaxDistance = 0 },
		"max_hash_scenes":     func(c *data.SegmentSettings) { c.MaxHashScenes = 101 },
		"copy_coverage":       func(c *data.SegmentSettings) { c.CopyCoverage = 0.2 },
		"batch_hashes":        func(c *data.SegmentSettings) { c.BatchHashes = 0 },
		"clickhouse_threads":  func(c *data.SegmentSettings) { c.ClickhouseThreads = 0 },
		"pause_ms":            func(c *data.SegmentSettings) { c.PauseMs = -1 },
	}
	for name, change := range cases {
		cfg := data.DefaultSegmentSettings()
		change(&cfg)
		if _, err := s.UpdateSettings(cfg); !apperrors.IsValidation(err) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	if _, err := s.UpdateSettings(data.DefaultSegmentSettings()); err != nil {
		t.Errorf("the defaults are refused: %v", err)
	}
}

// ---- markers and playlist

type fakeTracklistMarkers struct {
	markers []data.MarkerWithTags
	labels  []string // existing labels
	made    []data.UserSceneMarker
}

func (f *fakeTracklistMarkers) ListMarkers(uint, uint) ([]data.MarkerWithTags, error) {
	return f.markers, nil
}

func (f *fakeTracklistMarkers) CreateMarker(userID, sceneID uint, at int, end *int, label, _ string, canCreate bool) (*data.UserSceneMarker, error) {
	if label != "" && !canCreate && !slices.Contains(f.labels, label) {
		return nil, apperrors.NewValidationError("unknown label")
	}
	m := data.UserSceneMarker{UserID: userID, SceneID: sceneID, Timestamp: at, EndTimestamp: end, Label: label}
	f.made = append(f.made, m)
	return &m, nil
}

type fakeTracklistPlaylists struct{ input CreatePlaylistInput }

func (f *fakeTracklistPlaylists) Create(_ *UserAccess, input CreatePlaylistInput) (*data.Playlist, error) {
	f.input = input
	return &data.Playlist{Name: input.Name}, nil
}

func TestTracklistMarkersAndPlaylist(t *testing.T) {
	lib := segmentLibrary()
	s, _ := newSegmentTest(lib)
	markers, playlists := &fakeTracklistMarkers{}, &fakeTracklistPlaylists{}
	s.markers, s.playlists = markers, playlists
	analyzeAll(t, s, lib)
	access := &UserAccess{UserID: 7}

	markers.markers = []data.MarkerWithTags{{UserSceneMarker: data.UserSceneMarker{Timestamp: 61}}}
	res, err := s.CreateMarkers(access, 50)
	if err != nil || res.Created != 3 || res.Existing != 1 || res.Refused != 0 {
		t.Fatalf("result = %+v, %v", res, err)
	}
	if m := markers.made[0]; m.UserID != 7 || m.SceneID != 50 || m.Label != "" || m.EndTimestamp == nil || *m.EndTimestamp <= m.Timestamp {
		t.Errorf("marker = %+v", m)
	}
	markers.made, markers.labels = nil, []string{"Excerpt"}
	markers.markers = make([]data.MarkerWithTags, maxMarkersPerScene-1)
	for i := range markers.markers {
		markers.markers[i].Timestamp = 5000 + 10*i
	}
	if res, err = s.CreateMarkers(access, 50); err != nil || res.Created != 1 || res.Refused != 3 || markers.made[0].Label != "Excerpt" {
		t.Errorf("at the limit: %+v, %v", res, err)
	}

	if _, err := s.CreatePlaylist(access, 50, ""); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(playlists.input.SceneIDs, []uint{1, 2, 3}) || playlists.input.Name != "Tracklist: Scene 50" {
		t.Errorf("playlist = %+v", playlists.input)
	}
	if _, err := s.CreateMarkers(access, 9); !apperrors.IsValidation(err) {
		t.Errorf("a scene without tracklist: %v", err)
	}
}

// ---- scale

// productionLibrary has the durations of the real library (docs/TRACKLISTS.md): half of it
// under a minute, 1 % over an hour; 3 % of the scenes are compilations, 5 % copies.
func productionLibrary(n int) (*fpLibrary, []uint) {
	lib := newFPLibrary()
	var compilations []uint
	for i := 1; i <= n; i++ {
		id := uint(i)
		r := mix64(uint64(i) * 7919)
		var d float64
		switch k := r % 1000; {
		case k < 514:
			d = 10 + float64(r>>12%50)
		case k < 822:
			d = 60 + float64(r>>12%480)
		case k < 989:
			d = 600 + float64(r>>12%1500)
		default:
			d = 3600 + float64(r>>12%1800)
		}
		pick := func(j uint64) uint { return uint(mix64(r^j)%uint64(max(1, i-1))) + 1 }
		switch k := r >> 40 % 100; {
		case i > 100 && k < 3 && d > 300:
			var parts []fpPart
			for at := 0.0; at < d; at += 60 {
				if src := lib.scenes[pick(uint64(at))]; src.duration() > 120 {
					parts = append(parts, part(src.parts[0].content, src.parts[0].from+20, 60))
				} else {
					parts = append(parts, part(uint64(i)<<20|uint64(at), 0, 60))
				}
			}
			lib.add(id, parts...)
			compilations = append(compilations, id)
		case i > 100 && k < 8:
			lib.add(id, lib.scenes[pick(1)].parts...)
		default:
			lib.add(id, part(uint64(i)+10, 0, d))
		}
	}
	return lib, compilations
}

// TestSegmentAnalysisAtScale measures what the analysis costs outside ClickHouse. It runs on a
// small library by default; GOONHUB_SCALE_SCENES=95000 gives the production size (about 3 GB
// of memory) and prints an extrapolation.
func TestSegmentAnalysisAtScale(t *testing.T) {
	n, sample := 800, 800
	if v, err := strconv.Atoi(os.Getenv("GOONHUB_SCALE_SCENES")); err == nil {
		n, sample = v, 3000
		// The memory of the production size matters more than the time
		defer debug.SetGCPercent(debug.SetGCPercent(20))
	}
	lib, compilations := productionLibrary(n)
	s, repo := newSegmentTest(lib)
	begin := time.Now()
	lib.build()
	t.Logf("%d scenes, %d audio hashes, %d frames indexed in %v", n, len(lib.index.audio), len(lib.index.frames), time.Since(begin).Round(time.Millisecond))

	var scenes []data.AnalysisScene
	for i := 0; i < sample; i++ {
		id := uint(1 + i*(n/sample))
		scenes = append(scenes, lib.analysisScene(lib.scenes[id]))
	}
	begin, batches, items := time.Now(), 0, 0
	for rest := scenes; len(rest) > 0; batches++ {
		batch := cutBatch(rest[:min(len(rest), analysisBatchScenes)], repo.cfg.BatchHashes)
		for _, b := range batch {
			items += b.AudioItems + analysisVisualWeight*b.VisualItems
		}
		if _, err := s.process(context.Background(), batch); err != nil {
			t.Fatal(err)
		}
		rest = rest[len(batch):]
	}
	took := time.Since(begin)
	t.Logf("%d scenes in %d batches (%d items), %v, %d passages, %d fingerprints read; whole library: %v in %d batches", sample, batches, items,
		took.Round(time.Millisecond), len(repo.rows), lib.loaded, (took * time.Duration(n) / time.Duration(sample)).Round(time.Second), batches*n/sample)

	// The compilations of the sample must be recognized
	checked, good := 0, 0
	for _, id := range compilations {
		if n != sample && (id-1)%uint(n/sample) != 0 {
			continue
		}
		planted := 0
		for _, p := range lib.scenes[id].parts {
			if p.content < 1<<20 {
				planted++
			}
		}
		if planted < 3 {
			continue
		}
		checked++
		if got := mustTracklist(t, s, id); len(got.Entries)+len(got.Shared) >= planted*8/10 {
			good++
		}
	}
	t.Logf("%d of %d compilations found", good, checked)
	if checked == 0 || good < checked*9/10 {
		t.Errorf("only %d of %d compilations found", good, checked)
	}
}
