package core

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestRunBoundedCallsEachIndexOnce(t *testing.T) {
	for _, tc := range []struct{ n, limit int }{{0, 4}, {1, 4}, {3, 1}, {10, 4}, {10, 20}} {
		calls := make([]int32, tc.n)
		runBounded(tc.n, tc.limit, func(i int) { atomic.AddInt32(&calls[i], 1) })
		for i, c := range calls {
			if c != 1 {
				t.Fatalf("n=%d limit=%d: index %d called %d times", tc.n, tc.limit, i, c)
			}
		}
	}
}

func TestRunBoundedRespectsLimit(t *testing.T) {
	var running, peak int32
	runBounded(12, 3, func(int) {
		now := atomic.AddInt32(&running, 1)
		for {
			old := atomic.LoadInt32(&peak)
			if now <= old || atomic.CompareAndSwapInt32(&peak, old, now) {
				break
			}
		}
		time.Sleep(5 * time.Millisecond)
		atomic.AddInt32(&running, -1)
	})
	if peak > 3 {
		t.Fatalf("peak concurrency %d, want at most 3", peak)
	}
	if peak < 2 {
		t.Fatalf("peak concurrency %d, the calls did not overlap", peak)
	}
}

func TestRunBoundedRaisesPanicAfterAllCalls(t *testing.T) {
	var mu sync.Mutex
	done := map[int]bool{}
	defer func() {
		r := recover()
		if r != "boom" {
			t.Fatalf("recovered %v, want boom", r)
		}
		mu.Lock()
		defer mu.Unlock()
		for i := 0; i < 6; i++ {
			if i != 2 && !done[i] {
				t.Fatalf("call %d did not finish before the panic was raised", i)
			}
		}
	}()
	runBounded(6, 2, func(i int) {
		if i == 2 {
			panic("boom")
		}
		time.Sleep(2 * time.Millisecond)
		mu.Lock()
		done[i] = true
		mu.Unlock()
	})
	t.Fatal("runBounded returned without raising the panic")
}
