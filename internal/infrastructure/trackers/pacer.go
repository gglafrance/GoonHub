package trackers

import (
	"context"
	"sync"
	"time"
)

// Pacer spaces the requests to a tracker. Background requests (the crawl) keep Interval between
// them; interactive requests (a user waiting) only keep the gap between them and push the next
// background request back by Interval. A 429 backs everything off.
type Pacer struct {
	mu             sync.Mutex
	interval       time.Duration
	gap            time.Duration
	nextAny        time.Time
	nextBackground time.Time
	now            func() time.Time
	sleep          func(ctx context.Context, d time.Duration) error
}

// NewPacer creates a pacer.
func NewPacer(interval, gap time.Duration) *Pacer {
	return &Pacer{interval: interval, gap: gap, now: time.Now, sleep: sleepCtx}
}

// SetInterval changes the background interval.
func (p *Pacer) SetInterval(d time.Duration) {
	p.mu.Lock()
	p.interval = d
	p.mu.Unlock()
}

// Wait waits for the turn of a request (reserved at once, so concurrent callers queue).
func (p *Pacer) Wait(ctx context.Context, interactive bool) error {
	p.mu.Lock()
	now := p.now()
	var at time.Time
	if interactive {
		at = maxTime(now, p.nextAny)
		p.nextAny = at.Add(p.gap)
		p.nextBackground = maxTime(p.nextBackground, at.Add(p.interval))
	} else {
		at = maxTime(now, maxTime(p.nextAny, p.nextBackground))
		p.nextAny = at.Add(p.gap)
		p.nextBackground = at.Add(p.interval)
	}
	p.mu.Unlock()
	if d := at.Sub(now); d > 0 {
		return p.sleep(ctx, d)
	}
	return ctx.Err()
}

// Backoff delays every request by d from now.
func (p *Pacer) Backoff(d time.Duration) {
	p.mu.Lock()
	t := p.now().Add(d)
	p.nextAny = maxTime(p.nextAny, t)
	p.nextBackground = maxTime(p.nextBackground, t)
	p.mu.Unlock()
}

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
