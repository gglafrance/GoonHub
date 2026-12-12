package data

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestMosaicTileMarshalJSON(t *testing.T) {
	cases := []struct {
		name    string
		tile    MosaicTile
		want    []string
		without []string
	}{
		{
			name: "range from the beginning keeps start 0",
			tile: MosaicTile{Kind: MosaicTileRange, SceneID: 4, Start: 0, End: 10.8, Volume: 100},
			want: []string{`"kind":"range"`, `"scene_id":4`, `"start":0`, `"end":10.8`},
		},
		{
			name: "range",
			tile: MosaicTile{Kind: MosaicTileRange, SceneID: 4, Start: 2.5, End: 9},
			want: []string{`"start":2.5`, `"end":9`},
		},
		{
			name:    "scene omits the bounds",
			tile:    MosaicTile{Kind: MosaicTileScene, SceneID: 4, Volume: 50, Muted: true},
			want:    []string{`"kind":"scene"`, `"scene_id":4`, `"volume":50`, `"muted":true`},
			without: []string{`"start"`, `"end"`, `"marker_id"`},
		},
		{
			name:    "marker omits the bounds",
			tile:    MosaicTile{Kind: MosaicTileMarker, MarkerID: 9},
			want:    []string{`"marker_id":9`},
			without: []string{`"start"`, `"end"`, `"scene_id"`},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := json.Marshal(tc.tile)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			got := string(raw)
			if strings.Count(got, `"start"`) > 1 || strings.Count(got, `"end"`) > 1 {
				t.Fatalf("duplicated keys in %s", got)
			}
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
			var back MosaicTile
			if err := json.Unmarshal(raw, &back); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if back != tc.tile {
				t.Fatalf("round trip = %+v, want %+v", back, tc.tile)
			}
		})
	}
}

func TestMosaicTilesMarshalJSON_InList(t *testing.T) {
	raw, err := json.Marshal(MosaicTiles{{Kind: MosaicTileRange, SceneID: 1, End: 5}})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.Contains(string(raw), `"start":0`) {
		t.Fatalf("start missing in %s", raw)
	}
}
