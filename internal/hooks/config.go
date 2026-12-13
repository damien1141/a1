package hooks

import "time"

// HookConfig defines a user-configured shell command that fires on a hook
// event. Pure data: matcher compilation is owned by Runner, so a reload
// or round-trip can't silently drop compiled state.
//
// Hooks live in ~/.a1/hooks.yaml:
//
//	PreToolUse:
//	  - matcher: "bash|edit"   # regex over the tool name; empty = all
//	    command: "/path/to/check.sh"
//	    timeout: 10            # seconds; default 30
type HookConfig struct {
	// Name is a friendly display label. Falls back to Command when empty.
	Name string `json:"name,omitempty" yaml:"name,omitempty"`
	// Matcher is a regex tested against the tool name. Empty matches all.
	Matcher string `json:"matcher,omitempty" yaml:"matcher,omitempty"`
	// Command is the shell command to execute.
	Command string `json:"command" yaml:"command"`
	// Timeout is in seconds. Default 30.
	Timeout int `json:"timeout,omitempty" yaml:"timeout,omitempty"`
}

// DisplayName returns Name when set, otherwise Command.
func (h *HookConfig) DisplayName() string {
	if h.Name != "" {
		return h.Name
	}
	return h.Command
}

// TimeoutDuration returns the hook timeout, defaulting to 30s.
func (h *HookConfig) TimeoutDuration() time.Duration {
	if h.Timeout <= 0 {
		return 30 * time.Second
	}
	return time.Duration(h.Timeout) * time.Second
}
