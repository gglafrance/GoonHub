package core

import (
	"sort"

	"goonhub/internal/data"
	"goonhub/internal/infrastructure/qbittorrent"
)

// Pure planning of the previews (docs/TORRENTS.md, "Previews"): which priorities the images
// first mode sets and what "Done previewing" restores, and which pieces a video peek waits
// for. Unit tested in torrent_preview_plan_test.go.

// previewImagePriority is the priority of the images raised by a preview: the highest, so
// that they come before the videos already wanted.
const previewImagePriority = qbittorrent.PriorityMaximal

// planImagesFirstAdd turns the priorities of an Add dialog selection into the images first
// plan: every image at previewImagePriority, everything else at 0. It returns the new
// priorities, the user's selection (the indexes the dialog wanted, applied by Done) and the
// saved priorities of the images (their priority in the user's selection). ok is false when
// the torrent has no image.
func planImagesFirstAdd(names map[int]string, priorities map[int]int, isImage func(string) bool) (map[int]int, []int, map[int]int, bool) {
	out := make(map[int]int, len(names))
	saved := map[int]int{}
	wanted := []int{}
	hasImage := false
	for idx, name := range names {
		if priorities[idx] > 0 {
			wanted = append(wanted, idx)
		}
		if isImage(name) {
			hasImage = true
			out[idx] = previewImagePriority
			saved[idx] = priorities[idx]
		} else {
			out[idx] = qbittorrent.PriorityDoNotDownload
		}
	}
	sort.Ints(wanted)
	return out, wanted, saved, hasImage
}

// planFetchPreviews lists the image files to raise on an existing torrent (every image not
// downloaded yet and below previewImagePriority) with their current priority (restored by
// Done). The other files are not touched.
func planFetchPreviews(files []qbittorrent.TorrentFile, isImage func(string) bool) (raise []int, saved map[int]int) {
	saved = map[int]int{}
	for _, f := range files {
		if !isImage(f.Name) || f.Progress >= 1 || f.Priority == previewImagePriority {
			continue
		}
		raise = append(raise, f.Index)
		saved[f.Index] = f.Priority
	}
	sort.Ints(raise)
	return raise, saved
}

// previewBasePriority is the priority a file has "for the user": the saved priority of a
// file a preview raised, else its current priority.
func previewBasePriority(f qbittorrent.TorrentFile, saved map[int]int) int {
	if p, ok := saved[f.Index]; ok {
		return p
	}
	return f.Priority
}

// planPreviewDone computes the priorities that end a preview session. With a selection (the
// files the user wants, chosen in the gallery, or the Add dialog selection of the add mode)
// every selected file is wanted (its own priority when it had one, else normal) and every
// other file skipped; without one the raised images get their saved priority back and the
// other files keep theirs. It returns the changes (index -> new priority) and whether a
// wanted file is still incomplete (the torrent must run).
func planPreviewDone(files []qbittorrent.TorrentFile, saved map[int]int, selected []int, hasSelection bool) (map[int]int, bool) {
	changes := map[int]int{}
	want := make(map[int]bool, len(selected))
	for _, i := range selected {
		want[i] = true
	}
	needsDownload := false
	for _, f := range files {
		base := previewBasePriority(f, saved)
		target := f.Priority
		switch {
		case hasSelection && want[f.Index]:
			target = base
			if target <= 0 {
				target = qbittorrent.PriorityNormal
			}
		case hasSelection:
			target = qbittorrent.PriorityDoNotDownload
		default:
			target = base
		}
		if target != f.Priority {
			changes[f.Index] = target
		}
		if target > 0 && f.Progress < 1 {
			needsDownload = true
		}
	}
	return changes, needsDownload
}

// previewSelection is the selection "for the user" of a torrent during a preview: the add
// mode selection, else every file whose base priority is above 0.
func previewSelection(files []qbittorrent.TorrentFile, state *data.TorrentPreviewState) []int {
	out := []int{}
	if state != nil && state.ImagesActive && state.ImagesMode == data.TorrentPreviewModeAdd && state.WantedIndexes != nil {
		out = append(out, state.WantedIndexes...)
		sort.Ints(out)
		return out
	}
	var saved map[int]int
	if state != nil && state.ImagesActive {
		saved = state.SavedPriorities
	}
	for _, f := range files {
		if previewBasePriority(f, saved) > 0 {
			out = append(out, f.Index)
		}
	}
	sort.Ints(out)
	return out
}

// groupPrioritiesByValue groups priority changes by priority (one request per value).
func groupPrioritiesByValue(changes map[int]int) map[int][]int {
	out := map[int][]int{}
	for idx, p := range changes {
		out[p] = append(out[p], idx)
	}
	for p := range out {
		sort.Ints(out[p])
	}
	return out
}

// pieceSpan is an inclusive range of pieces.
type pieceSpan struct {
	First int `json:"first"`
	Last  int `json:"last"`
}

// qbtFirstLastPieces is how many pieces qBittorrent's first/last piece priority raises at
// each end of a file: 1% of the file, at least one piece.
func qbtFirstLastPieces(size, pieceLength int64) int64 {
	if pieceLength <= 0 {
		return 1
	}
	n := (size + 99) / 100
	pieces := (n + pieceLength - 1) / pieceLength
	return max(pieces, 1)
}

// peekSpans computes the pieces a peek waits for: the beginning of the file (head bytes) and
// its end (tail bytes, capped to what qBittorrent's first/last piece priority downloads first,
// so the peek never waits for the whole file). offset is the file's offset in the v1 piece
// space (padding included). tail is nil when there is no end to wait for (tail 0) or when it
// touches the head (then the head covers the whole file).
func peekSpans(offset, size, pieceLength, head, tail int64) (*pieceSpan, *pieceSpan) {
	if size <= 0 || pieceLength <= 0 || offset < 0 {
		return nil, nil
	}
	first := int(offset / pieceLength)
	last := int((offset + size - 1) / pieceLength)
	h := min(max(head, 1), size)
	return splitPeekSpans(first, last, int((offset+h-1)/pieceLength), size, pieceLength, tail)
}

// peekSpansFromRange is peekSpans when only the piece range of the file is known (no
// offset): the head counts from the first piece (one more piece: the file may start
// mid-piece), the tail from the last one.
func peekSpansFromRange(firstPiece, lastPiece int, size, pieceLength, head, tail int64) (*pieceSpan, *pieceSpan) {
	if lastPiece < firstPiece || firstPiece < 0 || pieceLength <= 0 {
		return nil, nil
	}
	headPieces := int((min(max(head, 1), max(size, 1)) + pieceLength - 1) / pieceLength)
	return splitPeekSpans(firstPiece, lastPiece, min(firstPiece+headPieces, lastPiece), size, pieceLength, tail)
}

func splitPeekSpans(first, last, headLast int, size, pieceLength, tail int64) (*pieceSpan, *pieceSpan) {
	headSpan := &pieceSpan{First: first, Last: headLast}
	if tail <= 0 {
		return headSpan, nil
	}
	tailPieces := min((tail+pieceLength-1)/pieceLength, qbtFirstLastPieces(size, pieceLength))
	tailFirst := max(last-int(tailPieces)+1, first)
	if tailFirst <= headLast+1 {
		headSpan.Last = last
		return headSpan, nil
	}
	return headSpan, &pieceSpan{First: tailFirst, Last: last}
}

// peekPieceSpans is the head and the tail of peekSpans as a list.
func peekPieceSpans(offset, size, pieceLength, head, tail int64) []pieceSpan {
	return spanList(peekSpans(offset, size, pieceLength, head, tail))
}

// peekPieceSpansFromRange is the head and the tail of peekSpansFromRange as a list.
func peekPieceSpansFromRange(firstPiece, lastPiece int, size, pieceLength, head, tail int64) []pieceSpan {
	return spanList(peekSpansFromRange(firstPiece, lastPiece, size, pieceLength, head, tail))
}

func spanList(spans ...*pieceSpan) []pieceSpan {
	var out []pieceSpan
	for _, sp := range spans {
		if sp != nil {
			out = append(out, *sp)
		}
	}
	return out
}

// spansProgress counts the pieces of the spans qBittorrent has (state 2), and their total.
func spansProgress(states []int, spans []pieceSpan) (have, total int) {
	for _, sp := range spans {
		for i := sp.First; i <= sp.Last; i++ {
			total++
			if i >= 0 && i < len(states) && states[i] == 2 {
				have++
			}
		}
	}
	return have, total
}

// spansComplete reports whether every piece of the spans is downloaded.
func spansComplete(states []int, spans []pieceSpan) bool {
	have, total := spansProgress(states, spans)
	return total > 0 && have == total
}

// peekFrameTimes picks the times (seconds) of the frames of a peek: spread over the part of
// the video the downloaded beginning covers (assuming a constant bitrate, with a margin);
// fixed early times when the duration is unknown.
func peekFrameTimes(duration float64, fileSize, headBytes int64, frames int) []float64 {
	if frames <= 0 {
		return nil
	}
	out := make([]float64, 0, frames)
	if duration <= 0 {
		for i := 0; i < frames; i++ {
			out = append(out, float64(1+i*4))
		}
		return out
	}
	usable := duration * 0.95
	if fileSize > 0 && headBytes < fileSize {
		usable = duration * float64(headBytes) / float64(fileSize) * 0.85
	}
	if usable < 0.5 {
		usable = min(duration, 0.5)
	}
	for i := 0; i < frames; i++ {
		out = append(out, usable*(float64(i)+0.5)/float64(frames))
	}
	return out
}
