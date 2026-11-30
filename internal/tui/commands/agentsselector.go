package commands

import (
	"time"

	"github.com/damien1141/a1/internal/components/palette"
	"github.com/damien1141/a1/internal/components/toast"
	"github.com/damien1141/a1/internal/tui/controller"
)

// AgentsSelectorCommands wires the sub-agent model-selector toggle into the
// palette and slash.
//
// The toggle exists because the selector makes a decision-model call before each
// spawn. A role with a candidate pool is an opt-in, but a user may want it off for
// a session — a local endpoint with no decision model, a latency-sensitive
// stretch, or simply preferring the static mapping — without editing config.yaml
// and restarting.
type AgentsSelectorCommands struct {
	Ctrl agentsSelectorController
	Bus  *controller.Bus
}

// agentsSelectorController is the surface this command needs.
type agentsSelectorController interface {
	AgentsSelectorEnabled() bool
	SetAgentsSelectorEnabled(bool)
}

// Register wires the entry into r (palette + slash).
func (t *AgentsSelectorCommands) Register(r *CommandRegistry) {
	if t == nil || r == nil || t.Ctrl == nil {
		return
	}
	r.Register(Command{
		Name:        "agentsselector",
		Description: "Sub-agent model selection (jev picks a model per task)",
		Slash:       true,
		NeedsArgs:   true,
		Run: func(_ Context, args []string) error {
			t.runSlash(args)
			return nil
		},
		ArgCompleter: func(args []string) []ArgItem {
			if len(args) > 0 {
				return nil
			}
			return []ArgItem{
				{Insert: "on", Description: "let jev pick a model per sub-agent task"},
				{Insert: "off", Description: "always use the configured static role model"},
			}
		},
		Build: func(ctx Context) palette.PaletteCommand {
			return t.buildPalette()
		},
	})
}

// runSlash handles `/agentsselector on|off` and the bare form (status).
func (t *AgentsSelectorCommands) runSlash(args []string) {
	if len(args) == 0 {
		publishToast(t.Bus, t.status(), toast.ToastInfo, 3*time.Second)
		return
	}
	switch normalizeToggle(args[0]) {
	case "on":
		t.set(true)
	case "off":
		t.set(false)
	default:
		publishToast(t.Bus, "usage: /agentsselector on|off", toast.ToastError, 3*time.Second)
	}
}

// buildPalette renders settings → sub-agent model selection: on/off with a ✓ on
// the current state.
func (t *AgentsSelectorCommands) buildPalette() palette.PaletteCommand {
	on := t.Ctrl != nil && t.Ctrl.AgentsSelectorEnabled()

	mark := func(v bool) string {
		if v == on {
			return "✓ "
		}
		return "  "
	}
	sub := []palette.PaletteCommand{
		{
			ID:       "agentsselector-on",
			Verb:     mark(true) + "on — jev picks a model per task",
			Keywords: []string{"on", "enable", "jev", "auto", "per-task"},
			Run:      func() { t.set(true) },
		},
		{
			ID:       "agentsselector-off",
			Verb:     mark(false) + "off — always use the static role model",
			Keywords: []string{"off", "disable", "static", "fixed", "manual"},
			Run:      func() { t.set(false) },
		},
	}
	return palette.PaletteCommand{
		ID:           "settings-agentsselector",
		Noun:         "settings",
		Verb:         "sub-agent model selection",
		Keywords:     []string{"agents", "sub-agent", "subagent", "model", "select", "jev", "role", "spawn"},
		SubmenuTitle: "Sub-agent model selection",
		Submenu:      sub,
	}
}

// set applies the toggle and reports the new state.
func (t *AgentsSelectorCommands) set(on bool) {
	if t.Ctrl == nil {
		return
	}
	t.Ctrl.SetAgentsSelectorEnabled(on)
	publishToast(t.Bus, t.status(), toast.ToastSuccess, 2*time.Second)
}

// status renders the current state as a toast line.
func (t *AgentsSelectorCommands) status() string {
	if t.Ctrl != nil && t.Ctrl.AgentsSelectorEnabled() {
		return "Sub-agent model selection: on (jev picks per task)"
	}
	return "Sub-agent model selection: off (static role models)"
}

// normalizeToggle maps the accepted spellings onto on/off.
func normalizeToggle(s string) string {
	switch s {
	case "on", "true", "1", "yes", "enable", "enabled":
		return "on"
	case "off", "false", "0", "no", "disable", "disabled":
		return "off"
	default:
		return ""
	}
}
