// Package notify is the channel notification seam (Turnstone #9, the
// notification→reply loop): producers — schedule wake-ups, job
// completions — push content to a bridged channel; the bridge sends it
// tied to its session, and channel replies route back to that session
// inherently (a1's channels are single-session bridges: the tie is the
// bridge's persisted session, so a reply to a notification lands in the
// conversation the notification came from).
//
// Turnstone's send_notification(channel_id, content, ws_id) carries an
// explicit workstream id because it multiplexes threads; a1's one-
// channel-per-process topology makes the tie implicit. The registry is
// a process default for the same reason: `a1 stoat`, `a1 discord`, and
// `a1 matrix` each bridge exactly one channel per process, so there is
// exactly one notifier to find.
package notify

import (
	"context"
	"sync"
)

// Notifier sends content to its channel, tied to the bridge's session.
type Notifier interface {
	SendNotification(ctx context.Context, content string) error
}

var (
	mu      sync.RWMutex
	current Notifier
)

// SetDefault registers the process notifier (called by a channel
// command after its bridge is constructed). nil clears it.
func SetDefault(n Notifier) {
	mu.Lock()
	defer mu.Unlock()
	current = n
}

// Default returns the registered notifier, or nil when no channel is
// bridged in this process.
func Default() Notifier {
	mu.RLock()
	defer mu.RUnlock()
	return current
}

// Notify sends content through the process notifier if one is
// registered; it reports whether a notifier existed. Producers use this
// to make channel notification best-effort: no channel, no failure.
func Notify(ctx context.Context, content string) bool {
	n := Default()
	if n == nil {
		return false
	}
	_ = n.SendNotification(ctx, content)
	return true
}
