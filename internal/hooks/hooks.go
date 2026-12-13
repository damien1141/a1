package hooks

import (
	"log/slog"
	"strings"
)

// HaltExitCode is the exit code that halts the whole turn. 2 blocks the
// current tool call; 49 sits in the no-man's-land between the
// generic-error range (1-30), the sysexits range (64-78), and the
// killed-by-signal range (128+) so it can't be hit by accident.
const HaltExitCode = 49

// HookMetadata is embedded in tool response metadata so a UI can display
// a hook indicator.
type HookMetadata struct {
	HookCount     int        `json:"hook_count"`
	Decision      string     `json:"decision"`
	Halt          bool       `json:"halt,omitempty"`
	Reason        string     `json:"reason,omitempty"`
	InputRewrite  bool       `json:"input_rewrite,omitempty"`
	OutputRewrite bool       `json:"output_rewrite,omitempty"`
	Hooks         []HookInfo `json:"hooks,omitempty"`
}

// HookInfo identifies a single hook that ran and its individual result.
type HookInfo struct {
	Name          string `json:"name"`
	Event         string `json:"event,omitempty"`
	Matcher       string `json:"matcher,omitempty"`
	Decision      string `json:"decision"`
	Halt          bool   `json:"halt,omitempty"`
	Reason        string `json:"reason,omitempty"`
	InputRewrite  bool   `json:"input_rewrite,omitempty"`
	OutputRewrite bool   `json:"output_rewrite,omitempty"`
}

// Decision represents the outcome of a single hook execution.
type Decision int

const (
	// DecisionNone means the hook expressed no opinion.
	DecisionNone Decision = iota
	// DecisionAllow means the hook explicitly allowed the action.
	DecisionAllow
	// DecisionDeny means the hook blocked the action.
	DecisionDeny
)

func (d Decision) String() string {
	switch d {
	case DecisionAllow:
		return "allow"
	case DecisionDeny:
		return "deny"
	default:
		return "none"
	}
}

// HookResult holds the parsed output of a single hook execution.
type HookResult struct {
	Decision      Decision
	Halt          bool   // If true, halt the whole turn.
	Reason        string // Deny or halt reason.
	Context       string // Extra context to inject (CC additionalContext).
	UpdatedInput  string // Shallow-merge patch against tool_input.
	UpdatedOutput string // Replacement for the tool's output.
}

// AggregateResult holds the combined outcome of all hooks for an event.
type AggregateResult struct {
	Decision      Decision
	Halt          bool       // Any hook requested halt.
	HookCount     int        // Number of hooks that ran.
	Hooks         []HookInfo // Info about each hook that ran (config order).
	Reason        string     // Concatenated deny/halt reasons.
	Context       string     // Concatenated context from all hooks.
	UpdatedInput  string     // Merged tool_input JSON (empty if no patches).
	UpdatedOutput string     // Replacement tool output; last writer wins.
}

// Blocked reports whether any hook denied the action or halted the turn.
func (a AggregateResult) Blocked() bool {
	return a.Decision == DecisionDeny || a.Halt
}

// aggregate merges multiple HookResults into a single AggregateResult.
// Results are processed in config order. Deny wins over allow, allow
// wins over none. Halt is sticky. Reasons and context concatenate in
// order. updated_input patches shallow-merge in order against the
// original tool input; updated_output is a whole replacement, so the
// last hook to set it wins.
func aggregate(results []HookResult, origToolInput string) AggregateResult {
	var (
		decision Decision
		halt     bool
		reasons  []string
		contexts []string
		merged   = origToolInput
		anyPatch = false
		output   string
	)
	for _, r := range results {
		switch r.Decision {
		case DecisionDeny:
			decision = DecisionDeny
			if r.Reason != "" {
				reasons = append(reasons, r.Reason)
			}
		case DecisionAllow:
			if decision != DecisionDeny {
				decision = DecisionAllow
			}
		case DecisionNone:
			// No change.
		}
		if r.Halt {
			halt = true
			if r.Reason != "" && r.Decision != DecisionDeny {
				// A halting hook that didn't also deny still contributes
				// its reason so the user sees it.
				reasons = append(reasons, r.Reason)
			}
		}
		if r.Context != "" {
			contexts = append(contexts, r.Context)
		}
		if r.UpdatedOutput != "" {
			output = r.UpdatedOutput
		}
		if r.UpdatedInput != "" {
			next, err := shallowMerge(merged, r.UpdatedInput)
			if err != nil {
				slog.Warn("hook updated_input patch rejected; ignoring",
					"error", err, "patch", r.UpdatedInput)
				continue
			}
			merged = next
			anyPatch = true
		}
	}

	agg := AggregateResult{
		Decision:      decision,
		Halt:          halt,
		HookCount:     len(results),
		UpdatedOutput: output,
	}
	if anyPatch {
		agg.UpdatedInput = merged
	}
	if len(reasons) > 0 {
		agg.Reason = strings.Join(reasons, "\n")
	}
	if len(contexts) > 0 {
		agg.Context = strings.Join(contexts, "\n")
	}
	return agg
}
