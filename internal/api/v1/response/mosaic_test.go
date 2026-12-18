package response

import (
	"encoding/json"
	"strings"
	"testing"

	"goonhub/internal/data"
)

func TestNewMosaicTile_RangeBounds(t *testing.T) {
	cases := []struct {
		name    string
		tile    data.MosaicTile
		want    []string
		without []string
	}{
		{
			name: "range from the beginning keeps start 0",
			tile: data.MosaicTile{Kind: data.MosaicTileRange, SceneID: 4, Start: 0, End: 10.8},
			want: []string{`"start":0`, `"end":10.8`, `"key":"r4@0-10.8"`},
		},
		{
			name: "range",
			tile: data.MosaicTile{Kind: data.MosaicTileRange, SceneID: 4, Start: 2.5, End: 9},
			want: []string{`"start":2.5`, `"end":9`},
		},
		{
			name:    "scene has no bounds",
			tile:    data.MosaicTile{Kind: data.MosaicTileScene, SceneID: 4},
			want:    []string{`"kind":"scene"`, `"scene_id":4`},
			without: []string{`"start"`, `"end"`},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := json.Marshal(newMosaicTile(tc.tile, 4))
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			got := string(raw)
			for _, w := range tc.want {
				if !strings.Contains(got, w) {
					t.Fatalf("%s does not contain %s", got, w)
				}
			}
			for _, w := range tc.without {
				if strings.Contains(got, w) {
					t.Fatalf("%s should not contain %s", got, w)
				}
			}
		})
	}
}
