package data

import (
	"bytes"
	"testing"

	"github.com/google/uuid"
	"github.com/lib/pq"
)

// The fingerprints are not mapped on Scene: writing a loaded scene back must keep them, and
// GetFingerprints must return what UpdateFingerprint stored.
func TestSceneFingerprintsStayOutOfScene(t *testing.T) {
	db := importTestDB(t)
	repo := &SceneRepositoryImpl{DB: db}
	scene := Scene{Title: "fp-" + uuid.NewString()[:8], StoredPath: "/tmp/fp-" + uuid.NewString(), Tags: pq.StringArray{}, Actors: pq.StringArray{}}
	if err := db.Create(&scene).Error; err != nil {
		t.Fatalf("create scene: %v", err)
	}
	t.Cleanup(func() { db.Unscoped().Delete(&Scene{}, scene.ID) })

	audio, visual := []byte{1, 2, 3, 4}, []byte{9, 8, 7, 6, 5, 4, 3, 2}
	if err := repo.UpdateFingerprint(scene.ID, "dual", audio, visual); err != nil {
		t.Fatalf("update fingerprint: %v", err)
	}
	loaded, err := repo.GetByID(scene.ID)
	if err != nil {
		t.Fatalf("get scene: %v", err)
	}
	loaded.Title = loaded.Title + "-renamed"
	if err := db.Save(loaded).Error; err != nil {
		t.Fatalf("save scene: %v", err)
	}
	gotAudio, gotVisual, err := repo.GetFingerprints(scene.ID)
	if err != nil {
		t.Fatalf("get fingerprints: %v", err)
	}
	if !bytes.Equal(gotAudio, audio) || !bytes.Equal(gotVisual, visual) {
		t.Fatalf("fingerprints changed: audio %v visual %v", gotAudio, gotVisual)
	}
	if a, v, err := repo.GetFingerprints(0); err != nil || a != nil || v != nil {
		t.Fatalf("missing scene: %v %v %v", a, v, err)
	}
}
