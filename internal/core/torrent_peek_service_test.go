package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"goonhub/internal/apperrors"
	"goonhub/internal/data"
	"goonhub/internal/infrastructure/qbittorrent"
	"goonhub/pkg/torrentmeta"
)

// peekTorrent is a torrent of two 4 MiB videos and an image, 64 KiB pieces.
func peekTorrent(t *testing.T) ([]byte, *torrentmeta.Torrent) {
	t.Helper()
	raw, err := torrentmeta.Build(torrentmeta.BuildOptions{Name: "Pack", PieceLength: 64 << 10, Files: []torrentmeta.BuildFile{
		{Path: "video.mp4", Data: make([]byte, 4<<20)},
		{Path: "other.mkv", Data: make([]byte, 4<<20)},
		{Path: "thumbs/1.jpg", Data: make([]byte, 64<<10)},
	}})
	if err != nil {
		t.Fatal(err)
	}
	meta, err := torrentmeta.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return raw, meta
}

func peekStatus(pe *previewEnv, torrentID uint, index int) string {
	p, _ := pe.prev.GetPeek(torrentID, index)
	if p == nil {
		return ""
	}
	return p.Status
}

type peekFixture struct {
	pe           *previewEnv
	meta         *torrentmeta.Torrent
	hash         string
	id           uint
	video, other int
	image        int
	clock        *testClock
}

func newPeekFixture(t *testing.T) *peekFixture {
	t.Helper()
	clock := &testClock{now: time.Now()}
	pe := newPreviewEnv(t, func(pe *previewEnv) { pe.svc.now = clock.Now })
	if _, err := pe.svc.UpdateSettings(1, TorrentPreviewSettingsUpdate{PeekHeadMiB: 1, PeekTailMiB: 1, PeekFrames: 3,
		MaxConcurrentPeeks: 1, PeekTimeoutMinutes: 5, CacheMaxMiB: 64, ImageExtensions: []string{"jpg"}}); err != nil {
		t.Fatal(err)
	}
	raw, meta := peekTorrent(t)
	f := &peekFixture{pe: pe, meta: meta, hash: meta.ID(), clock: clock,
		video: fileIndexOf(t, meta, "video.mp4"), other: fileIndexOf(t, meta, "other.mkv"), image: fileIndexOf(t, meta, "1.jpg")}
	seedBuilt(pe.torrentTestEnv, raw, meta, 0)
	pe.fake.UpdateFiles(f.hash, func(files []qbittorrent.TorrentFile) {
		for i := range files {
			files[i].Priority = 0
			if files[i].Index == f.image {
				files[i].Progress = 1
			}
		}
	})
	pe.fake.SetPieces(f.hash, make([]int, meta.NumPieces), nil)
	pe.writeMedia(t, "Pack/video.mp4", 4<<20)
	pe.writeMedia(t, "Pack/other.mkv", 4<<20)
	f.id = waitSynced(t, pe.torrentTestEnv, f.hash).DBID
	return f
}

func (f *peekFixture) info() qbittorrent.TorrentInfo {
	i, _ := f.pe.fake.Torrent(f.hash)
	return i
}

// completeSpans marks the pieces a peek of a file waits for as downloaded.
func (f *peekFixture) completeSpans(t *testing.T, index int) {
	t.Helper()
	f.setSpans(t, index, true, true)
}

// setSpans marks the head and/or the tail pieces of a peek of a file as downloaded.
func (f *peekFixture) setSpans(t *testing.T, index int, withHead, withTail bool) {
	t.Helper()
	var file torrentmeta.File
	for _, mf := range f.meta.Files {
		if mf.Index == index {
			file = mf
		}
	}
	states := make([]int, f.meta.NumPieces)
	head, tail := peekSpans(file.Offset, file.Size, f.meta.PieceLength, 1<<20, 1<<20)
	for _, sp := range []*pieceSpan{head, tail} {
		if sp == nil || (sp == head && !withHead) || (sp == tail && !withTail) {
			continue
		}
		for i := sp.First; i <= sp.Last; i++ {
			states[i] = 2
		}
	}
	f.pe.fake.SetPieces(f.hash, states, nil)
}

// An MP4 (its index may be at the end): the end first with sequential download off (the
// first/last piece priority brings it), then the beginning with sequential on; the torrent
// gets its settings back at the end.
func TestPreviewPeekPhases(t *testing.T) {
	f := newPeekFixture(t)
	pe := f.pe
	if _, err := pe.svc.RequestPeek(context.Background(), userAccess(1, PermTorrentsPreview), f.id, f.video); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "tail phase", func() bool {
		return f.info().FLPiecePrio && !f.info().SeqDl && peekStatus(pe, f.id, f.video) == data.TorrentPeekDownloading
	})
	f.setSpans(t, f.video, false, true)
	waitFor(t, "head phase", func() bool { return f.info().SeqDl })
	if peekStatus(pe, f.id, f.video) != data.TorrentPeekDownloading {
		t.Fatalf("still waiting for the beginning: %s", peekStatus(pe, f.id, f.video))
	}
	st, _ := pe.prev.state(f.id)
	if st.SequentialBefore == nil || *st.SequentialBefore || st.FirstLastBefore == nil || *st.FirstLastBefore {
		t.Fatalf("the values before the peek are recorded: %+v", st)
	}
	f.setSpans(t, f.video, true, true)
	waitFor(t, "ready", func() bool { return peekStatus(pe, f.id, f.video) == data.TorrentPeekReady })
	if info := f.info(); info.SeqDl || info.FLPiecePrio || !IsStoppedState(info.State) {
		t.Fatalf("restored %+v", info)
	}
	if !peekNeedsTail("a/b.MP4") || !peekNeedsTail("x.mov") || peekNeedsTail("x.mkv") || peekNeedsTail("x.avi") {
		t.Fatal("peekNeedsTail")
	}
}

// The peek flow against the fake qBittorrent: the file raised with sequential and first/last
// piece priority on and the torrent started, one peek at a time, the pieces of the beginning
// and the end awaited, then the priority set back, frames extracted, and the torrent restored
// (toggles off, stopped again) once no peek runs. Discarding the data is confirmed and
// limited to a partial, unwanted file under a writable storage path.
func TestPreviewPeekFlow(t *testing.T) {
	f := newPeekFixture(t)
	pe := f.pe
	ctx := context.Background()
	user := userAccess(1, PermTorrentsPreview)

	if _, err := pe.svc.RequestPeek(ctx, user, f.id, f.image); !apperrors.IsValidation(err) {
		t.Fatalf("an image cannot be peeked: %v", err)
	}
	if _, err := pe.svc.RequestPeek(ctx, user, f.id, 42); !apperrors.IsNotFound(err) {
		t.Fatalf("unknown index: %v", err)
	}
	v, err := pe.svc.RequestPeek(ctx, user, f.id, f.video)
	if err != nil || v.Status != data.TorrentPeekQueued {
		t.Fatalf("peek %+v %v", v, err)
	}
	if _, err := pe.svc.RequestPeek(ctx, user, f.id, f.other); err != nil {
		t.Fatal(err)
	}
	if _, err := pe.svc.RequestPeek(ctx, user, f.id, f.video); !apperrors.IsConflict(err) {
		t.Fatalf("already peeking: %v", err)
	}
	// an MP4: its end first, sequential download off
	waitFor(t, "peek downloading", func() bool {
		info := f.info()
		return peekStatus(pe, f.id, f.video) == data.TorrentPeekDownloading && filePrio(pe.torrentTestEnv, f.hash, f.video) == peekFilePriority &&
			!info.SeqDl && info.FLPiecePrio && !IsStoppedState(info.State)
	})
	time.Sleep(100 * time.Millisecond)
	if peekStatus(pe, f.id, f.other) != data.TorrentPeekQueued {
		t.Fatal("one peek at a time: the other one waits")
	}

	// the beginning and the end arrive
	f.completeSpans(t, f.video)
	waitFor(t, "peek ready", func() bool { return peekStatus(pe, f.id, f.video) == data.TorrentPeekReady })
	if filePrio(pe.torrentTestEnv, f.hash, f.video) != 0 {
		t.Fatal("the priority is set back to 0")
	}
	p, _ := pe.prev.GetPeek(f.id, f.video)
	if p.FrameCount != 3 || p.Raised {
		t.Fatalf("peek %+v", p)
	}
	if _, frames := pe.tool.counts(); frames < 3 {
		t.Fatalf("frames extracted %d", frames)
	}
	frame, err := pe.svc.PeekFrame(f.id, f.video, 2)
	if err != nil || !strings.HasPrefix(frame, pe.cache) {
		t.Fatalf("frame %s %v", frame, err)
	}
	if _, err := pe.svc.PeekFrame(f.id, f.video, 3); !apperrors.IsNotFound(err) {
		t.Fatalf("frame out of range: %v", err)
	}

	// the second peek (an MKV: its beginning only, sequential on) starts
	waitFor(t, "second peek", func() bool {
		return peekStatus(pe, f.id, f.other) == data.TorrentPeekDownloading && f.info().SeqDl
	})
	if info := f.info(); !info.FLPiecePrio || IsStoppedState(info.State) {
		t.Fatalf("toggles while a peek runs %+v", info)
	}
	// cancelling it restores everything: priority, toggles, stopped again, state removed
	if err := pe.svc.CancelPeek(ctx, f.id, f.other); err != nil {
		t.Fatal(err)
	}
	info := f.info()
	if filePrio(pe.torrentTestEnv, f.hash, f.other) != 0 || info.SeqDl || info.FLPiecePrio || !IsStoppedState(info.State) {
		t.Fatalf("restored: prio %d info %+v", filePrio(pe.torrentTestEnv, f.hash, f.other), info)
	}
	if _, ok := pe.prev.state(f.id); ok {
		t.Fatal("state removed")
	}
	if p, _ := pe.prev.GetPeek(f.id, f.other); p != nil {
		t.Fatal("cancelled peek removed")
	}

	// the gallery shows the peek; its data may be discarded
	view, err := pe.svc.View(ctx, user, f.id)
	if err != nil {
		t.Fatal(err)
	}
	var vid *TorrentPreviewVideo
	for i := range view.Videos {
		if view.Videos[i].Index == f.video {
			vid = &view.Videos[i]
		}
	}
	if vid == nil || vid.Peek == nil || vid.Peek.Status != data.TorrentPeekReady || vid.Peek.Frames != 3 || !vid.Discardable {
		t.Fatalf("video view %+v", vid)
	}
	if vid.ImageCount != 0 {
		t.Fatalf("image count %d", vid.ImageCount)
	}
	err = pe.svc.DiscardPeek(ctx, user, f.id, f.video, TorrentPeekDiscardRequest{})
	if !apperrors.IsTorrentError(err, apperrors.CodeTorrentConfirmRequired) {
		t.Fatalf("confirmation required: %v", err)
	}
	// a selected file is refused
	setFile(pe.torrentTestEnv, f.hash, f.video, func(fl *qbittorrent.TorrentFile) { fl.Priority = 1 })
	if err := pe.svc.DiscardPeek(ctx, user, f.id, f.video, TorrentPeekDiscardRequest{Confirm: true}); !apperrors.IsTorrentError(err, apperrors.CodeTorrentUnsafe) {
		t.Fatalf("selected file: %v", err)
	}
	setFile(pe.torrentTestEnv, f.hash, f.video, func(fl *qbittorrent.TorrentFile) { fl.Priority = 0 })
	local := filepath.Join(pe.media, "Pack", "video.mp4")
	if err := pe.svc.DiscardPeek(ctx, user, f.id, f.video, TorrentPeekDiscardRequest{Confirm: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(local); !os.IsNotExist(err) {
		t.Fatal("the partial file is deleted")
	}
	if _, err := os.Stat(filepath.Join(pe.media, "Pack", "other.mkv")); err != nil {
		t.Fatal("nothing else is deleted")
	}
	if len(pe.fake.CallsTo("torrents/recheck")) != 1 {
		t.Fatal("the torrent is rechecked")
	}
	if p, _ := pe.prev.GetPeek(f.id, f.video); p != nil {
		t.Fatal("the peek is forgotten")
	}
	if _, err := os.Stat(pe.svc.cache.PeekDir(f.id, f.video)); !os.IsNotExist(err) {
		t.Fatal("the frames are removed")
	}
}

// A peek that never gets its pieces times out: the priority and the torrent are restored.
// A peek whose frames cannot be read fails.
func TestPreviewPeekTimeoutAndFailure(t *testing.T) {
	f := newPeekFixture(t)
	pe := f.pe
	ctx := context.Background()
	user := userAccess(1, PermTorrentsPreview)
	if _, err := pe.svc.RequestPeek(ctx, user, f.id, f.video); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "downloading", func() bool { return peekStatus(pe, f.id, f.video) == data.TorrentPeekDownloading })
	f.clock.Advance(6 * time.Minute)
	waitFor(t, "failed", func() bool { return peekStatus(pe, f.id, f.video) == data.TorrentPeekFailed })
	// the failure is saved first, the priority is set back right after
	waitFor(t, "priority given back", func() bool { p, _ := pe.prev.GetPeek(f.id, f.video); return !p.Raised })
	p, _ := pe.prev.GetPeek(f.id, f.video)
	if !strings.Contains(p.Error, "timed out") {
		t.Fatalf("peek %+v", p)
	}
	waitFor(t, "restored after a timeout", func() bool {
		info := f.info()
		return filePrio(pe.torrentTestEnv, f.hash, f.video) == 0 && !info.SeqDl && !info.FLPiecePrio && IsStoppedState(info.State)
	})

	// extraction failure
	pe.tool.mu.Lock()
	pe.tool.failFrame = true
	pe.tool.mu.Unlock()
	if _, err := pe.svc.RequestPeek(ctx, user, f.id, f.video); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "downloading again", func() bool { return peekStatus(pe, f.id, f.video) == data.TorrentPeekDownloading })
	f.completeSpans(t, f.video)
	waitFor(t, "failed extraction", func() bool { return peekStatus(pe, f.id, f.video) == data.TorrentPeekFailed })
	p, _ = pe.prev.GetPeek(f.id, f.video)
	if !strings.Contains(p.Error, "no frame") {
		t.Fatalf("peek %+v", p)
	}

	// the torrent leaves qBittorrent: a running peek fails
	pe.tool.mu.Lock()
	pe.tool.failFrame = false
	pe.tool.mu.Unlock()
	pe.fake.SetPieces(f.hash, make([]int, f.meta.NumPieces), nil)
	if _, err := pe.svc.RequestPeek(ctx, user, f.id, f.other); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "downloading other", func() bool { return peekStatus(pe, f.id, f.other) == data.TorrentPeekDownloading })
	pe.fake.RemoveTorrent(f.hash)
	waitFor(t, "failed on removal", func() bool { return peekStatus(pe, f.id, f.other) == data.TorrentPeekFailed })
}

// "Done previewing" while a peek runs on a selected video: the peek keeps the file raised and
// sets it to the chosen priority when it finishes (not back to 0).
func TestPreviewDoneDuringPeek(t *testing.T) {
	f := newPeekFixture(t)
	pe := f.pe
	ctx := context.Background()
	manager := userAccess(1, PermTorrentsPreview, PermTorrentsManage)
	if _, err := pe.svc.StartImages(ctx, manager, f.id); err != nil {
		t.Fatal(err)
	}
	if _, err := pe.svc.RequestPeek(ctx, manager, f.id, f.other); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "peek downloading", func() bool {
		p, _ := pe.prev.GetPeek(f.id, f.other)
		return p != nil && p.Raised && peekStatus(pe, f.id, f.other) == data.TorrentPeekDownloading
	})
	sel := []int{f.other}
	if _, err := pe.svc.Done(ctx, manager, f.id, TorrentPreviewDoneRequest{Selected: &sel}); err != nil {
		t.Fatal(err)
	}
	p, _ := pe.prev.GetPeek(f.id, f.other)
	if p.OriginalPriority != 1 || filePrio(pe.torrentTestEnv, f.hash, f.other) != peekFilePriority {
		t.Fatalf("peek %+v prio %d", p, filePrio(pe.torrentTestEnv, f.hash, f.other))
	}
	f.completeSpans(t, f.other)
	waitFor(t, "ready", func() bool { return peekStatus(pe, f.id, f.other) == data.TorrentPeekReady })
	if filePrio(pe.torrentTestEnv, f.hash, f.other) != 1 {
		t.Fatalf("the selected video keeps downloading: %d", filePrio(pe.torrentTestEnv, f.hash, f.other))
	}
	if stopped(pe.torrentTestEnv, f.hash) {
		t.Fatal("a wanted file is incomplete: the torrent runs")
	}
}
