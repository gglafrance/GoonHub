package core

import (
	"errors"
	"reflect"
	"testing"

	"goonhub/internal/data"

	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
	"gorm.io/gorm"
)

// The bulk updates of tags and of actors behave the same: the same scenario runs on both.
func TestBulkUpdateAssociations(t *testing.T) {
	dbErr := errors.New("db down")
	sceneIDs, ids := []uint{1, 2}, []uint{7, 8}

	for _, kind := range []string{"tag", "actor"} {
		t.Run(kind, func(t *testing.T) {
			svc, _, _, sceneRepo, tagRepo, actorRepo, _ := newTestExplorerService(t)
			log, logs := observer.New(zap.InfoLevel)
			svc.logger = zap.New(log)
			svc.eventBus = NewEventBus(zap.NewNop())
			_, events := svc.eventBus.Subscribe()
			indexer := &bulkRecordingIndexer{}
			svc.SetIndexer(indexer)

			update := func(sceneIDs []uint, mode string) (int, error) {
				if kind == "tag" {
					return svc.BulkUpdateTags(BulkUpdateTagsRequest{SceneIDs: sceneIDs, TagIDs: ids, Mode: mode})
				}
				return svc.BulkUpdateActors(BulkUpdateActorsRequest{SceneIDs: sceneIDs, ActorIDs: ids, Mode: mode})
			}
			// found is how many of the two entities exist
			expectEntities := func(found int, err error) {
				if kind == "tag" {
					tagRepo.EXPECT().GetByIDs(ids).Return(make([]data.Tag, found), err)
				} else {
					actorRepo.EXPECT().GetByIDs(ids).Return(make([]data.Actor, found), err)
				}
			}
			expectWrite := map[string]func() *gomock.Call{
				"add":     func() *gomock.Call { return tagRepo.EXPECT().BulkAddTagsToScenes(sceneIDs, ids) },
				"remove":  func() *gomock.Call { return tagRepo.EXPECT().BulkRemoveTagsFromScenes(sceneIDs, ids) },
				"replace": func() *gomock.Call { return tagRepo.EXPECT().BulkReplaceTagsForScenes(sceneIDs, ids) },
			}
			if kind == "actor" {
				expectWrite = map[string]func() *gomock.Call{
					"add":     func() *gomock.Call { return actorRepo.EXPECT().BulkAddActorsToScenes(sceneIDs, ids) },
					"remove":  func() *gomock.Call { return actorRepo.EXPECT().BulkRemoveActorsFromScenes(sceneIDs, ids) },
					"replace": func() *gomock.Call { return actorRepo.EXPECT().BulkReplaceActorsForScenes(sceneIDs, ids) },
				}
			}
			refused := func(sceneIDs []uint, mode, want string) {
				t.Helper()
				if n, err := update(sceneIDs, mode); n != 0 || err == nil || err.Error() != want {
					t.Errorf("%s: %d %v, want %q", mode, n, err, want)
				}
			}

			refused(nil, "nope", "at least one scene ID is required")
			refused(sceneIDs, "nope", "mode must be 'add', 'remove', or 'replace'")
			sceneRepo.EXPECT().GetByIDs(sceneIDs).Return(nil, dbErr)
			refused(sceneIDs, "add", "failed to verify scenes: db down")
			sceneRepo.EXPECT().GetByIDs(sceneIDs).Return(make([]data.Scene, 1), nil)
			refused(sceneIDs, "add", "one or more scenes not found")

			scenes := []data.Scene{{ID: 1}, {ID: 2}}
			sceneRepo.EXPECT().GetByIDs(sceneIDs).Return(scenes, nil).AnyTimes()
			for _, mode := range []string{"add", "replace"} {
				expectEntities(0, dbErr)
				refused(sceneIDs, mode, "failed to verify "+kind+"s: db down")
				expectEntities(1, nil)
				refused(sceneIDs, mode, "one or more "+kind+"s not found")
			}
			for _, mode := range []string{"add", "remove", "replace"} {
				// Removing does not check that the entities exist
				if mode != "remove" {
					expectEntities(2, nil)
					expectEntities(2, nil)
				}
				expectWrite[mode]().Return(dbErr)
				refused(sceneIDs, mode, "failed to "+mode+" "+kind+"s: db down")
				if len(events) != 0 || len(indexer.bulk) != 0 || logs.Len() != 0 {
					t.Fatalf("%s: a failed update was announced", mode)
				}

				expectWrite[mode]().Return(nil)
				if n, err := update(sceneIDs, mode); n != 2 || err != nil {
					t.Fatalf("%s: %d %v", mode, n, err)
				}
				if !reflect.DeepEqual(indexer.bulk, sceneIDs) {
					t.Errorf("%s: indexed %v", mode, indexer.bulk)
				}
				indexer.bulk = nil
				if e := <-events; e.Type != "scenes_bulk_updated" || e.SceneID != 0 {
					t.Errorf("%s: event %+v", mode, e)
				}
				entries := logs.TakeAll()
				if len(entries) != 1 || entries[0].Message != "Bulk "+kind+" update completed" || entries[0].ContextMap()["mode"] != mode {
					t.Errorf("%s: logs %v", mode, entries)
				}
			}
		})
	}
}

// The three reads of a folder check its storage path first.
func TestExplorerStoragePathChecks(t *testing.T) {
	svc, _, paths, _, _, _, _ := newTestExplorerService(t)
	svc.searchService = &SearchService{}
	for name, read := range map[string]func() error{
		"contents": func() error { _, err := svc.GetFolderContents(4, "", 1, 10); return err },
		"ids":      func() error { _, err := svc.GetFolderSceneIDs(4, "", true); return err },
		"search":   func() error { _, err := svc.SearchInFolder(FolderSearchRequest{StoragePathID: 4}); return err },
	} {
		for _, c := range []struct {
			err  error
			want string
		}{
			{gorm.ErrRecordNotFound, "storage path not found"},
			{nil, "storage path not found"}, // nil path without error
			{errors.New("db down"), "failed to get storage path: db down"},
		} {
			paths.EXPECT().GetByID(uint(4)).Return(nil, c.err)
			if err := read(); err == nil || err.Error() != c.want {
				t.Errorf("%s with %v: %v, want %q", name, c.err, err, c.want)
			}
		}
	}
}
