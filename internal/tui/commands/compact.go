package commands

import (
	"context"
	"errors"
	"time"

	"github.com/damien1141/a1/internal/components/palette"
	"github.com/damien1141/a1/internal/components/toast"
	"github.com/damien1141/a1/internal/tui/controller"
)

// CompactCommands owns /compact: a user-initiated context compaction.
//
// The engine compacts automatically when the context crosses the growth-gate
// threshold or the safety valve. /compact lets the user trigger it on demand
// — useful when the user is about to paste a large reference and wants to
// free up the window first, or when a long tool run filled the context
// faster than the gate expected.
type CompactCommands struct {
	Bus  *controller.Bus
	Ctrl *controller.EngineController
	// AutoCompact reports the current automatic-compaction state; the
	// palette toggle reads it at run time. Nil (tests) means "enabled".
	AutoCompact func() bool
	// SetAutoCompact flips automatic compaction. Nil is a no-op.
	SetAutoCompact func(bool)
	// StreamActive reports whether a reply or command is running. /compact
	// is refused while a stream is active because compaction mutates the
	// session tree the engine is mid-turn building, which would race.
	StreamActive func() bool
}

// Register wires /compact into r.
func (c *CompactCommands) Register(r *CommandRegistry) {
	if c == nil || r == nil {
		return
	}
	r.Register(Command{
		Name:        "compact",
		Description: "Compact the context window now",
		Slash:       true,
		Insert:      "/compact",
		Run: func(_ Context, _ []string) error {
			c.Run(context.Background())
			return nil
		},
		Build: func(_ Context) palette.PaletteCommand {
			return palette.PaletteCommand{
				ID:       "compact-now",
				Noun:     "session",
				Verb:     "Compact context now",
				Keywords: []string{"compact", "context"},
				Run:      func() { c.Run(context.Background()) },
			}
		},
	})
	// The automatic-compaction toggle. The label is state-free on purpose:
	// the palette list is rebuilt on extension reload, not on every open,
	// so a baked-in "On/Off" would go stale. The toast names the new state.
	r.Register(Command{
		Name:        "autocompact",
		Description: "Toggle automatic context compaction",
		Build: func(_ Context) palette.PaletteCommand {
			return palette.PaletteCommand{
				ID:       "autocompact",
				Noun:     "session",
				Verb:     "Toggle automatic compaction",
				Keywords: []string{"compact", "context", "auto", "automatic"},
				Run: func() {
					on := c.AutoCompact == nil || !c.AutoCompact()
					if c.SetAutoCompact != nil {
						c.SetAutoCompact(on)
					}
					state := "off"
					if on {
						state = "on"
					}
					publishToast(c.Bus, "Automatic compaction "+state, toast.ToastInfo, 3*time.Second)
				},
			}
		},
	})
}

// Run triggers a forced compaction in the background and toasts the outcome.
//
// The compaction itself is a full summarize round-trip — tens of seconds on
// a large context — so it must never run on the UI goroutine: the previous
// synchronous flow froze the whole TUI for the length of the call (the
// reported "when you call /compact the tui just freezes"). Run arms the
// controller's compacting flag synchronously (busy guards see it
// immediately), toasts "Compacting context…" so the press registered, and
// the outcome lands when the background call finishes:
//
//   - compaction ran: green "Context compacted"
//   - nothing to summarize: warning "Nothing to compact"
//   - already running: warning "Compaction already running"
//   - error: red "Compaction failed: <err>"
//
// Refused outright (warning toast, no compaction attempt) when a stream is
// active. Compaction while the engine is mid-turn would race the engine's
// own session-tree mutation, so the guard is conservative.
func (c *CompactCommands) Run(ctx context.Context) {
	if c == nil {
		return
	}
	if c.Ctrl != nil && c.Ctrl.Compacting() {
		publishToast(c.Bus, "Compaction already running", toast.ToastWarning, 3*time.Second)
		return
	}
	if c.StreamActive != nil && c.StreamActive() {
		publishToast(c.Bus, "Cannot compact while a reply or command is running", toast.ToastWarning, 3*time.Second)
		return
	}
	if c.Ctrl == nil {
		publishToast(c.Bus, "Compaction unavailable (engine not configured)", toast.ToastError, 3*time.Second)
		return
	}
	publishToast(c.Bus, "Compacting context…", toast.ToastInfo, 3*time.Second)
	c.Ctrl.StartForceCompact(ctx, func(err error) {
		switch {
		case err == nil:
			publishToast(c.Bus, "Context compacted", toast.ToastSuccess, 3*time.Second)
		case errors.Is(err, controller.ErrNothingToCompact):
			publishToast(c.Bus, "Nothing to compact", toast.ToastWarning, 3*time.Second)
		case errors.Is(err, controller.ErrCompactionRunning):
			publishToast(c.Bus, "Compaction already running", toast.ToastWarning, 3*time.Second)
		default:
			publishToast(c.Bus, "Compaction failed: "+err.Error(), toast.ToastError, 4*time.Second)
		}
	})
}
