package data

import (
	"errors"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"gorm.io/gorm"
)

// Integration tests of the scene repository on the disposable import test database
// (GOONHUB_TEST_IMPORT_POSTGRES_DSN): which reads see the scenes in the trash and those whose
// file is missing (soft deleted), and what the partial updates leave alone.

type sceneStates struct {
	db                     *gorm.DB
	repo                   *SceneRepositoryImpl
	base                   string
	storage                StoragePath
	live, trashed, missing *Scene
}

func newSceneStates(t *testing.T) *sceneStates {
	t.Helper()
	db := importTestDB(t)
	f := &sceneStates{db: db, repo: NewSceneRepository(db), base: "/scene-states/" + uuid.NewString()[:8]}
	f.storage = StoragePath{Name: f.base, Path: f.base}
	must(t, db.Create(&f.storage).Error)
	t.Cleanup(func() {
		db.Unscoped().Where("storage_path_id = ?", f.storage.ID).Delete(&Scene{})
		db.Delete(&f.storage)
	})
	f.live, f.trashed, f.missing = f.scene(t, "live"), f.scene(t, "trashed"), f.scene(t, "missing")
	if _, err := f.repo.MoveToTrash(f.trashed.ID); err != nil {
		t.Fatal(err)
	}
	must(t, f.repo.MarkAsMissing(f.missing.ID))
	return f
}

func (f *sceneStates) scene(t *testing.T, name string, change ...func(*Scene)) *Scene {
	t.Helper()
	s := &Scene{Title: name, StoredPath: f.base + "/" + name + ".mp4", OriginalFilename: name + f.base, Size: 77, Duration: 10,
		StoragePathID: &f.storage.ID, ProcessingStatus: "pending", Tags: pq.StringArray{}, Actors: pq.StringArray{}}
	for _, c := range change {
		c(s)
	}
	must(t, f.repo.Create(s))
	return s
}

// names returns the names of the scenes of the fixture among the ids, sorted.
func (f *sceneStates) names(ids []uint) []string {
	out := []string{}
	for _, s := range []*Scene{f.live, f.trashed, f.missing} {
		if slices.Contains(ids, s.ID) {
			out = append(out, s.Title)
		}
	}
	return out
}

func idsOf(scenes []Scene) []uint {
	out := make([]uint, len(scenes))
	for i, s := range scenes {
		out[i] = s.ID
	}
	return out
}

func TestSceneRepository_WhoSeesWhat(t *testing.T) {
	f := newSceneStates(t)
	three := []uint{f.missing.ID, f.trashed.ID, f.live.ID}
	scenes := func(read func() ([]Scene, error)) func() ([]uint, error) {
		return func() ([]uint, error) {
			s, err := read()
			return idsOf(s), err
		}
	}
	live, all := []string{"live"}, []string{"live", "trashed", "missing"}
	for name, tc := range map[string]struct {
		read func() ([]uint, error)
		want []string
	}{
		"List":                        {scenes(func() ([]Scene, error) { s, _, err := f.repo.List(1, 100000); return s, err }), live},
		"GetAll":                      {scenes(f.repo.GetAll), live},
		"GetByIDs":                    {scenes(func() ([]Scene, error) { return f.repo.GetByIDs(three) }), live},
		"GetByIDsIncludingTrashed":    {scenes(func() ([]Scene, error) { return f.repo.GetByIDsIncludingTrashed(three) }), all},
		"GetPendingProcessing":        {scenes(f.repo.GetPendingProcessing), live},
		"GetAllJobTargets":            {scenes(f.repo.GetAllJobTargets), live},
		"GetAllWithStoragePath":       {scenes(f.repo.GetAllWithStoragePath), live},
		"GetScenesNeedingFingerprint": {scenes(func() ([]Scene, error) { return f.repo.GetScenesNeedingFingerprint(100000) }), live},
		"ListTrashed":                 {scenes(func() ([]Scene, error) { s, _, err := f.repo.ListTrashed(1, 100000); return s, err }), []string{"trashed"}},
		"GetSceneIDsWithoutPornDBID":  {f.repo.GetSceneIDsWithoutPornDBID, live},
		"GetSceneIDsWithPornDBID":     {f.repo.GetSceneIDsWithPornDBID, []string{}},
		"GetScenePathsForMissingFiles": {func() ([]uint, error) {
			entries, err := f.repo.GetScenePathsForMissingDetection()
			ids := make([]uint, len(entries))
			for i, e := range entries {
				ids[i] = e.ID
			}
			return ids, err
		}, live},
		"GetScanLookupEntries": {func() ([]uint, error) {
			entries, err := f.repo.GetScanLookupEntries()
			var ids []uint
			for _, e := range entries {
				if e.ID == f.trashed.ID && (!e.IsTrashed || e.IsDeleted) || e.ID == f.missing.ID && (e.IsTrashed || !e.IsDeleted) || e.ID == f.live.ID && (e.IsTrashed || e.IsDeleted) {
					return nil, errors.New("wrong state of an entry")
				}
				ids = append(ids, e.ID)
			}
			return ids, err
		}, all},
	} {
		ids, err := tc.read()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := f.names(ids); !slices.Equal(got, tc.want) {
			t.Errorf("%s = %v, want %v", name, got, tc.want)
		}
	}

	// The order of the ids asked is kept
	if ordered, err := f.repo.GetByIDsIncludingTrashed(three); err != nil || !slices.Equal(idsOf(ordered), three) {
		t.Errorf("order = %v, want %v (%v)", idsOf(ordered), three, err)
	}
	for _, s := range []*Scene{f.trashed, f.missing} {
		if _, err := f.repo.GetByID(s.ID); !errors.Is(err, gorm.ErrRecordNotFound) {
			t.Errorf("GetByID of the %s scene: %v", s.Title, err)
		}
		if got, err := f.repo.GetByIDIncludingTrashed(s.ID); err != nil || got.ID != s.ID {
			t.Errorf("GetByIDIncludingTrashed of the %s scene: %v", s.Title, err)
		}
	}
	paths, err := f.repo.GetAllStoredPathSet()
	must(t, err)
	for s, want := range map[*Scene]bool{f.live: true, f.trashed: false, f.missing: false} {
		if _, ok := paths[s.StoredPath]; ok != want {
			t.Errorf("path of the %s scene in the set = %v, want %v", s.Title, ok, want)
		}
	}
	// A file that moved is recognized even when its scene was marked as missing
	moved, err := f.repo.GetBySizeAndFilename(f.missing.Size, f.missing.OriginalFilename)
	if err != nil || moved == nil || moved.ID != f.missing.ID {
		t.Fatalf("moved file = %+v, %v", moved, err)
	}
	if none, err := f.repo.GetBySizeAndFilename(78, f.missing.OriginalFilename); err != nil || none != nil {
		t.Fatalf("another size = %+v, %v", none, err)
	}
}

func TestSceneRepository_TrashAndMissingFiles(t *testing.T) {
	f := newSceneStates(t)
	expired := func(days int) []string {
		scenes, err := f.repo.GetExpiredTrashScenes(days)
		must(t, err)
		return f.names(idsOf(scenes))
	}
	must(t, f.db.Unscoped().Model(&Scene{}).Where("id = ?", f.trashed.ID).Update("trashed_at", time.Now().AddDate(0, 0, -3)).Error)
	if got := expired(2); !slices.Equal(got, []string{"trashed"}) {
		t.Fatalf("older than 2 days = %v", got)
	}
	if got := expired(4); len(got) != 0 {
		t.Fatalf("older than 4 days = %v", got)
	}

	// Trashed, then back; missing, then back
	must(t, f.repo.RestoreFromTrash(f.trashed.ID))
	must(t, f.repo.Restore(f.missing.ID))
	back, err := f.repo.GetByIDs([]uint{f.trashed.ID, f.missing.ID})
	if err != nil || len(back) != 2 {
		t.Fatalf("restored = %v, %v", idsOf(back), err)
	}
	if got := expired(2); len(got) != 0 {
		t.Fatalf("a restored scene is still to delete: %v", got)
	}

	// Delete leaves the row (missing), never touches a trashed scene; HardDelete removes both
	if _, err := f.repo.MoveToTrash(f.trashed.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.repo.Delete(f.trashed.ID); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("Delete of a trashed scene: %v", err)
	}
	must(t, f.repo.Delete(f.live.ID))
	for _, s := range []*Scene{f.live, f.trashed} {
		if gone, err := f.repo.HardDelete(s.ID); err != nil || gone.StoredPath != s.StoredPath {
			t.Fatalf("HardDelete of the %s scene = %+v, %v", s.Title, gone, err)
		}
		if _, err := f.repo.GetByIDIncludingTrashed(s.ID); !errors.Is(err, gorm.ErrRecordNotFound) {
			t.Fatalf("the %s scene is still there: %v", s.Title, err)
		}
	}
	if _, err := f.repo.HardDelete(f.live.ID); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("HardDelete twice: %v", err)
	}
}

func TestSceneRepository_PartialUpdates(t *testing.T) {
	f := newSceneStates(t)
	id := f.live.ID
	read := func() *Scene {
		t.Helper()
		s, err := f.repo.GetByID(id)
		must(t, err)
		return s
	}
	day := time.Date(2020, 2, 3, 0, 0, 0, 0, time.UTC)
	must(t, f.repo.UpdateSceneMetadata(id, "Title", "Words", "Studio", &day, "ext-1"))
	must(t, f.repo.UpdateDetails(id, "Title 2", "Words 2", nil))
	if s := read(); s.Title != "Title 2" || s.Studio != "Studio" || s.PornDBSceneID != "ext-1" || s.ReleaseDate == nil || !s.ReleaseDate.Equal(day) {
		t.Fatalf("no date given: %+v", s)
	}
	must(t, f.repo.UpdateDetails(id, "Title 2", "Words 2", &time.Time{}))
	if s := read(); s.ReleaseDate != nil {
		t.Fatalf("the date was not cleared: %v", s.ReleaseDate)
	}

	must(t, f.repo.UpdateOriginAndType(id, "web", ""))
	must(t, f.repo.UpdateOriginAndType(id, "", "professional"))
	must(t, f.repo.UpdateOriginAndType(id, "", ""))
	if s := read(); s.Origin != "web" || s.Type != "professional" {
		t.Fatalf("origin %q, type %q", s.Origin, s.Type)
	}
	must(t, f.repo.UpdateProcessingStatus(id, "failed", "no video"))
	if s := read(); s.ProcessingStatus != "failed" || s.ProcessingError != "no video" {
		t.Fatalf("processing = %q %q", s.ProcessingStatus, s.ProcessingError)
	}

	// Only the fingerprint given is replaced
	must(t, f.repo.UpdateFingerprint(id, "dual", []byte{1, 2}, []byte{3}))
	must(t, f.repo.UpdateFingerprint(id, "dual", nil, []byte{4}))
	audio, visual, err := f.repo.GetFingerprints(id)
	if err != nil || !slices.Equal(audio, []byte{1, 2}) || !slices.Equal(visual, []byte{4}) {
		t.Fatalf("fingerprints = %v %v, %v", audio, visual, err)
	}
	moved := f.base + "/elsewhere.mp4"
	must(t, f.repo.UpdateStoredPath(id, moved, &f.storage.ID))
	if found, err := f.repo.GetByStoredPath(moved); err != nil || found == nil || found.ID != id {
		t.Fatalf("by path = %+v, %v", found, err)
	}
	if there, err := f.repo.ExistsByStoredPath(f.live.StoredPath); err != nil || there {
		t.Fatalf("the old path exists = %v, %v", there, err)
	}
}

// The scenes a bulk run queues are those without the output of the phase and without a job.
func TestSceneRepository_ScenesNeedingPhase(t *testing.T) {
	f := newSceneStates(t)
	unread := f.scene(t, "unread", func(s *Scene) { s.Duration = 0 })
	done := f.scene(t, "done", func(s *Scene) {
		s.ThumbnailPath, s.SpriteSheetPath, s.PreviewVideoPath = "t", "s", "p"
	})
	must(t, f.repo.UpdateFingerprint(done.ID, "dual", nil, nil))
	queued := f.scene(t, "queued")
	job := &JobHistory{JobID: uuid.NewString(), SceneID: queued.ID, Phase: "sprites", Status: JobStatusRunning}
	must(t, f.db.Create(job).Error)
	t.Cleanup(func() { f.db.Delete(job) })

	names := map[uint]string{}
	for _, s := range []*Scene{f.live, f.trashed, f.missing, unread, done, queued} {
		names[s.ID] = s.Title
	}
	for phase, want := range map[string][]string{
		"metadata":            {"unread"},
		"thumbnail":           {"live", "queued"},
		"sprites":             {"live"},
		"animated_thumbnails": {"live", "queued"},
		"fingerprint":         {"live", "queued"},
		"integrity":           {"done", "live", "queued", "unread"},
		"unknown":             nil,
	} {
		scenes, err := f.repo.GetScenesNeedingPhase(phase)
		must(t, err)
		found := map[string]bool{}
		for _, s := range scenes {
			if name, ok := names[s.ID]; ok {
				found[name] = true
			}
		}
		if got := slices.Sorted(maps.Keys(found)); !slices.Equal(got, want) {
			t.Errorf("%s = %v, want %v", phase, got, want)
		}
	}
}

func TestUserAndRevokedTokenRepositories(t *testing.T) {
	db := importTestDB(t)
	users, tokens := NewUserRepository(db), NewRevokedTokenRepository(db)
	name := "user-repo-" + uuid.NewString()[:8]
	u := &User{Username: name, Password: "old", Role: "user"}
	must(t, users.Create(u))
	t.Cleanup(func() { db.Delete(u) })
	if err := users.Create(&User{Username: name, Password: "x", Role: "user"}); err == nil {
		t.Fatal("two users with the same name")
	}
	must(t, users.UpdatePassword(u.ID, "new"))
	must(t, users.UpdateUsername(u.ID, name+"-2"))
	must(t, users.UpdateLastLogin(u.ID))
	got, err := users.GetByUsername(name + "-2")
	if err != nil || got.ID != u.ID || got.Password != "new" || got.LastLoginAt == nil || got.Role != "user" {
		t.Fatalf("user = %+v, %v", got, err)
	}
	if exists, err := users.Exists(name); err != nil || exists {
		t.Fatalf("the old name exists = %v, %v", exists, err)
	}

	hash := func(s string) string { return name + s }
	t.Cleanup(func() { db.Where("token_hash LIKE ?", name+"%").Delete(&RevokedToken{}) })
	must(t, tokens.Create(&RevokedToken{TokenHash: hash("live"), ExpiresAt: time.Now().Add(time.Hour)}))
	must(t, tokens.Create(&RevokedToken{TokenHash: hash("old"), ExpiresAt: time.Now().Add(-time.Hour)}))
	for token, want := range map[string]bool{"live": true, "old": false, "unknown": false} {
		if revoked, err := tokens.IsRevoked(hash(token)); err != nil || revoked != want {
			t.Errorf("%s token revoked = %v, %v", token, revoked, err)
		}
	}
	must(t, tokens.CleanupExpired())
	var left []string
	must(t, db.Model(&RevokedToken{}).Where("token_hash LIKE ?", name+"%").Pluck("token_hash", &left).Error)
	if !slices.Equal(left, []string{hash("live")}) {
		t.Fatalf("after the cleanup = %v", left)
	}
}
