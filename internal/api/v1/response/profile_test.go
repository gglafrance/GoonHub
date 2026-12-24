package response

import (
	"encoding/json"
	"reflect"
	"testing"

	"goonhub/internal/core"
	"goonhub/internal/data"
)

func jsonObject(t *testing.T, v any) map[string]any {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// The scenes of a block hide the file information the viewer may not see, and the figures only
// appear when there is one.
func TestProfileBlockScenes(t *testing.T) {
	rating, total := 4.5, int64(2)
	scene := data.Scene{ID: 7, Title: "t", Size: 1234}
	block := core.ProfileBlockView{ID: "b1", Data: &core.ProfileBlockData{
		Title: "Own title", Total: &total,
		Scenes: []core.ProfileSceneItem{
			{Scene: scene, JizzCount: 3, Rating: &rating, Figures: &core.ProfileSceneFigures{Views: 5}},
			{Scene: scene},
		},
	}}
	block.Spec.Label = "Default label"

	got := jsonObject(t, newProfileBlockResponse(block, FileVisibility{}))
	if got["label"] != "Own title" || got["total"] != 2.0 || !reflect.DeepEqual(got["config"], map[string]any{}) {
		t.Fatalf("block = %v", got)
	}
	scenes := got["scenes"].([]any)
	first, second := scenes[0].(map[string]any), scenes[1].(map[string]any)
	if first["jizz_count"] != 3.0 || first["rating"] != 4.5 || !reflect.DeepEqual(first["figures"], map[string]any{"views": 5.0}) {
		t.Errorf("figures = %v", first)
	}
	for _, key := range []string{"jizz_count", "rating", "figures", "views", "at"} {
		if v, ok := second[key]; ok {
			t.Errorf("%s = %v for a scene without it", key, v)
		}
	}
	size := func(block map[string]any) any {
		return block["scenes"].([]any)[0].(map[string]any)["scene"].(map[string]any)["size"]
	}
	if v := size(got); v == 1234.0 {
		t.Error("the size is sent to a viewer who may not see it")
	}
	if v := size(jsonObject(t, newProfileBlockResponse(block, FileVisibility{Size: true}))); v != 1234.0 {
		t.Errorf("size = %v for a viewer who may see it", v)
	}
}

func TestProfileLockedBlockHasNoData(t *testing.T) {
	block := core.ProfileBlockView{ID: "b1", Locked: true}
	block.Spec.Label = "L"
	got := jsonObject(t, newProfileBlockResponse(block, FileVisibility{}))
	if got["locked"] != true || got["label"] != "L" {
		t.Fatalf("block = %v", got)
	}
	for _, key := range []string{"scenes", "markers", "widget", "total"} {
		if v, ok := got[key]; ok {
			t.Errorf("%s = %v in a locked block", key, v)
		}
	}
}

func TestProfileBannerURL(t *testing.T) {
	for _, tc := range []struct {
		name   string
		banner *core.ProfileBanner
		want   string
	}{
		{"none", nil, ""},
		{"scene", &core.ProfileBanner{Type: data.ProfileBannerScene, SceneID: 12}, "/thumbnails/12?size=lg"},
		{"image", &core.ProfileBanner{Type: "image", Version: 34}, "/api/v1/profiles/banner/9/md?v=34"},
	} {
		if got := ProfileBannerURL(tc.banner, 9, "md"); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}
