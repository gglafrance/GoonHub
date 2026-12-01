package handler

import (
	"sync"
	"time"
)

// jobStatusInterval is how often the open streams receive the job status.
const jobStatusInterval = 3 * time.Second

// jobStatusTick is one tick of the job status broadcaster. Its payload (the jobs:status event
// data) is computed at most once, by the first stream allowed to see it: every stream of the
// tick sends the same content, and nothing is computed when no stream may see the status.
type jobStatusTick struct {
	at      time.Time
	compute func() []byte
	once    sync.Once
	data    []byte
}

// Data returns the payload of the tick (nil when it could not be built).
func (t *jobStatusTick) Data() []byte {
	t.once.Do(func() { t.data = t.compute() })
	return t.data
}

// jobStatusBroadcaster runs one ticker for all the open streams instead of one per stream, so
// the job status (several queries) is computed once per tick whatever the number of streams.
// The ticker runs only while at least one stream is subscribed.
type jobStatusBroadcaster struct {
	interval time.Duration
	compute  func() []byte
	now      func() time.Time

	mu   sync.Mutex
	subs map[chan *jobStatusTick]struct{}
	stop chan struct{}
}

func newJobStatusBroadcaster(interval time.Duration, compute func() []byte) *jobStatusBroadcaster {
	return &jobStatusBroadcaster{
		interval: interval,
		compute:  compute,
		now:      time.Now,
		subs:     make(map[chan *jobStatusTick]struct{}),
	}
}

// Subscribe registers a stream. The channel receives the ticks; like a time.Ticker it holds one
// tick, and a stream too slow to read it gets the latest tick only.
func (b *jobStatusBroadcaster) Subscribe() chan *jobStatusTick {
	ch := make(chan *jobStatusTick, 1)
	b.mu.Lock()
	defer b.mu.Unlock()
	b.subs[ch] = struct{}{}
	if b.stop == nil {
		b.stop = make(chan struct{})
		go b.run(b.stop)
	}
	return ch
}

// Unsubscribe removes a stream; the ticker stops with the last one.
func (b *jobStatusBroadcaster) Unsubscribe(ch chan *jobStatusTick) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.subs, ch)
	if len(b.subs) == 0 && b.stop != nil {
		close(b.stop)
		b.stop = nil
	}
}

func (b *jobStatusBroadcaster) run(stop chan struct{}) {
	ticker := time.NewTicker(b.interval)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			b.broadcast()
		}
	}
}

// broadcast hands a new tick to every subscribed stream, replacing a tick not read yet.
func (b *jobStatusBroadcaster) broadcast() {
	tick := &jobStatusTick{at: b.now(), compute: b.compute}
	b.mu.Lock()
	defer b.mu.Unlock()
	for ch := range b.subs {
		select {
		case ch <- tick:
		default:
			select {
			case <-ch:
			default:
			}
			select {
			case ch <- tick:
			default:
			}
		}
	}
}

// Payload returns the data a stream sends for a tick: the tick's shared payload, or a fresh one
// when the stream reads the tick late (it was busy writing), so a stream never sends a status
// older than the one it would have computed itself.
func (b *jobStatusBroadcaster) Payload(tick *jobStatusTick) []byte {
	if b.now().Sub(tick.at) > b.interval/3 {
		return b.compute()
	}
	return tick.Data()
}
