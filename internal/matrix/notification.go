package matrix

import (
	"context"
	"fmt"
)

// SendNotification pushes content to the bridged room as a bot NOTICE
// (semantically right for harness-originated messages: they render
// distinct from user messages), tied to the bridge's session (Turnstone
// #9, notification→reply loop). Replies route back to the session
// inherently — single-session bridge.
func (b *Bridge) SendNotification(ctx context.Context, content string) error {
	if content == "" {
		return fmt.Errorf("matrix: empty notification")
	}
	b.mu.Lock()
	session := b.session
	b.mu.Unlock()
	tie := session
	if tie == "" {
		tie = "(no session yet — informational)"
	}
	if _, err := b.client.SendNotice(ctx, b.room, content); err != nil {
		return fmt.Errorf("matrix: notification send failed: %w", err)
	}
	b.logf("matrix: notification sent (tied to session %s)", tie)
	return nil
}
