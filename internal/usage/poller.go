package usage

import (
	"context"
	"sync"
	"time"
)

// Poller keeps one cached snapshot of provider spend and balance.
//
// The surfaces read the cached value and never block on the network: a footer
// segment must not stall a frame, and a usage API must never sit on a turn's
// critical path. Refresh happens on a timer, and a failure marks the snapshot
// stale rather than clearing it — showing the last known number with an age is
// more useful than a blank.
type Poller struct {
	client *Client
	// refresh is how often a poll happens.
	refresh time.Duration
	// now is injected so tests can age a snapshot without sleeping.
	now func() time.Time

	mu   sync.RWMutex
	snap Snapshot

	// started guards against two concurrent runs.
	started bool
}

// NewPoller returns a poller over client. A nil or unconfigured client yields a
// poller that never calls anything: Run returns immediately and Snapshot stays
// empty, which is how "usage: none" renders as nothing rather than an error.
func NewPoller(client *Client, refresh time.Duration) *Poller {
	if refresh <= 0 {
		refresh = 5 * time.Minute
	}
	return &Poller{client: client, refresh: refresh, now: time.Now}
}

// Snapshot returns the current cached reading. Safe on a nil poller.
func (p *Poller) Snapshot() Snapshot {
	if p == nil {
		return Snapshot{}
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.snap
}

// Refresh polls once, synchronously, and updates the snapshot.
//
// Separated from Run so a surface can force a refresh (a settings save, a manual
// click) without waiting for the timer.
func (p *Poller) Refresh(ctx context.Context) Snapshot {
	if p == nil || p.client == nil || !p.client.Configured() {
		return Snapshot{}
	}

	// One poll cycle, bounded: the usage endpoint is not on a critical path, but
	// an unbounded wait would leak a goroutine per refresh.
	pollCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	spend, spendErr := p.client.Spend(pollCtx, "", "")
	var bal Balance
	var balErr error
	if spendErr == nil {
		bal, balErr = p.client.FetchBalance(pollCtx)
	}

	next := Snapshot{Spend: spend, Balance: bal, FetchedAt: p.now()}
	// Prefer the first error encountered: a spend failure is the more informative
	// one (the balance may still be readable but pointless without spend).
	switch {
	case spendErr != nil:
		next.Err = spendErr
	case balErr != nil:
		next.Err = balErr
	}

	// A failed poll keeps the last good numbers, annotated. A blank widget on a
	// transient 503 is worse than a slightly stale figure.
	if next.Err != nil {
		p.mu.RLock()
		prev := p.snap
		p.mu.RUnlock()
		if prev.Healthy() {
			prev.Err = next.Err
			next = prev
		}
	}

	p.mu.Lock()
	p.snap = next
	p.mu.Unlock()
	return next
}

// Run polls until ctx is done. A no-op when usage is unconfigured.
func (p *Poller) Run(ctx context.Context) {
	if p == nil || p.client == nil || !p.client.Configured() {
		return
	}
	p.mu.Lock()
	if p.started {
		p.mu.Unlock()
		return
	}
	p.started = true
	p.mu.Unlock()

	p.Refresh(ctx)
	ticker := time.NewTicker(p.refresh)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			p.Refresh(ctx)
		}
	}
}

// SetNow replaces the clock. Tests only.
func (p *Poller) SetNow(fn func() time.Time) {
	if p == nil || fn == nil {
		return
	}
	p.mu.Lock()
	p.now = fn
	p.mu.Unlock()
}

// SeedSnapshotForTest installs a snapshot without any network call. Test-only.
func SeedSnapshotForTest(p *Poller, s Snapshot) {
	if p == nil {
		return
	}
	p.mu.Lock()
	p.snap = s
	p.mu.Unlock()
}
