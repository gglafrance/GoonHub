package qbittorrent_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"goonhub/internal/infrastructure/qbittorrent"
	"goonhub/internal/infrastructure/qbittorrent/qbtfake"
)

// acquireAsync starts an Acquire and returns a channel receiving its ticket.
func acquireAsync(l *qbittorrent.Limiter, ctx context.Context, p qbittorrent.Priority) <-chan *qbittorrent.Ticket {
	ch := make(chan *qbittorrent.Ticket, 1)
	go func() {
		t, err := l.Acquire(ctx, p)
		if err != nil {
			close(ch)
			return
		}
		ch <- t
	}()
	return ch
}

func waitQueued(t *testing.T, l *qbittorrent.Limiter, interactive, background int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		ld := l.Load()
		if ld.QueuedInteractive == interactive && ld.QueuedBackground == background {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("queued %d/%d, want %d/%d", ld.QueuedInteractive, ld.QueuedBackground, interactive, background)
		}
		time.Sleep(time.Millisecond)
	}
}

func notReady(t *testing.T, ch <-chan *qbittorrent.Ticket, what string) {
	t.Helper()
	select {
	case <-ch:
		t.Fatalf("%s started too early", what)
	case <-time.After(30 * time.Millisecond):
	}
}

func ready(t *testing.T, ch <-chan *qbittorrent.Ticket, what string) *qbittorrent.Ticket {
	t.Helper()
	select {
	case tk, ok := <-ch:
		if !ok {
			t.Fatalf("%s failed", what)
		}
		return tk
	case <-time.After(2 * time.Second):
		t.Fatalf("%s never started", what)
	}
	return nil
}

func TestLimiterKeepsASlotForTheUser(t *testing.T) {
	l := qbittorrent.NewLimiter(2, time.Second)
	ctx := context.Background()
	bg1, err := l.Acquire(ctx, qbittorrent.PriorityBackground)
	if err != nil {
		t.Fatal(err)
	}
	// background work uses at most max-1 slots
	bg2 := acquireAsync(l, ctx, qbittorrent.PriorityBackground)
	waitQueued(t, l, 0, 1)
	notReady(t, bg2, "second background request")
	// the user gets the free slot at once
	ui, err := l.Acquire(ctx, qbittorrent.PriorityInteractive)
	if err != nil {
		t.Fatal(err)
	}
	if ld := l.Load(); ld.InFlight != 2 {
		t.Fatalf("in flight %d", ld.InFlight)
	}
	ui.Done(10*time.Millisecond, true)
	notReady(t, bg2, "background request on the user's slot")
	bg1.Done(10*time.Millisecond, true)
	ready(t, bg2, "second background request").Done(0, false)
	if ld := l.Load(); ld.InFlight != 0 || ld.QueuedBackground != 0 {
		t.Fatalf("load after release %+v", ld)
	}
}

func TestLimiterServesInteractiveFirst(t *testing.T) {
	l := qbittorrent.NewLimiter(1, time.Second)
	ctx := context.Background()
	first, _ := l.Acquire(ctx, qbittorrent.PriorityBackground)
	bg := acquireAsync(l, ctx, qbittorrent.PriorityBackground)
	waitQueued(t, l, 0, 1)
	ui := acquireAsync(l, ctx, qbittorrent.PriorityInteractive)
	waitQueued(t, l, 1, 1)
	first.Done(0, false)
	tk := ready(t, ui, "interactive request")
	notReady(t, bg, "background request before the interactive one")
	tk.Done(0, false)
	ready(t, bg, "background request").Done(0, false)
}

func TestLimiterGiveUpWhileQueued(t *testing.T) {
	l := qbittorrent.NewLimiter(1, time.Second)
	first, _ := l.Acquire(context.Background(), qbittorrent.PriorityInteractive)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := l.Acquire(ctx, qbittorrent.PriorityInteractive); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("queued request past its deadline: %v", err)
	}
	// an interactive waiter that gave up no longer holds the background back
	bg := acquireAsync(l, context.Background(), qbittorrent.PriorityBackground)
	waitQueued(t, l, 0, 1)
	first.Done(0, false)
	ready(t, bg, "background request").Done(0, false)
	if ld := l.Load(); ld.InFlight != 0 || ld.QueuedInteractive != 0 {
		t.Fatalf("load %+v", ld)
	}
}

func TestLimiterNeverExceedsMax(t *testing.T) {
	l := qbittorrent.NewLimiter(3, time.Second)
	var cur, peak, bgCur, bgPeak atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < 64; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			p := qbittorrent.PriorityBackground
			if i%3 == 0 {
				p = qbittorrent.PriorityInteractive
			}
			ctx := context.Background()
			if i%7 == 0 {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, time.Duration(i%5)*time.Millisecond)
				defer cancel()
			}
			tk, err := l.Acquire(ctx, p)
			if err != nil {
				return
			}
			n := cur.Add(1)
			for old := peak.Load(); n > old && !peak.CompareAndSwap(old, n); old = peak.Load() {
			}
			if p == qbittorrent.PriorityBackground {
				b := bgCur.Add(1)
				for old := bgPeak.Load(); b > old && !bgPeak.CompareAndSwap(old, b); old = bgPeak.Load() {
				}
			}
			time.Sleep(time.Millisecond)
			// before the slot is given back: the next request may start at once
			if p == qbittorrent.PriorityBackground {
				bgCur.Add(-1)
			}
			cur.Add(-1)
			tk.Done(time.Millisecond, true)
		}(i)
	}
	wg.Wait()
	if peak.Load() > 3 || bgPeak.Load() > 2 {
		t.Fatalf("peak %d (background %d)", peak.Load(), bgPeak.Load())
	}
	if ld := l.Load(); ld.InFlight != 0 || ld.QueuedBackground != 0 || ld.QueuedInteractive != 0 {
		t.Fatalf("load after the run %+v", ld)
	}
}

func TestLimiterLatencyAndBusy(t *testing.T) {
	l := qbittorrent.NewLimiter(2, time.Second)
	if ld := l.Load(); ld.LatencyMS != 0 || ld.Busy {
		t.Fatalf("fresh limiter %+v", ld)
	}
	l.Observe(100 * time.Millisecond)
	if ld := l.Load(); ld.LatencyMS != 100 || ld.Busy {
		t.Fatalf("after one sample %+v", ld)
	}
	for i := 0; i < 10; i++ {
		l.Observe(6 * time.Second)
	}
	if ld := l.Load(); ld.LatencyMS < 5000 || !ld.Busy {
		t.Fatalf("slow qBittorrent not busy: %+v", ld)
	}
	for i := 0; i < 30; i++ {
		l.Observe(20 * time.Millisecond)
	}
	if ld := l.Load(); ld.LatencyMS > 100 || ld.Busy {
		t.Fatalf("recovered qBittorrent still busy: %+v", ld)
	}
}

func TestLimitedClientBoundsRequestsAndDetachesSlowOnes(t *testing.T) {
	fake := qbtfake.New(t)
	fake.AddTorrent(qbittorrent.TorrentInfo{Hash: "aaaa", Name: "A"}, []qbittorrent.TorrentFile{{Name: "A/a.mp4", Size: 1}}, nil)
	lim := qbittorrent.NewLimiter(2, 50*time.Millisecond)
	c := qbittorrent.NewLimitedClient(qbittorrent.NewHTTPClient(qbittorrent.Config{BaseURL: fake.URL(), Username: qbtfake.DefaultUsername, Password: qbtfake.DefaultPassword}), lim)
	if err := c.Login(context.Background()); err != nil {
		t.Fatal(err)
	}
	fake.SetDelay("torrents/files", 150*time.Millisecond)

	// six background reads at once: one at a time in qBittorrent
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := c.Files(context.Background(), "aaaa"); err != nil {
				t.Error(err)
			}
		}()
	}
	time.Sleep(20 * time.Millisecond)
	// meanwhile a user request is served on the free slot
	start := time.Now()
	if _, err := c.Version(qbittorrent.Interactive(context.Background())); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > 140*time.Millisecond {
		t.Fatalf("the user request waited behind the background ones: %v", d)
	}
	wg.Wait()
	if n := fake.MaxInFlight(); n > 2 {
		t.Fatalf("qBittorrent saw %d requests at once", n)
	}
	if ld := c.Load(); ld.LatencyMS < 100 || !ld.Busy {
		t.Fatalf("latency not measured: %+v", ld)
	}

	// a caller giving up gets ErrBusy at once; the request completes in the background,
	// keeping its slot until then
	ctx, cancel := context.WithTimeout(qbittorrent.Interactive(context.Background()), 30*time.Millisecond)
	defer cancel()
	start = time.Now()
	_, err := c.Files(ctx, "aaaa")
	if !errors.Is(err, qbittorrent.ErrBusy) || errors.Is(err, qbittorrent.ErrUnreachable) {
		t.Fatalf("timed out request: %v", err)
	}
	if d := time.Since(start); d > 120*time.Millisecond {
		t.Fatalf("the caller waited for the slow answer: %v", d)
	}
	if c.Load().InFlight != 1 {
		t.Fatalf("the abandoned request released its slot early: %+v", c.Load())
	}
	deadline := time.Now().Add(2 * time.Second)
	for c.Load().InFlight != 0 {
		if time.Now().After(deadline) {
			t.Fatal("the abandoned request never completed")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if n := len(fake.CallsTo("torrents/files")); n != 7 {
		t.Fatalf("files requests %d", n)
	}
}

func TestPriorityOfContext(t *testing.T) {
	if qbittorrent.PriorityOf(context.Background()) != qbittorrent.PriorityBackground {
		t.Fatal("default must be background")
	}
	if qbittorrent.PriorityOf(qbittorrent.Interactive(context.Background())) != qbittorrent.PriorityInteractive {
		t.Fatal("interactive not kept")
	}
}
