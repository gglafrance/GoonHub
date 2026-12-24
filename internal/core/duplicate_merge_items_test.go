package core

import (
	"encoding/json"
	"errors"
	"testing"

	"goonhub/internal/data"

	"go.uber.org/mock/gomock"
)

// Each source scene gives the best scene the tags and actors no scene before it had.
func TestMergeMetadata_ItemsOfSeveralScenes(t *testing.T) {
	svc, _, scenes, tags, actors, _, _ := newTestDuplicateService(t)
	svc.markerRepo, svc.interactionRepo = nil, nil
	ids := []uint{10, 20, 30, 40}
	tags.EXPECT().GetSceneTagsMultiple(ids).Return(map[uint][]data.Tag{
		10: {{ID: 1}}, 20: {{ID: 3}, {ID: 1}, {ID: 2}}, 30: {{ID: 2}, {ID: 3}}, 40: {{ID: 2}, {ID: 4}},
	}, nil)
	actors.EXPECT().GetSceneActorsMultiple(ids).Return(map[uint][]data.Actor{
		20: {{ID: 7}}, 30: {{ID: 7}, {ID: 6}}, 40: {{ID: 6}},
	}, nil)
	gomock.InOrder(
		tags.EXPECT().BulkAddTagsToScenes([]uint{10}, []uint{3, 2}).Return(nil),
		tags.EXPECT().BulkAddTagsToScenes([]uint{10}, []uint{4}).Return(nil),
		actors.EXPECT().BulkAddActorsToScenes([]uint{10}, []uint{7}).Return(nil),
		actors.EXPECT().BulkAddActorsToScenes([]uint{10}, []uint{6}).Return(nil),
	)
	scenes.EXPECT().GetByIDsIncludingTrashed(ids).Return([]data.Scene{{ID: 10}, {ID: 20}, {ID: 30}, {ID: 40}}, nil)

	if _, err := svc.mergeMetadata(nil, 10, ids[1:]); err != nil {
		t.Fatal(err)
	}
}

func TestMergeMetadata_ErrorNamesTheSourceScene(t *testing.T) {
	svc, _, _, tags, actors, _, _ := newTestDuplicateService(t)
	tags.EXPECT().GetSceneTagsMultiple(gomock.Any()).Return(map[uint][]data.Tag{30: {{ID: 1}}}, nil)
	tags.EXPECT().BulkAddTagsToScenes([]uint{10}, []uint{1}).Return(errors.New("db down"))
	if _, err := svc.mergeMetadata(nil, 10, []uint{20, 30}); err == nil || err.Error() != "failed to merge tags from scene 30: db down" {
		t.Fatalf("tags: %v", err)
	}

	svc.tagRepo = nil
	actors.EXPECT().GetSceneActorsMultiple(gomock.Any()).Return(map[uint][]data.Actor{20: {{ID: 1}}}, nil)
	actors.EXPECT().BulkAddActorsToScenes([]uint{10}, []uint{1}).Return(errors.New("db down"))
	if _, err := svc.mergeMetadata(nil, 10, []uint{20, 30}); err == nil || err.Error() != "failed to merge actors from scene 20: db down" {
		t.Fatalf("actors: %v", err)
	}
}

func TestGetGroup_WithoutMembers(t *testing.T) {
	svc, groups, _, _, _, _, _ := newTestDuplicateService(t)
	groups.EXPECT().GetByIDWithMembers(uint(3)).Return(&data.DuplicateGroup{ID: 3, Status: "resolved", SceneCount: 2}, nil)
	group, err := svc.GetGroup(3)
	if err != nil {
		t.Fatal(err)
	}
	got, err := json.Marshal(group)
	want := `{"id":3,"status":"resolved","scene_count":2,"best_scene_id":null,"kind":"unverified","members":[],"created_at":"0001-01-01T00:00:00Z","updated_at":"0001-01-01T00:00:00Z"}`
	if err != nil || string(got) != want {
		t.Fatalf("group = %s (%v)\nwant    %s", got, err, want)
	}
}
