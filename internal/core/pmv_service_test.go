package core

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.uber.org/mock/gomock"
	"gorm.io/gorm"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
	"goonhub/internal/mocks"
	"goonhub/internal/pmv"
	"goonhub/pkg/beat"
	"goonhub/pkg/ffmpeg"
)

type pmvPlaylists map[string]*PlaylistDetail

func (p pmvPlaylists) GetByUUID(_ *UserAccess, id string) (*PlaylistDetail, error) {
	if d := p[id]; d != nil {
		return d, nil
	}
	return nil, apperrors.ErrPlaylistForbidden
}

func pmvSettingsRow() *data.PMVSettings {
	return &data.PMVSettings{ID: 1, Enabled: true, MaxTrackMB: 1, MaxTrackMinutes: 1, MaxProjectsPerUser: 3, MaxStorageMBPerUser: 10, MaxCutsPerProject: 200}
}

func newPMVTest(t *testing.T) (*PMVService, *mocks.MockPMVRepository) {
	t.Helper()
	repo := mocks.NewMockPMVRepository(gomock.NewController(t))
	return NewPMVService(repo, pmvPlaylists{}, PMVOptions{MusicDir: t.TempDir(), MarkerDuration: 20}, nil), repo
}

func pmvAccess(id uint, perms ...string) *UserAccess {
	return NewUserAccess(id, "user", false, append([]string{PermScenesView, PermPMVUse}, perms...)...)
}

// clicks is a click track at 120 BPM.
func clicks(seconds int) []float32 {
	out := make([]float32, seconds*beat.SampleRate)
	for at := 0; at < len(out); at += beat.SampleRate / 2 {
		for i := 0; i < 600 && at+i < len(out); i++ {
			out[at+i] = float32(math.Exp(-float64(i)/120) * math.Sin(float64(i)*0.6))
		}
	}
	return out
}

func fakeAudio(seconds int) PMVAudioTools {
	return PMVAudioTools{
		Probe: func(context.Context, string) (*ffmpeg.AudioInfo, error) {
			return &ffmpeg.AudioInfo{Codec: "mp3", Duration: float64(seconds)}, nil
		},
		Package: func(_ context.Context, _, out string, _ *ffmpeg.AudioInfo, _ float64) error {
			return os.WriteFile(out, []byte("packaged"), 0o600)
		},
		Decode: func(context.Context, string, int, float64) ([]float32, error) { return clicks(seconds), nil },
	}
}

func musicFiles(t *testing.T, s *PMVService) []string {
	t.Helper()
	entries, err := os.ReadDir(s.musicDir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

func TestPMVUploadTrack(t *testing.T) {
	s, repo := newPMVTest(t)
	s.audio = fakeAudio(20)
	repo.EXPECT().GetSettings().Return(pmvSettingsRow(), nil).AnyTimes()
	repo.EXPECT().TrackStorage(uint(4)).Return(int64(100), nil)
	repo.EXPECT().CreateTrack(gomock.Any(), int64(10<<20)).Return(nil)

	track, err := s.UploadTrack(context.Background(), 4, `C:\music\My song.mp3`, strings.NewReader("raw"))
	if err != nil {
		t.Fatal(err)
	}
	if track.Name != "My song" || track.UserID != 4 || track.SizeBytes != 8 || math.Abs(track.Rhythm.V.BPM-120) > 1 || len(track.Rhythm.V.Beats) < 30 {
		t.Errorf("track = %+v", track)
	}
	if files := musicFiles(t, s); len(files) != 1 || files[0] != track.Filename || !pmvOwnFile.MatchString(files[0]) {
		t.Errorf("only the packaged file should stay: %v", files)
	}
	f, err := s.TrackFile(track)
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	if _, err := s.TrackFile(&data.PMVTrack{Filename: "../secret"}); !errors.Is(err, apperrors.ErrPMVTrackNotFound) {
		t.Errorf("file outside of the directory: %v", err)
	}
}

func TestPMVUploadRefused(t *testing.T) {
	cases := []struct {
		name  string
		setup func(s *PMVService, repo *mocks.MockPMVRepository)
		body  io.Reader
		code  string
	}{
		{"disabled", func(_ *PMVService, repo *mocks.MockPMVRepository) {
			off := pmvSettingsRow()
			off.Enabled = false
			repo.EXPECT().GetSettings().Return(off, nil)
		}, strings.NewReader("x"), "PMV_DISABLED"},
		{"full", func(_ *PMVService, repo *mocks.MockPMVRepository) {
			repo.EXPECT().TrackStorage(uint(4)).Return(int64(10<<20), nil)
		}, strings.NewReader("x"), "PMV_STORAGE_FULL"},
		{"does not fit", func(_ *PMVService, repo *mocks.MockPMVRepository) {
			repo.EXPECT().TrackStorage(uint(4)).Return(int64(1), nil)
			repo.EXPECT().CreateTrack(gomock.Any(), gomock.Any()).Return(data.ErrPMVStorageLimit)
		}, strings.NewReader("x"), "PMV_STORAGE_FULL"},
		{"too large", nil, bytes.NewReader(make([]byte, 1<<20+1)), "PMV_TRACK_TOO_LARGE"},
		{"not audio", func(s *PMVService, _ *mocks.MockPMVRepository) {
			s.audio.Probe = func(context.Context, string) (*ffmpeg.AudioInfo, error) { return nil, ffmpeg.ErrNotAudio }
		}, strings.NewReader("x"), "PMV_NOT_AUDIO"},
		{"too long", func(s *PMVService, _ *mocks.MockPMVRepository) { s.audio = fakeAudio(70) }, strings.NewReader("x"), "PMV_TRACK_TOO_LONG"},
		{"too long, length hidden", func(s *PMVService, _ *mocks.MockPMVRepository) {
			s.audio = fakeAudio(70)
			s.audio.Probe = func(context.Context, string) (*ffmpeg.AudioInfo, error) { return &ffmpeg.AudioInfo{Codec: "mp3"}, nil }
		}, strings.NewReader("x"), "PMV_TRACK_TOO_LONG"},
		{"too short", func(s *PMVService, _ *mocks.MockPMVRepository) { s.audio = fakeAudio(1) }, strings.NewReader("x"), "PMV_TRACK_TOO_SHORT"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s, repo := newPMVTest(t)
			s.audio = fakeAudio(20)
			if c.setup != nil {
				c.setup(s, repo)
			}
			repo.EXPECT().GetSettings().Return(pmvSettingsRow(), nil).AnyTimes()
			repo.EXPECT().TrackStorage(uint(4)).Return(int64(0), nil).AnyTimes()
			_, err := s.UploadTrack(context.Background(), 4, "a.mp3", c.body)
			if apperrors.GetCode(err) != c.code {
				t.Errorf("error = %v, want %s", err, c.code)
			}
			if files := musicFiles(t, s); len(files) != 0 {
				t.Errorf("files left: %v", files)
			}
		})
	}
}

func TestPMVSweep(t *testing.T) {
	s, repo := newPMVTest(t)
	hex := strings.Repeat("a1", 16)
	old := time.Now().Add(-2 * time.Hour)
	write := func(name string, at time.Time) {
		path := filepath.Join(s.musicDir, name)
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
	}
	used, orphan := strings.Repeat("b2", 16)+".m4a", hex+".m4a"
	write(used, old)
	write(orphan, old)
	write("upload-"+hex+".tmp", old)
	write(strings.Repeat("c3", 16)+".m4a", time.Now())
	write("holiday.m4a", old)
	repo.EXPECT().TrackFiles().Return(map[string]bool{used: true}, nil)
	if n := s.Sweep(); n != 2 {
		t.Errorf("%d files removed", n)
	}
	if files := musicFiles(t, s); len(files) != 3 {
		t.Errorf("left: %v", files)
	}
	// Without the list of the used files, nothing is removed
	write(orphan, old)
	repo.EXPECT().TrackFiles().Return(nil, errors.New("down"))
	if n := s.Sweep(); n != 0 {
		t.Errorf("%d files removed without knowing the used ones", n)
	}
}

func pmvTrack() *data.PMVTrack {
	r := pmv.Rhythm{BPM: 120, BeatsPerBar: 4, Sections: []pmv.Section{{ID: "s1", End: 30, Kind: "build", Energy: 0.5}}}
	for t := 0.0; t < 30; t += 0.5 {
		r.Beats = append(r.Beats, t)
	}
	return &data.PMVTrack{ID: 9, UUID: uuid.New(), UserID: 4, Name: "Song", Duration: 30, Rhythm: data.PMVJSON[pmv.Rhythm]{V: r}}
}

// library serves scenes 1 to 9: 1 to 8 live (7 needs a conversion), 9 trashed. Markers 10x are
// on scene x.
func library(repo *mocks.MockPMVRepository) {
	marker := func(id uint) data.PMVMarker {
		end := 120
		return data.PMVMarker{ID: id, SceneID: id - 100, Timestamp: 60, End: &end, Label: "label", UpdatedAt: time.UnixMilli(5)}
	}
	repo.EXPECT().Scenes(gomock.Any()).DoAndReturn(func(ids []uint) (map[uint]data.PMVScene, error) {
		out := map[uint]data.PMVScene{}
		for _, id := range ids {
			if id >= 1 && id <= 8 {
				sc := data.PMVScene{ID: id, Title: "Scene", Duration: 600, Width: 1920, Height: 1080, StoredPath: "/m/a.mp4", VideoCodec: "h264", AudioCodec: "aac"}
				if id == 7 {
					sc.StoredPath, sc.VideoCodec = "/m/a.wmv", "wmv3"
				}
				out[id] = sc
			}
		}
		return out, nil
	}).AnyTimes()
	repo.EXPECT().Markers(gomock.Any(), gomock.Any()).DoAndReturn(func(user uint, ids []uint) (map[uint]data.PMVMarker, error) {
		out := map[uint]data.PMVMarker{}
		for _, id := range ids {
			if user == 4 && id > 100 && id <= 108 {
				out[id] = marker(id)
			}
		}
		return out, nil
	}).AnyTimes()
	repo.EXPECT().SceneMarkers(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(_ uint, scenes []uint, _ int) ([]data.PMVMarker, error) {
		out := []data.PMVMarker{}
		for _, id := range scenes {
			if id == 1 {
				out = append(out, marker(101))
			}
		}
		return out, nil
	}).AnyTimes()
	repo.EXPECT().Signals(gomock.Any(), gomock.Any()).Return(map[uint]data.PMVSignals{2: {Climaxes: []float64{300}, Os: 1}}, nil).AnyTimes()
	repo.EXPECT().UserNames(gomock.Any()).Return(map[uint]string{4: "owner"}, nil).AnyTimes()
}

func TestPMVCandidates(t *testing.T) {
	s, repo := newPMVTest(t)
	library(repo)
	s.playlists = pmvPlaylists{"pl": {Markers: []PlaylistMarkerEntry{{Marker: PlaylistMarkerInfo{ID: 103}}}}}
	repo.EXPECT().FilterMarkers(uint(4), gomock.Any(), pmvPoolMarkers).DoAndReturn(func(_ uint, opts data.MarkerListOptions, _ int) ([]data.PMVMarker, error) {
		if opts.Seed != 7 || len(opts.Labels) != 1 || !opts.RangesOnly {
			t.Errorf("filter = %+v", opts)
		}
		return []data.PMVMarker{{ID: 104, SceneID: 4, Timestamp: 590, Label: "x"}}, nil
	})
	sources := []data.PMVSource{
		{Kind: data.PMVSourcePicked, SceneIDs: []uint{1, 2, 7, 9}, MarkerIDs: []uint{105, 999}},
		{Kind: data.PMVSourceMarkers, Labels: []string{"x"}, RangesOnly: true},
		{Kind: data.PMVSourcePlaylist, PlaylistUUID: "pl"},
		{Kind: data.PMVSourcePlaylist, PlaylistUUID: "gone"},
	}
	got, err := s.candidates(pmvAccess(4), sources, 7, false)
	if err != nil {
		t.Fatal(err)
	}
	byScene := map[uint][]pmv.Candidate{}
	for _, c := range got {
		byScene[c.SceneID] = append(byScene[c.SceneID], c)
	}
	if len(byScene[1]) != 1 || byScene[1][0].MarkerID != 101 {
		t.Errorf("a scene with markers gives its markers: %+v", byScene[1])
	}
	if len(byScene[2]) != pmvSceneWindows || byScene[2][0].Strength != 1 || !byScene[2][0].Direct {
		t.Errorf("a scene without marker gives passages, the O first: %+v", byScene[2])
	}
	if len(byScene[3]) != 1 || len(byScene[4]) != 1 || len(byScene[5]) != 1 || len(byScene[9]) != 0 {
		t.Errorf("pool = %+v", byScene)
	}
	if byScene[4][0].End != 600 {
		t.Errorf("a marker without an end stops at the end of the scene: %+v", byScene[4][0])
	}
	if len(byScene[7]) == 0 || byScene[7][0].Direct {
		t.Errorf("scene to convert = %+v", byScene[7])
	}
	s.transcoding = func() bool { return false }
	got, _ = s.candidates(pmvAccess(4), sources[:1], 7, false)
	for _, c := range got {
		if c.SceneID == 7 {
			t.Error("a scene the server may not convert cannot be used")
		}
	}
}

func TestPMVNormalizeSources(t *testing.T) {
	out, err := normalizePMVSources([]data.PMVSource{{Kind: data.PMVSourceActor, ActorID: 3, TagID: 8, Labels: []string{"x"}}})
	if err != nil || out[0].TagID != 0 || out[0].Labels != nil {
		t.Errorf("%+v %v", out, err)
	}
	for name, src := range map[string]data.PMVSource{
		"kind": {Kind: "folder"}, "playlist": {Kind: "playlist"}, "actor": {Kind: "actor"}, "tag": {Kind: "tag"},
		"picked": {Kind: "picked", SceneIDs: make([]uint, pmvMaxPicked+1)}, "labels": {Kind: "markers", Labels: make([]string, 201)},
	} {
		if _, err := normalizePMVSources([]data.PMVSource{src}); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := normalizePMVSources(make([]data.PMVSource, pmvMaxSources+1)); err == nil {
		t.Error("too many sources accepted")
	}
}

func TestPMVCreateAndEdit(t *testing.T) {
	s, repo := newPMVTest(t)
	library(repo)
	track := pmvTrack()
	repo.EXPECT().GetSettings().Return(pmvSettingsRow(), nil).AnyTimes()
	repo.EXPECT().GetTrack(uint(4), track.UUID).Return(track, nil).AnyTimes()
	repo.EXPECT().GetTrackByID(uint(9)).Return(track, nil).AnyTimes()
	repo.EXPECT().CreateProject(gomock.Any(), 3).DoAndReturn(func(p *data.PMVProject, _ int) error { p.ID, p.UUID, p.Version = 1, uuid.New(), 1; return nil })
	in := PMVEditInput{TrackUUID: track.UUID.String(), Sources: []data.PMVSource{{Kind: data.PMVSourcePicked, SceneIDs: []uint{1, 2, 3, 4, 5, 9}}}, Settings: pmv.DefaultSettings()}
	view, err := s.CreateProject(pmvAccess(4), "", in)
	if err != nil {
		t.Fatal(err)
	}
	cuts := view.Project.Cuts.V
	if view.Project.Name != "Song" || !view.Mine || view.OwnerName != "owner" || len(cuts) < 8 || view.Stats.Cuts != len(cuts) || len(view.Media.Scenes) < 4 {
		t.Errorf("view = %+v", view)
	}

	in.Cuts = cuts
	in.Cuts[2].Locked = true
	in.Settings.Seed = 50
	edit, err := s.Generate(pmvAccess(4), in)
	if err != nil {
		t.Fatal(err)
	}
	kept := false
	for _, c := range edit.Cuts {
		kept = kept || c == cuts[2]
	}
	if !kept {
		t.Error("the locked cut was lost")
	}
	alts, err := s.Alternatives(pmvAccess(4), in, 1, 3, 0)
	if err != nil || len(alts.Cuts) != 3 {
		t.Errorf("alternatives = %+v, %v", alts, err)
	}
	if _, err := s.Alternatives(pmvAccess(4), in, 999, 3, 0); !errors.Is(err, apperrors.ErrPMVNoExcerpt) {
		t.Errorf("index out of the edit: %v", err)
	}
	in.Sources, in.Cuts = []data.PMVSource{{Kind: data.PMVSourcePicked, SceneIDs: []uint{9}}}, nil
	if _, err := s.Generate(pmvAccess(4), in); !errors.Is(err, apperrors.ErrPMVNoExcerpt) {
		t.Errorf("only a trashed scene: %v", err)
	}

	moments, err := s.Resolve(pmvAccess(4), []uint{2, 9}, []uint{101, 999})
	if err != nil || len(moments.Moments) != 2 || moments.Moments[0].Start != 280 || moments.Moments[1].Start != 60 {
		t.Errorf("moments = %+v, %v", moments, err)
	}
}

func TestPMVUpdateProject(t *testing.T) {
	s, repo := newPMVTest(t)
	track := pmvTrack()
	stored := func() *data.PMVProject {
		return &data.PMVProject{ID: 1, UUID: uuid.New(), UserID: 4, TrackID: 9, Name: "Old", Version: 5}
	}
	repo.EXPECT().GetSettings().Return(pmvSettingsRow(), nil).AnyTimes()
	repo.EXPECT().GetTrackByID(uint(9)).Return(track, nil).AnyTimes()
	repo.EXPECT().MutateProject(uint(4), gomock.Any(), gomock.Any()).DoAndReturn(func(_ uint, _ uuid.UUID, fn func(*data.PMVProject) error) (*data.PMVProject, error) {
		p := stored()
		if err := fn(p); err != nil {
			return nil, err
		}
		return p, nil
	}).AnyTimes()
	id, name := uuid.NewString(), "New"
	settings := pmv.Settings{Fit: "nonsense"}
	cuts := []pmv.Cut{{ID: "a", SceneID: 1, In: 5, Out: 35, Start: 0, End: 30}}
	p, err := s.UpdateProject(4, id, PMVProjectInput{ExpectedVersion: 5, Name: &name, Settings: &settings, Cuts: &cuts})
	if err != nil || p.Name != "New" || p.Settings.V.Fit != pmv.FitBlur || len(p.Cuts.V) != 1 {
		t.Errorf("updated = %+v, %v", p, err)
	}
	if _, err := s.UpdateProject(4, id, PMVProjectInput{ExpectedVersion: 4}); !errors.Is(err, apperrors.ErrPMVVersionConflict) {
		t.Errorf("older version: %v", err)
	}
	cuts[0].End = 12
	if _, err := s.UpdateProject(4, id, PMVProjectInput{ExpectedVersion: 5, Cuts: &cuts}); !apperrors.IsValidation(err) {
		t.Errorf("edit shorter than the music: %v", err)
	}
	if _, err := s.UpdateProject(4, "nope", PMVProjectInput{}); !errors.Is(err, apperrors.ErrPMVProjectNotFound) {
		t.Errorf("invalid uuid: %v", err)
	}
}

func TestPMVSharedProject(t *testing.T) {
	s, repo := newPMVTest(t)
	library(repo)
	id := uuid.New()
	repo.EXPECT().GetTrackByID(uint(9)).Return(pmvTrack(), nil).AnyTimes()
	visibility := "friends"
	repo.EXPECT().GetProject(id).DoAndReturn(func(uuid.UUID) (*data.PMVProject, error) {
		p := &data.PMVProject{ID: 1, UUID: id, UserID: 4, TrackID: 9, Visibility: visibility}
		p.Sources.V = []data.PMVSource{{Kind: data.PMVSourcePicked, SceneIDs: []uint{1}}}
		p.Cuts.V = []pmv.Cut{{ID: "a", SceneID: 1, MarkerID: 101, Label: "private label"}, {ID: "b", SceneID: 9}}
		return p, nil
	}).AnyTimes()
	repo.EXPECT().ProjectVisible(uint(5), uint(1)).Return(true, nil).AnyTimes()
	repo.EXPECT().ProjectVisible(uint(6), uint(1)).Return(false, nil).AnyTimes()

	view, err := s.Project(pmvAccess(5, PermPMVViewShared), id.String())
	if err != nil {
		t.Fatal(err)
	}
	cuts := view.Project.Cuts.V
	if view.Mine || len(view.Project.Sources.V) != 0 || cuts[0].MarkerID != 0 || cuts[0].Label != "" || cuts[0].SceneID != 1 || cuts[1].SceneID != 0 {
		t.Errorf("what another user gets: %+v", view.Project)
	}
	if _, ok := view.Media.Scenes[9]; ok {
		t.Error("a trashed scene is given")
	}
	mine, err := s.Project(pmvAccess(4), id.String())
	if err != nil || !mine.Mine || mine.Project.Cuts.V[0].Label == "" || mine.Project.Cuts.V[1].SceneID != 9 {
		t.Errorf("what the owner gets: %+v, %v", mine, err)
	}
	refused := func(what string, viewer *UserAccess) {
		t.Helper()
		if _, err := s.Project(viewer, id.String()); !errors.Is(err, apperrors.ErrPMVProjectNotFound) {
			t.Errorf("%s: %v", what, err)
		}
		if _, err := s.ProjectTrack(viewer, id.String()); !errors.Is(err, apperrors.ErrPMVProjectNotFound) {
			t.Errorf("%s, music: %v", what, err)
		}
	}
	refused("not in the audience", pmvAccess(6, PermPMVViewShared))
	refused("without the permission", pmvAccess(5))
	visibility = "private"
	refused("private", pmvAccess(5, PermPMVViewShared))
	refused("private, for an administrator", NewUserAccess(1, "admin", true))
	if _, err := s.DuplicateProject(pmvAccess(5, PermPMVViewShared), id.String()); err == nil {
		t.Error("another user's project duplicated")
	}
}

func TestPMVVisibility(t *testing.T) {
	s, repo := newPMVTest(t)
	id := uuid.New()
	current := "private"
	repo.EXPECT().GetProject(id).DoAndReturn(func(uuid.UUID) (*data.PMVProject, error) {
		return &data.PMVProject{ID: 1, UUID: id, UserID: 4, Visibility: current}, nil
	}).AnyTimes()
	repo.EXPECT().SetVisibility(uint(1), gomock.Any()).DoAndReturn(func(_ uint, v string) error { current = v; return nil }).AnyTimes()
	try := func(viewer *UserAccess, v string) string {
		_, err := s.SetVisibility(viewer, id.String(), v)
		if err == nil {
			return ""
		}
		return apperrors.GetCode(err)
	}
	sharer, publisher := pmvAccess(4, PermPMVShare), pmvAccess(4, PermPMVPublish)
	for _, c := range []struct {
		viewer     *UserAccess
		visibility string
		want       string
	}{
		{pmvAccess(4), "friends", "PMV_SHARE_FORBIDDEN"}, {sharer, "public", "PMV_PUBLISH_FORBIDDEN"}, {sharer, "everyone", "VALIDATION_ERROR"},
		{sharer, "friends", ""}, {pmvAccess(4), "friends", ""}, {pmvAccess(4), "private", ""}, {publisher, "public", ""},
	} {
		if got := try(c.viewer, c.visibility); got != c.want {
			t.Errorf("%s: %q, want %q", c.visibility, got, c.want)
		}
	}
	if err := s.Unpublish(pmvAccess(8, PermPMVModerate), id.String()); err != nil || current != "private" {
		t.Errorf("unpublish: %v, now %s", err, current)
	}
	current = "friends"
	if err := s.Unpublish(pmvAccess(8, PermPMVModerate), id.String()); err != nil || current != "friends" {
		t.Errorf("unpublish only takes public ones: %v, now %s", err, current)
	}
}

func TestPMVSettingsAndDeletion(t *testing.T) {
	s, repo := newPMVTest(t)
	bad := *pmvSettingsRow()
	bad.MaxTrackMinutes = 500
	if _, err := s.UpdateSettings(bad); !apperrors.IsValidation(err) {
		t.Errorf("out of range: %v", err)
	}
	repo.EXPECT().UpdateSettings(gomock.Any()).Return(nil)
	if _, err := s.UpdateSettings(*pmvSettingsRow()); err != nil {
		t.Error(err)
	}
	id := uuid.New()
	repo.EXPECT().DeleteTrack(uint(4), id).Return("", data.ErrPMVTrackInUse)
	if err := s.DeleteTrack(4, id.String()); !errors.Is(err, apperrors.ErrPMVTrackInUse) {
		t.Errorf("track in use: %v", err)
	}
	repo.EXPECT().DeleteTrack(uint(4), id).Return("", gorm.ErrRecordNotFound)
	if err := s.DeleteTrack(4, id.String()); !errors.Is(err, apperrors.ErrPMVTrackNotFound) {
		t.Errorf("unknown track: %v", err)
	}
	name := strings.Repeat("d4", 16) + ".m4a"
	if err := os.WriteFile(filepath.Join(s.musicDir, name), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	repo.EXPECT().DeleteTrack(uint(4), id).Return(name, nil)
	if err := s.DeleteTrack(4, id.String()); err != nil || len(musicFiles(t, s)) != 0 {
		t.Errorf("deletion: %v, left %v", err, musicFiles(t, s))
	}
	repo.EXPECT().DeleteProject(uint(4), id).Return(false, nil)
	if err := s.DeleteProject(4, id.String()); !errors.Is(err, apperrors.ErrPMVProjectNotFound) {
		t.Errorf("unknown project: %v", err)
	}
}
