package core

import (
	"errors"
	"testing"
	"time"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"

	"gorm.io/gorm"
)

func simF64(v float64) *float64 { return &v }
func simUint(v uint) *uint      { return &v }

// simMember builds a member of group 7 matched against ref over [ms, me] here and [rs, re] there.
func simMember(sceneID uint, duration int, ref uint, relation string, ms, me, rs, re float64) data.DuplicateMemberScene {
	return data.DuplicateMemberScene{
		GroupID: 7, GroupStatus: "unresolved", SceneID: sceneID, Duration: duration, MatchType: "audio",
		Title: "scene", RefSceneID: simUint(ref), Relation: relation,
		MatchStart: simF64(ms), MatchEnd: simF64(me), RefStart: simF64(rs), RefEnd: simF64(re),
	}
}

func TestGetSimilarScenes_NotFound(t *testing.T) {
	svc, _, sceneRepo, _, _, _, _ := newTestDuplicateService(t)
	sceneRepo.EXPECT().GetByID(uint(5)).Return(nil, gorm.ErrRecordNotFound)

	_, err := svc.GetSimilarScenes(5, false)
	if !apperrors.IsNotFound(err) {
		t.Fatalf("expected not found, got %v", err)
	}
}

func TestGetSimilarScenes_NoGroup(t *testing.T) {
	svc, groupRepo, sceneRepo, _, _, _, _ := newTestDuplicateService(t)
	sceneRepo.EXPECT().GetByID(uint(5)).Return(&data.Scene{ID: 5}, nil)
	groupRepo.EXPECT().ListSceneGroupMembers(uint(5), true).Return(nil, nil)

	got, err := svc.GetSimilarScenes(5, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.GroupID != nil || got.GroupStatus != "" || got.Scenes == nil || len(got.Scenes) != 0 {
		t.Fatalf("expected an empty list without group, got %+v", got)
	}
}

func TestGetSimilarScenes_RepoError(t *testing.T) {
	svc, groupRepo, sceneRepo, _, _, _, _ := newTestDuplicateService(t)
	sceneRepo.EXPECT().GetByID(uint(5)).Return(&data.Scene{ID: 5}, nil)
	groupRepo.EXPECT().ListSceneGroupMembers(uint(5), true).Return(nil, errors.New("db down"))

	if _, err := svc.GetSimilarScenes(5, true); err == nil {
		t.Fatal("expected an error")
	}
}

func TestGetSimilarScenes_MapsSegmentsAndRelations(t *testing.T) {
	svc, groupRepo, sceneRepo, _, _, _, _ := newTestDuplicateService(t)
	sceneRepo.EXPECT().GetByID(uint(1)).Return(&data.Scene{ID: 1}, nil)

	// 1 (current, 600 s) was matched against 3; 2 is a clip matched against 1; 3 contains 1;
	// 4 was matched against 3 too, over a part of 3 that 1 also matches; 5 against 9, a scene
	// not linked to 1 (left out)
	current := simMember(1, 600, 3, data.DuplicateRelationContained, 0, 600, 1000, 1600)
	clip := simMember(2, 90, 1, data.DuplicateRelationContained, 0, 90, 70, 160)
	comp := data.DuplicateMemberScene{GroupID: 7, GroupStatus: "unresolved", SceneID: 3, Duration: 3600, Relation: data.DuplicateRelationUnknown}
	sibling := simMember(4, 300, 3, data.DuplicateRelationContained, 0, 300, 1300, 1600)
	trashedAt := time.Now()
	sibling.TrashedAt = &trashedAt
	far := simMember(5, 120, 9, data.DuplicateRelationPartial, 0, 30, 0, 30)

	groupRepo.EXPECT().ListSceneGroupMembers(uint(1), true).Return(
		[]data.DuplicateMemberScene{current, clip, comp, sibling, far}, nil)

	got, err := svc.GetSimilarScenes(1, true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.GroupID == nil || *got.GroupID != 7 || got.GroupStatus != "unresolved" {
		t.Fatalf("group not reported: %+v", got)
	}
	if len(got.Scenes) != 3 {
		t.Fatalf("expected 3 similar scenes (current and unlinked excluded), got %d", len(got.Scenes))
	}
	byID := map[uint]SimilarScene{}
	for _, s := range got.Scenes {
		byID[s.ID] = s
	}
	if _, ok := byID[1]; ok {
		t.Fatal("current scene listed as similar")
	}

	// Matched against the current scene: as stored
	assertSimilar(t, byID[2], data.DuplicateRelationContained, simUint(1), &SimilarSegment{70, 160, 0, 90})
	// The current scene was matched against it: swapped and inverted
	assertSimilar(t, byID[3], data.DuplicateRelationContains, simUint(1), &SimilarSegment{0, 600, 1000, 1600})
	// Through the common reference 3: overlap [1300, 1600] of 3 is 300-600 here, 0-300 there;
	// 4 is wholly covered, 1 only half: 4 is a clip of 1
	assertSimilar(t, byID[4], data.DuplicateRelationContained, simUint(1), &SimilarSegment{300, 600, 0, 300})
	if !byID[4].IsTrashed {
		t.Fatal("trashed scene not flagged")
	}
	if _, ok := byID[5]; ok {
		t.Fatal("scene not linked to the current one listed as similar")
	}
}

// similarIDs returns the IDs of the similar scenes, in order.
func similarIDs(s *SimilarScenes) []uint {
	ids := make([]uint, 0, len(s.Scenes))
	for _, scene := range s.Scenes {
		ids = append(ids, scene.ID)
	}
	return ids
}

func TestGetSimilarScenes_ChainedGroupListsLinkedScenesOnly(t *testing.T) {
	svc, groupRepo, sceneRepo, _, _, _, _ := newTestDuplicateService(t)
	sceneRepo.EXPECT().GetByID(uint(1)).Return(&data.Scene{ID: 1}, nil)

	// 1 shares its last minute with 2. 2 shares another minute with 3, which a dozen other
	// scenes partly match elsewhere: one group, but only 2 is linked to 1.
	rows := []data.DuplicateMemberScene{
		simMember(1, 6000, 2, data.DuplicateRelationPartial, 5940, 6000, 700, 760),
		simMember(2, 1100, 3, data.DuplicateRelationPartial, 0, 60, 100, 160),
		{GroupID: 7, GroupStatus: "unresolved", SceneID: 3, Duration: 50000, Relation: data.DuplicateRelationUnknown},
	}
	for id := uint(10); id < 22; id++ {
		start := float64(id) * 1000
		rows = append(rows, simMember(id, 600, 3, data.DuplicateRelationPartial, 0, 60, start, start+60))
	}
	groupRepo.EXPECT().ListSceneGroupMembers(uint(1), true).Return(rows, nil)

	got, err := svc.GetSimilarScenes(1, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ids := similarIDs(got); len(ids) != 1 || ids[0] != 2 {
		t.Fatalf("expected only scene 2, got %v", ids)
	}
	assertSimilar(t, got.Scenes[0], data.DuplicateRelationPartial, simUint(1), &SimilarSegment{5940, 6000, 700, 760})

	// From 3 (the long scene), every scene matched against it is linked
	sceneRepo.EXPECT().GetByID(uint(3)).Return(&data.Scene{ID: 3}, nil)
	groupRepo.EXPECT().ListSceneGroupMembers(uint(3), true).Return(rows, nil)
	got, err = svc.GetSimilarScenes(3, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ids := similarIDs(got); len(ids) != 13 {
		t.Fatalf("expected 2 and the 12 partial scenes, got %v", ids)
	}
}

func TestGetSimilarScenes_FollowsIdenticalCopies(t *testing.T) {
	svc, groupRepo, sceneRepo, _, _, _, _ := newTestDuplicateService(t)
	sceneRepo.EXPECT().GetByID(uint(1)).Return(&data.Scene{ID: 1}, nil)

	// 2 is a copy of 1 and 3 a copy of 2 (trashed); 4 is a clip of 3, 5 a clip of a
	// compilation 6 that 3 is not part of
	trashedAt := time.Now()
	copyOfCopy := simMember(3, 600, 2, data.DuplicateRelationIdentical, 0, 600, 0, 600)
	copyOfCopy.TrashedAt = &trashedAt
	rows := []data.DuplicateMemberScene{
		{GroupID: 7, GroupStatus: "unresolved", SceneID: 1, Duration: 600, Relation: data.DuplicateRelationUnknown},
		simMember(2, 600, 1, data.DuplicateRelationIdentical, 0, 600, 0, 600),
		copyOfCopy,
		simMember(4, 60, 3, data.DuplicateRelationContained, 0, 60, 100, 160),
		simMember(5, 60, 6, data.DuplicateRelationContained, 0, 60, 100, 160),
		simMember(6, 3600, 4, data.DuplicateRelationContains, 3000, 3060, 0, 60),
	}

	groupRepo.EXPECT().ListSceneGroupMembers(uint(1), true).Return(rows, nil)
	got, err := svc.GetSimilarScenes(1, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// The trashed copy is hidden but still links 4; 6 and 5 are only linked through 4
	if ids := similarIDs(got); len(ids) != 2 || ids[0] != 2 || ids[1] != 4 {
		t.Fatalf("expected copies and their clips (2, 4), got %v", ids)
	}
	// 4 refers to the hidden copy 3: no reference reported
	if got.Scenes[1].RelationRefSceneID != nil {
		t.Fatalf("hidden reference reported: %v", *got.Scenes[1].RelationRefSceneID)
	}

	sceneRepo.EXPECT().GetByID(uint(1)).Return(&data.Scene{ID: 1}, nil)
	groupRepo.EXPECT().ListSceneGroupMembers(uint(1), true).Return(rows, nil)
	got, err = svc.GetSimilarScenes(1, true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ids := similarIDs(got); len(ids) != 3 || ids[2] != 4 || !got.Scenes[1].IsTrashed {
		t.Fatalf("expected 2, 3 (trashed) and 4, got %v", ids)
	}
}

func TestSimilarMatch_StoredRelationWithoutSegment(t *testing.T) {
	current := data.DuplicateMemberScene{SceneID: 1, Duration: 600, RefSceneID: simUint(2), Relation: data.DuplicateRelationContains}
	other := data.DuplicateMemberScene{SceneID: 2, Duration: 60}

	relation, ref, seg := similarMatch(&current, &other)
	if relation != data.DuplicateRelationContained || ref == nil || *ref != 1 || seg != nil {
		t.Fatalf("expected contained relative to 1 without segment, got %s %v %+v", relation, ref, seg)
	}
}

func TestSimilarMatch_DerivesUnknownRelationFromSegment(t *testing.T) {
	current := data.DuplicateMemberScene{SceneID: 1, Duration: 600}
	other := simMember(2, 600, 1, data.DuplicateRelationUnknown, 2, 598, 0, 596)

	relation, _, seg := similarMatch(&current, &other)
	if relation != data.DuplicateRelationIdentical || seg == nil {
		t.Fatalf("expected identical with segment, got %s %+v", relation, seg)
	}
}

func TestSimilarMatch_CommonReferenceWithoutOverlap(t *testing.T) {
	current := simMember(1, 100, 3, data.DuplicateRelationContained, 0, 100, 0, 100)
	other := simMember(2, 100, 3, data.DuplicateRelationContained, 0, 100, 500, 600)

	relation, ref, seg := similarMatch(&current, &other)
	if relation != data.DuplicateRelationContained || ref == nil || *ref != 3 || seg != nil {
		t.Fatalf("expected the stored relation to 3 without segment, got %s %v %+v", relation, ref, seg)
	}
}

func assertSimilar(t *testing.T, s SimilarScene, relation string, ref *uint, seg *SimilarSegment) {
	t.Helper()
	if s.Relation != relation {
		t.Fatalf("scene %d: relation %q, want %q", s.ID, s.Relation, relation)
	}
	if (ref == nil) != (s.RelationRefSceneID == nil) || (ref != nil && *ref != *s.RelationRefSceneID) {
		t.Fatalf("scene %d: relation ref %v, want %v", s.ID, s.RelationRefSceneID, ref)
	}
	if (seg == nil) != (s.Segment == nil) || (seg != nil && *seg != *s.Segment) {
		t.Fatalf("scene %d: segment %+v, want %+v", s.ID, s.Segment, seg)
	}
}
