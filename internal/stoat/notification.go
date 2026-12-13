package stoat

import (
	"context"
	"fmt"
)

// SendNotification pushes content to the bridged channel, tied to the
// bridge's session (Turnstone #9, notification→reply loop). Replies to
// the notification route back to the session inherently — the channel
// is a single-session bridge, so the persisted session IS the tie.
//
// With no session yet the notification still sends: it is informational,
// and the next channel message starts the conversation. Send failures
// return an error; the notification is lost (no retry queue in v1 —
// producers treat notification as best-effort, see notify.Notify).
func (b *Bridge) SendNotification(ctx context.Context, content string) error {
	if content == "" {
		return fmt.Errorf("stoat: empty notification")
	}
	b.mu.Lock()
	session := b.session
	b.mu.Unlock()
	tie := session
	if tie == "" {
		tie = "(no session yet — informational)"
	}
	if err := b.client.SendMessage(ctx, b.channel, content); err != nil {
		return fmt.Errorf("stoat: notification send failed: %w", err)
	}
	b.logf("stoat: notification sent (tied to session %s)", tie)
	return nil
}
