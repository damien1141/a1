package discord

import (
	"context"
	"fmt"
)

// SendNotification pushes content to the bridged channel, tied to the
// bridge's session (Turnstone #9, notification→reply loop). Replies
// route back to the session inherently — single-session bridge.
func (b *Bridge) SendNotification(ctx context.Context, content string) error {
	if content == "" {
		return fmt.Errorf("discord: empty notification")
	}
	b.mu.Lock()
	session := b.session
	b.mu.Unlock()
	tie := session
	if tie == "" {
		tie = "(no session yet — informational)"
	}
	if err := b.client.SendMessage(ctx, b.channel, content); err != nil {
		return fmt.Errorf("discord: notification send failed: %w", err)
	}
	b.logf("discord: notification sent (tied to session %s)", tie)
	return nil
}
