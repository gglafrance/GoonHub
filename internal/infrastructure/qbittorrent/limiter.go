package qbittorrent

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

// qBittorrent serves its WebAPI on its main thread: with a few thousand torrents, a
// sync/maindata or the files of a large torrent cost it a lot, and concurrent requests only
// queue up there (and slow the whole client down). The Limiter bounds the requests GoonHub
// has in flight, serves the user's requests before the background ones, and measures the
// latency so that the background work can back off (docs/TORRENTS.md, "Load on
// qBittorrent").

// Priority of a request.
type Priority int

const (
	// PriorityBackground: sync worker, backfill, feature workers (the default).
	PriorityBackground Priority = iota
	// PriorityInteractive: a user waits for the answer (API handlers).
	PriorityInteractive
)

type priorityKey struct{}

// WithPriority returns a context whose requests to qBittorrent have the priority.
func WithPriority(ctx context.Context, p Priority) context.Context {
	return context.WithValue(ctx, priorityKey{}, p)
}

// Interactive marks the requests of the context as user facing.
func Interactive(ctx context.Context) context.Context {
	return WithPriority(ctx, PriorityInteractive)
}

// PriorityOf is the priority of a context (background when unset).
func PriorityOf(ctx context.Context) Priority {
	if p, ok := ctx.Value(priorityKey{}).(Priority); ok {
		return p
	}
	return PriorityBackground
}

// Limiter defaults.
const (
	// DefaultMaxInFlight bounds the requests in flight. Background requests use at most
	// DefaultMaxInFlight-1 of them: one slot stays free for the user.
	DefaultMaxInFlight = 2
	// DefaultBusyLatency: qBittorrent is "busy" when the average latency reaches it, or when
	// a request has been running for 3 times as long.
	DefaultBusyLatency = time.Second
	// latencyAlpha is the weight of a new sample in the moving average.
	latencyAlpha = 0.25
	// latencyStaleAfter: an average older than this no longer says anything (no request
	// was made since): only the running requests count then.
	latencyStaleAfter = 2 * time.Minute
)

// ErrBusy: the request waited too long for a free slot (its context ended), or its context
// ended while qBittorrent was answering. errors.Is(err, ErrUnreachable) is false: the
// connection is fine, qBittorrent is slow.
var ErrBusy = errors.New("qbittorrent: busy (slow to answer)")

type busyError struct {
	endpoint string
	cause    error
}

func (e *busyError) Error() string {
	return fmt.Sprintf("qbittorrent: %s: busy (slow to answer): %v", e.endpoint, e.cause)
}

func (e *busyError) Is(target error) bool { return target == ErrBusy }

func (e *busyError) Unwrap() error { return e.cause }

// Load is the state of the limiter (GET /torrents/status).
type Load struct {
	// LatencyMS is the moving average of the request latency (time in qBittorrent, not in
	// the queue); 0 before the first request or when stale.
	LatencyMS int64 `json:"latency_ms"`
	// InFlight, QueuedInteractive and QueuedBackground count the requests.
	InFlight          int `json:"in_flight"`
	QueuedInteractive int `json:"queued_interactive"`
	QueuedBackground  int `json:"queued_background"`
	// OldestMS is the age of the oldest running request.
	OldestMS int64 `json:"oldest_ms"`
	// Busy: qBittorrent answers slowly (see DefaultBusyLatency).
	Busy bool `json:"busy"`
}

type waiter struct {
	ready   chan struct{}
	granted bool   // set under mu
	id      uint64 // running id once granted (read after ready is closed, or under mu)
}

// Limiter is a priority semaphore measuring the latency. Safe for concurrent use.
type Limiter struct {
	max         int
	busyLatency time.Duration
	now         func() time.Time

	mu         sync.Mutex
	inFlight   int
	background int
	queues     [2][]*waiter // by Priority
	running    map[uint64]time.Time
	nextID     uint64
	avg        float64 // ms
	avgAt      time.Time
	hasAvg     bool
}

// NewLimiter creates a limiter (maxInFlight <= 0: DefaultMaxInFlight; busyLatency <= 0:
// DefaultBusyLatency).
func NewLimiter(maxInFlight int, busyLatency time.Duration) *Limiter {
	if maxInFlight <= 0 {
		maxInFlight = DefaultMaxInFlight
	}
	if busyLatency <= 0 {
		busyLatency = DefaultBusyLatency
	}
	return &Limiter{max: maxInFlight, busyLatency: busyLatency, now: time.Now, running: map[uint64]time.Time{}}
}

// maxBackground is the slots background requests may use.
func (l *Limiter) maxBackground() int {
	if l.max > 1 {
		return l.max - 1
	}
	return 1
}

// canStart reports whether a request of the priority may start now. Must hold mu.
func (l *Limiter) canStart(p Priority) bool {
	if l.inFlight >= l.max {
		return false
	}
	if p == PriorityInteractive {
		return true
	}
	return len(l.queues[PriorityInteractive]) == 0 && l.background < l.maxBackground()
}

// take records a started request. Must hold mu.
func (l *Limiter) take(p Priority) uint64 {
	l.inFlight++
	if p == PriorityBackground {
		l.background++
	}
	l.nextID++
	l.running[l.nextID] = l.now()
	return l.nextID
}

// Ticket is a running request; Done must be called once.
type Ticket struct {
	l    *Limiter
	id   uint64
	prio Priority
	once sync.Once
}

// Acquire waits for a slot (interactive requests first, FIFO within a priority). It returns
// ctx's error (wrapped in ErrBusy) when ctx ends first.
func (l *Limiter) Acquire(ctx context.Context, p Priority) (*Ticket, error) {
	l.mu.Lock()
	if len(l.queues[p]) == 0 && l.canStart(p) {
		id := l.take(p)
		l.mu.Unlock()
		return &Ticket{l: l, id: id, prio: p}, nil
	}
	w := &waiter{ready: make(chan struct{})}
	l.queues[p] = append(l.queues[p], w)
	l.mu.Unlock()

	select {
	case <-w.ready:
		return &Ticket{l: l, id: w.id, prio: p}, nil
	case <-ctx.Done():
		l.mu.Lock()
		if w.granted {
			// granted while giving up: hand the slot over
			id := w.id
			l.mu.Unlock()
			(&Ticket{l: l, id: id, prio: p}).Done(0, false)
			return nil, ctx.Err()
		}
		q := l.queues[p]
		for i, x := range q {
			if x == w {
				l.queues[p] = append(q[:i:i], q[i+1:]...)
				break
			}
		}
		// a background waiter may have been held back by this interactive one
		l.grantLocked()
		l.mu.Unlock()
		return nil, ctx.Err()
	}
}

// grantLocked starts the waiting requests that may run. Must hold mu.
func (l *Limiter) grantLocked() {
	for _, p := range []Priority{PriorityInteractive, PriorityBackground} {
		for len(l.queues[p]) > 0 && l.canStart(p) {
			w := l.queues[p][0]
			l.queues[p] = l.queues[p][1:]
			w.id = l.take(p)
			w.granted = true
			close(w.ready)
		}
	}
}

// Done frees the slot. elapsed is the time qBittorrent took; sample false skips the latency
// sample (the request failed before reaching qBittorrent).
func (t *Ticket) Done(elapsed time.Duration, sample bool) {
	t.once.Do(func() {
		l := t.l
		l.mu.Lock()
		defer l.mu.Unlock()
		delete(l.running, t.id)
		l.inFlight--
		if t.prio == PriorityBackground {
			l.background--
		}
		if sample {
			l.observeLocked(elapsed)
		}
		l.grantLocked()
	})
}

// observeLocked adds a latency sample. Must hold mu.
func (l *Limiter) observeLocked(d time.Duration) {
	ms := float64(d) / float64(time.Millisecond)
	now := l.now()
	if !l.hasAvg || now.Sub(l.avgAt) > latencyStaleAfter {
		l.avg = ms
	} else {
		l.avg = latencyAlpha*ms + (1-latencyAlpha)*l.avg
	}
	l.avgAt, l.hasAvg = now, true
}

// Observe adds a latency sample measured elsewhere (tests).
func (l *Limiter) Observe(d time.Duration) {
	l.mu.Lock()
	l.observeLocked(d)
	l.mu.Unlock()
}

// Load returns the state of the limiter.
func (l *Limiter) Load() Load {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	out := Load{InFlight: l.inFlight, QueuedInteractive: len(l.queues[PriorityInteractive]), QueuedBackground: len(l.queues[PriorityBackground])}
	if l.hasAvg && now.Sub(l.avgAt) <= latencyStaleAfter {
		out.LatencyMS = int64(l.avg + 0.5)
	}
	var oldest time.Duration
	for _, started := range l.running {
		if d := now.Sub(started); d > oldest {
			oldest = d
		}
	}
	out.OldestMS = oldest.Milliseconds()
	out.Busy = out.LatencyMS >= l.busyLatency.Milliseconds() || oldest >= 3*l.busyLatency
	return out
}
