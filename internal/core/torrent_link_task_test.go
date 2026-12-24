package core

import (
	"sync"
	"testing"

	"goonhub/internal/data"
	"goonhub/pkg/torrentmeta"
)

// A torrent has one link task at a time, whoever asks for it and however close the requests are.
func TestTorrentLinkTask_QueuedOnce(t *testing.T) {
	raw, meta := buildTestTorrent(t, "Pack", torrentmeta.BuildFile{Path: "a.mkv", Data: randomBytes(11, 40000)})
	le := newLinkEnv(t, func(le *linkEnv) { seedBuilt(le.torrentTestEnv, raw, meta, 1) })
	id := le.dbID(t, meta.ID(), 1)

	// the worker stays in a first job while its repository is locked: the queue only fills
	le.links.mu.Lock()
	defer le.links.mu.Unlock()
	if _, err := le.svc.RunLink(id, false, false); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the worker in its job", func() bool { return le.svc.task(id).State == "running" && len(le.svc.jobs) == 0 })

	request := map[string]func() error{
		"link":   func() error { _, err := le.svc.RunLink(id, false, false); return err },
		"verify": func() error { _, err := le.svc.Verify(id, []int{0}, data.TorrentLinkLevelFull); return err },
	}
	for name, ask := range request {
		for range 300 {
			le.svc.setTask(id, TorrentLinkTask{State: "done"})
			var start, done sync.WaitGroup
			start.Add(1)
			for range 8 {
				done.Add(1)
				go func() {
					defer done.Done()
					start.Wait()
					_ = ask()
				}()
			}
			start.Done()
			done.Wait()
			if queued := le.drainTasks(); queued != 1 {
				t.Fatalf("%d %s jobs queued for one torrent, want 1", queued, name)
			}
		}
	}
}

// drainTasks empties the queue of the link worker and returns how many link tasks it held (the
// passes that follow a sync are not tasks).
func (le *linkEnv) drainTasks() (n int) {
	for {
		select {
		case j := <-le.svc.jobs:
			if j.kind != "sync" {
				n++
			}
		default:
			return n
		}
	}
}
