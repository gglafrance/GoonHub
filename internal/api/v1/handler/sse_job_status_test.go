package handler

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestJobStatusBroadcaster_OneComputationPerTick(t *testing.T) {
	var calls atomic.Int32
	b := newJobStatusBroadcaster(time.Hour, func() []byte {
		n := calls.Add(1)
		return []byte{byte(n)}
	})
	subs := make([]chan *jobStatusTick, 5)
	for i := range subs {
		subs[i] = b.Subscribe()
	}
	defer func() {
		for _, ch := range subs {
			b.Unsubscribe(ch)
		}
	}()

	b.broadcast()
	var wg sync.WaitGroup
	payloads := make([][]byte, len(subs))
	for i, ch := range subs {
		wg.Add(1)
		go func(i int, ch chan *jobStatusTick) {
			defer wg.Done()
			payloads[i] = b.Payload(<-ch)
		}(i, ch)
	}
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatalf("status computed %d times for one tick, want 1", calls.Load())
	}
	for i, p := range payloads {
		if len(p) != 1 || p[0] != 1 {
			t.Fatalf("stream %d got %v, want the shared payload", i, p)
		}
	}
}

func TestJobStatusBroadcaster_NoComputationWithoutReader(t *testing.T) {
	var calls atomic.Int32
	b := newJobStatusBroadcaster(time.Hour, func() []byte { calls.Add(1); return []byte("x") })
	ch := b.Subscribe()
	defer b.Unsubscribe(ch)
	b.broadcast()
	<-ch // a stream not allowed to see the status reads the tick and does not ask for the data
	if calls.Load() != 0 {
		t.Fatalf("status computed %d times, want 0", calls.Load())
	}
}

func TestJobStatusBroadcaster_SlowStreamGetsLatestTick(t *testing.T) {
	b := newJobStatusBroadcaster(time.Hour, func() []byte { return nil })
	ch := b.Subscribe()
	defer b.Unsubscribe(ch)
	b.broadcast()
	b.broadcast()
	first := <-ch
	select {
	case <-ch:
		t.Fatal("a stream holds one tick at most")
	default:
	}
	b.broadcast()
	if second := <-ch; second == first {
		t.Fatal("the pending tick must be replaced by the latest one")
	}
}

func TestJobStatusBroadcaster_LateReaderComputesFresh(t *testing.T) {
	var calls atomic.Int32
	now := time.Unix(1000, 0)
	b := newJobStatusBroadcaster(3*time.Second, func() []byte { calls.Add(1); return []byte("x") })
	b.now = func() time.Time { return now }
	ch := b.Subscribe()
	defer b.Unsubscribe(ch)
	b.broadcast()
	tick := <-ch
	b.Payload(tick)
	b.Payload(tick)
	if calls.Load() != 1 {
		t.Fatalf("on time: %d computations, want 1", calls.Load())
	}
	now = now.Add(2 * time.Second)
	b.Payload(tick)
	if calls.Load() != 2 {
		t.Fatalf("late reader: %d computations, want a fresh one", calls.Load())
	}
}

func TestJobStatusBroadcaster_TickerRunsWhileSubscribed(t *testing.T) {
	b := newJobStatusBroadcaster(5*time.Millisecond, func() []byte { return nil })
	ch := b.Subscribe()
	select {
	case <-ch:
	case <-time.After(2 * time.Second):
		t.Fatal("no tick received")
	}
	b.Unsubscribe(ch)
	b.mu.Lock()
	stopped := b.stop == nil
	b.mu.Unlock()
	if !stopped {
		t.Fatal("the ticker must stop with the last stream")
	}
	// a new stream starts it again
	ch = b.Subscribe()
	defer b.Unsubscribe(ch)
	select {
	case <-ch:
	case <-time.After(2 * time.Second):
		t.Fatal("no tick after resubscribing")
	}
}
