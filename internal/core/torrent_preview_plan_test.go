package core

import (
	"reflect"
	"testing"

	"goonhub/internal/data"
	"goonhub/internal/infrastructure/qbittorrent"
)

func testIsImage(name string) bool {
	switch previewFileExt(name) {
	case "jpg", "png":
		return true
	}
	return false
}

func TestPlanImagesFirstAdd(t *testing.T) {
	names := map[int]string{0: "P/a.mp4", 1: "P/b.mp4", 2: "P/thumbs/1.jpg", 3: "P/thumbs/2.png", 4: "P/info.nfo"}
	// the user ticked a.mp4 and 1.jpg in the Add dialog
	prios := map[int]int{0: 1, 1: 0, 2: 1, 3: 0, 4: 0}
	out, wanted, saved, ok := planImagesFirstAdd(names, prios, testIsImage)
	if !ok {
		t.Fatal("the torrent has images")
	}
	wantPrios := map[int]int{0: 0, 1: 0, 2: 7, 3: 7, 4: 0}
	if !reflect.DeepEqual(out, wantPrios) {
		t.Fatalf("priorities %v, want %v", out, wantPrios)
	}
	if !reflect.DeepEqual(wanted, []int{0, 2}) {
		t.Fatalf("wanted %v", wanted)
	}
	if !reflect.DeepEqual(saved, map[int]int{2: 1, 3: 0}) {
		t.Fatalf("saved %v", saved)
	}
	if _, _, _, ok := planImagesFirstAdd(map[int]string{0: "a.mp4"}, map[int]int{0: 1}, testIsImage); ok {
		t.Fatal("no image: refused")
	}
}

func TestPlanFetchPreviewsAndDone(t *testing.T) {
	files := []qbittorrent.TorrentFile{
		{Index: 0, Name: "P/a.mp4", Priority: 1, Progress: 0.2},
		{Index: 1, Name: "P/b.mp4", Priority: 0},
		{Index: 2, Name: "P/1.jpg", Priority: 0},
		{Index: 3, Name: "P/2.jpg", Priority: 6},
		{Index: 4, Name: "P/3.jpg", Priority: 0, Progress: 1}, // already there: untouched
	}
	raise, saved := planFetchPreviews(files, testIsImage)
	if !reflect.DeepEqual(raise, []int{2, 3}) || !reflect.DeepEqual(saved, map[int]int{2: 0, 3: 6}) {
		t.Fatalf("raise %v saved %v", raise, saved)
	}
	// after the raise
	during := append([]qbittorrent.TorrentFile(nil), files...)
	during[2].Priority, during[3].Priority = 7, 7
	during[2].Progress, during[3].Progress = 1, 1

	// Done without selection: the images get their priority back, the rest is untouched
	changes, needs := planPreviewDone(during, saved, nil, false)
	if !reflect.DeepEqual(changes, map[int]int{2: 0, 3: 6}) || !needs {
		t.Fatalf("restore changes %v needs %v", changes, needs)
	}
	// Done with a selection: b.mp4 and 1.jpg wanted, a.mp4 dropped
	changes, needs = planPreviewDone(during, saved, []int{1, 2}, true)
	want := map[int]int{0: 0, 1: 1, 2: 1, 3: 0}
	if !reflect.DeepEqual(changes, want) || !needs {
		t.Fatalf("selection changes %v (want %v) needs %v", changes, want, needs)
	}
	// a selection of complete files only: nothing to download
	_, needs = planPreviewDone(during, saved, []int{2, 4}, true)
	if needs {
		t.Fatal("only complete files selected: the torrent need not run")
	}
	// a wanted file keeps its own priority (2.jpg was 6)
	changes, _ = planPreviewDone(during, saved, []int{0, 3}, true)
	if changes[3] != 6 {
		t.Fatalf("2.jpg must get back its priority 6: %v", changes)
	}
	if _, ok := changes[0]; ok {
		t.Fatalf("a.mp4 keeps priority 1: %v", changes)
	}
}

func TestPreviewSelection(t *testing.T) {
	files := []qbittorrent.TorrentFile{
		{Index: 0, Name: "a.mp4", Priority: 0},
		{Index: 1, Name: "1.jpg", Priority: 7},
		{Index: 2, Name: "b.mp4", Priority: 1},
	}
	fetch := &data.TorrentPreviewState{ImagesActive: true, ImagesMode: data.TorrentPreviewModeFetch, SavedPriorities: data.TorrentFilePriorities{1: 0}}
	if got := previewSelection(files, fetch); !reflect.DeepEqual(got, []int{2}) {
		t.Fatalf("fetch selection %v", got)
	}
	add := &data.TorrentPreviewState{ImagesActive: true, ImagesMode: data.TorrentPreviewModeAdd, WantedIndexes: data.TorrentFileIndexes{0, 1}}
	if got := previewSelection(files, add); !reflect.DeepEqual(got, []int{0, 1}) {
		t.Fatalf("add selection %v", got)
	}
	if got := previewSelection(files, nil); !reflect.DeepEqual(got, []int{1, 2}) {
		t.Fatalf("no session %v", got)
	}
}

func TestPeekPieceSpans(t *testing.T) {
	const pl = 1 << 20 // 1 MiB pieces
	const mib = 1 << 20
	cases := []struct {
		name                     string
		offset, size, head, tail int64
		want                     []pieceSpan
	}{
		// single-file torrent of 1000 MiB: head 32 MiB = pieces 0-31, tail 8 MiB = the last 8
		// pieces (1% = 10 pieces, so not capped)
		{"single file", 0, 1000 * mib, 32 * mib, 8 * mib, []pieceSpan{{0, 31}, {992, 999}}},
		// tail capped to qBittorrent's first/last pieces: 200 MiB -> 1% = 2 pieces
		{"tail capped", 0, 200 * mib, 32 * mib, 8 * mib, []pieceSpan{{0, 31}, {198, 199}}},
		// second file of a multi-file torrent starting mid-piece: offset 10.5 MiB, size 100
		// MiB -> pieces 10..110; head 4 MiB covers 10.5..14.5 MiB = pieces 10-14
		{"multi file offset", 10*mib + mib/2, 100 * mib, 4 * mib, 1 * mib, []pieceSpan{{10, 14}, {110, 110}}},
		// a file smaller than the head: the whole file, one span
		{"small file", 3 * mib, 5 * mib, 32 * mib, 8 * mib, []pieceSpan{{3, 7}}},
		// head and tail touching: merged
		{"merged", 0, 40 * mib, 39 * mib, 8 * mib, []pieceSpan{{0, 39}}},
		// no tail
		{"no tail", 0, 1000 * mib, 2 * mib, 0, []pieceSpan{{0, 1}}},
	}
	for _, c := range cases {
		got := peekPieceSpans(c.offset, c.size, pl, c.head, c.tail)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	if peekPieceSpans(0, 0, pl, mib, mib) != nil || peekPieceSpans(0, mib, 0, mib, mib) != nil {
		t.Fatal("empty file or unknown piece length: nil")
	}
	// from the piece range only (no offset): one extra head piece, the file may start mid-piece
	got := peekPieceSpansFromRange(10, 110, 100*mib, pl, 4*mib, mib)
	if !reflect.DeepEqual(got, []pieceSpan{{10, 14}, {110, 110}}) {
		t.Fatalf("from range %v", got)
	}
	if peekPieceSpansFromRange(5, 4, mib, pl, mib, 0) != nil {
		t.Fatal("invalid range: nil")
	}
}

func TestQbtFirstLastPieces(t *testing.T) {
	const mib = 1 << 20
	if n := qbtFirstLastPieces(1000*mib, mib); n != 10 {
		t.Fatalf("1%% of 1000 MiB in 1 MiB pieces = %d", n)
	}
	if n := qbtFirstLastPieces(1000, mib); n != 1 {
		t.Fatalf("at least one piece: %d", n)
	}
}

func TestSpansComplete(t *testing.T) {
	spans := []pieceSpan{{0, 2}, {8, 9}}
	states := []int{2, 2, 2, 0, 0, 1, 0, 0, 2, 1}
	if spansComplete(states, spans) {
		t.Fatal("piece 9 is downloading")
	}
	have, total := spansProgress(states, spans)
	if have != 4 || total != 5 {
		t.Fatalf("progress %d/%d", have, total)
	}
	states[9] = 2
	if !spansComplete(states, spans) {
		t.Fatal("every piece is there")
	}
	if spansComplete(states[:5], spans) {
		t.Fatal("pieces out of range are missing")
	}
	if spansComplete(states, nil) {
		t.Fatal("no span: not complete")
	}
}

func TestPeekFrameTimes(t *testing.T) {
	// 100 s video, 10% downloaded: frames spread over the first 8.5 s
	got := peekFrameTimes(100, 1000, 100, 4)
	if len(got) != 4 || got[0] <= 0 || got[3] >= 8.5 {
		t.Fatalf("times %v", got)
	}
	for i := 1; i < len(got); i++ {
		if got[i] <= got[i-1] {
			t.Fatalf("increasing times %v", got)
		}
	}
	// whole file: spread over the video
	if all := peekFrameTimes(100, 1000, 1000, 2); all[1] < 50 {
		t.Fatalf("whole file %v", all)
	}
	// unknown duration: early fixed times
	if fixed := peekFrameTimes(0, 1000, 100, 3); !reflect.DeepEqual(fixed, []float64{1, 5, 9}) {
		t.Fatalf("fixed %v", fixed)
	}
	if peekFrameTimes(10, 1, 1, 0) != nil {
		t.Fatal("no frame")
	}
}
