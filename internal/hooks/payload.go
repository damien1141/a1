package hooks

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strings"
)

// SupportedOutputVersion is the highest envelope version this build
// understands. Hooks may omit `version` (treated as 1); unknown higher
// versions are still parsed but logged.
const SupportedOutputVersion = 1

// Payload is the JSON structure piped to hook commands via stdin. Field
// names follow Claude Code where an equivalent exists so scripts written
// for it keep working; `event` is kept alongside `hook_event_name`
// because earlier releases of the source shipped it. ToolInput is
// emitted as a parsed JSON object, not a string.
type Payload struct {
	Event                string          `json:"event"`
	HookEventName        string          `json:"hook_event_name"`
	SessionID            string          `json:"session_id"`
	CWD                  string          `json:"cwd"`
	ToolName             string          `json:"tool_name,omitempty"`
	ToolInput            json.RawMessage `json:"tool_input,omitempty"`
	ToolUseID            string          `json:"tool_use_id,omitempty"`
	ToolResponse         *string         `json:"tool_response,omitempty"`
	Error                string          `json:"error,omitempty"`
	LastAssistantMessage *string         `json:"last_assistant_message,omitempty"`
	Decision             string          `json:"decision,omitempty"`
	Source               string          `json:"source,omitempty"`
	Reason               string          `json:"reason,omitempty"`
	Trigger              string          `json:"trigger,omitempty"`
}

// BuildPayload constructs the JSON stdin payload for an event.
func BuildPayload(ev Event, cwd string) []byte {
	p := Payload{
		Event:                ev.Name,
		HookEventName:        ev.Name,
		SessionID:            ev.SessionID,
		CWD:                  cwd,
		ToolResponse:         ev.ToolResponse,
		Error:                ev.Error,
		LastAssistantMessage: ev.LastAssistantMessage,
		Decision:             ev.Decision,
		Source:               ev.Source,
		Reason:               ev.Reason,
		Trigger:              ev.Trigger,
	}
	if ev.Tool != nil {
		p.ToolName = ev.Tool.Name
		p.ToolUseID = ev.Tool.ID
		if in := strings.TrimSpace(ev.Tool.Input); in != "" {
			// Emit as a parsed object; fall back to an empty object when
			// the input is not valid JSON rather than leaking a string.
			var probe any
			if json.Unmarshal([]byte(in), &probe) == nil {
				p.ToolInput = json.RawMessage(in)
			} else {
				p.ToolInput = json.RawMessage(`{}`)
			}
		}
	}
	b, err := json.Marshal(p)
	if err != nil {
		// Only reachable on malformed internals; never fail the event.
		slog.Warn("hooks: payload marshal failed", "error", err)
		return []byte(`{}`)
	}
	return b
}

// BuildEnv returns the environment for a hook command: the process
// environment plus A1_* event markers and CLAUDE_PROJECT_DIR (CC
// compatibility). Tool variables inherited from an outer a1 are dropped
// so tool-less events don't report a stale tool.
func BuildEnv(ev Event, cwd, projectDir string) []string {
	env := slices.DeleteFunc(os.Environ(), func(kv string) bool {
		return strings.HasPrefix(kv, "A1_TOOL_NAME=") ||
			strings.HasPrefix(kv, "A1_TOOL_USE_ID=") ||
			strings.HasPrefix(kv, "A1_EVENT=")
	})
	env = append(env,
		fmt.Sprintf("A1_EVENT=%s", ev.Name),
		fmt.Sprintf("A1_SESSION_ID=%s", ev.SessionID),
		fmt.Sprintf("A1_CWD=%s", cwd),
		fmt.Sprintf("A1_PROJECT_DIR=%s", projectDir),
		fmt.Sprintf("CLAUDE_PROJECT_DIR=%s", projectDir),
	)
	if ev.Tool == nil {
		return env
	}
	env = append(env,
		fmt.Sprintf("A1_TOOL_NAME=%s", ev.Tool.Name),
		fmt.Sprintf("A1_TOOL_USE_ID=%s", ev.Tool.ID),
	)
	return env
}

// parseStdout parses a hook's stdout as the decision envelope. The bool
// reports whether a valid envelope was present at all.
func parseStdout(stdout string) (HookResult, bool) {
	stdout = strings.TrimSpace(stdout)
	if stdout == "" {
		return HookResult{Decision: DecisionNone}, false
	}

	var parsed struct {
		Version            int             `json:"version"`
		Decision           string          `json:"decision"`
		Halt               bool            `json:"halt"`
		Reason             string          `json:"reason"`
		Context            json.RawMessage `json:"context"`
		UpdatedInput       json.RawMessage `json:"updated_input"`
		UpdatedOutput      json.RawMessage `json:"updated_output"`
		Continue           *bool           `json:"continue"`
		StopReason         string          `json:"stopReason"`
		HookSpecificOutput json.RawMessage `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal([]byte(stdout), &parsed); err != nil {
		return HookResult{Decision: DecisionNone}, false
	}

	if parsed.Version > SupportedOutputVersion {
		slog.Debug("hook output declares a newer envelope version than this build supports",
			"version", parsed.Version, "supported", SupportedOutputVersion)
	}

	result := HookResult{
		Decision:      parseDecision(parsed.Decision),
		Halt:          parsed.Halt,
		Reason:        parsed.Reason,
		Context:       parseContext(parsed.Context),
		UpdatedInput:  rawToString(parsed.UpdatedInput),
		UpdatedOutput: rawToString(parsed.UpdatedOutput),
	}
	// CC's `continue: false` halts the turn.
	if parsed.Continue != nil && !*parsed.Continue {
		result.Halt = true
		if parsed.StopReason != "" {
			result.Reason = parsed.StopReason
		}
	}
	if len(parsed.HookSpecificOutput) > 0 {
		applyClaudeCodeOutput(&result, parsed.HookSpecificOutput)
	}
	return result, true
}

// parseDecision maps the envelope's decision string. CC's "block" is an
// alias for "deny".
func parseDecision(s string) Decision {
	switch s {
	case "allow":
		return DecisionAllow
	case "deny", "block":
		return DecisionDeny
	default:
		return DecisionNone
	}
}

// parseContext accepts either a single string or an array of strings.
func parseContext(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var one string
	if json.Unmarshal(raw, &one) == nil {
		return one
	}
	var many []string
	if json.Unmarshal(raw, &many) == nil {
		return strings.Join(many, "\n")
	}
	return ""
}

// applyClaudeCodeOutput maps CC's hookSpecificOutput fields onto the
// result: permissionDecision (allow/deny) + reason, additionalContext
// (string or array), updatedInput/updatedOutput.
func applyClaudeCodeOutput(result *HookResult, raw json.RawMessage) {
	var spec struct {
		PermissionDecision       string          `json:"permissionDecision"`
		PermissionDecisionReason string          `json:"permissionDecisionReason"`
		AdditionalContext        json.RawMessage `json:"additionalContext"`
		UpdatedInput             json.RawMessage `json:"updatedInput"`
		UpdatedOutput            json.RawMessage `json:"updatedOutput"`
	}
	if json.Unmarshal(raw, &spec) != nil {
		return
	}
	switch spec.PermissionDecision {
	case "allow":
		result.Decision = DecisionAllow
	case "deny":
		result.Decision = DecisionDeny
		if result.Reason == "" {
			result.Reason = spec.PermissionDecisionReason
		}
	}
	if ctx := parseContext(spec.AdditionalContext); ctx != "" {
		if result.Context != "" {
			result.Context += "\n"
		}
		result.Context += ctx
	}
	if ui := rawToString(spec.UpdatedInput); ui != "" {
		result.UpdatedInput = ui
	}
	if uo := rawToString(spec.UpdatedOutput); uo != "" {
		result.UpdatedOutput = uo
	}
}

func rawToString(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	s := string(raw)
	if s == "null" {
		return ""
	}
	// A JSON string value carries its replacement as the decoded string,
	// not the quoted envelope text; an object (updated_input patch) stays
	// raw JSON for shallowMerge to parse.
	if len(s) >= 2 && s[0] == '"' {
		var decoded string
		if json.Unmarshal(raw, &decoded) == nil {
			return decoded
		}
	}
	return s
}

// shallowMerge applies a top-level-keys patch to base (both JSON
// objects): patch keys overwrite base keys, absent keys are preserved.
// Key order is not preserved (JSON semantics don't require it).
func shallowMerge(base, patch string) (string, error) {
	if strings.TrimSpace(base) == "" {
		base = "{}"
	}
	var baseObj, patchObj map[string]any
	if err := json.Unmarshal([]byte(base), &baseObj); err != nil {
		return "", fmt.Errorf("base is not a JSON object: %w", err)
	}
	if baseObj == nil {
		return "", fmt.Errorf("base is not a JSON object")
	}
	if err := json.Unmarshal([]byte(patch), &patchObj); err != nil {
		return "", fmt.Errorf("patch is not a JSON object: %w", err)
	}
	if patchObj == nil {
		return "", fmt.Errorf("patch is not a JSON object")
	}
	for k, v := range patchObj {
		baseObj[k] = v
	}
	out, err := json.Marshal(baseObj)
	if err != nil {
		return "", err
	}
	return string(out), nil
}
