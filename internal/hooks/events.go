// Package hooks runs user-defined shell commands that fire on hook
// events (e.g. PreToolUse), returning decisions that control agent
// behavior. Ported from Crush (FSL-1.1-MIT) with the stdin/stdout
// contract kept Claude Code-compatible, so scripts written for CC's
// hooks keep working under a1.
//
// The event surface:
//
//	PreToolUse / PostToolUse / PostToolUseFailure — tool lifecycle; the
//	  only events whose hooks carry a tool name a matcher tests against.
//	PermissionRequest / PermissionResult — gate flow (wire-ready).
//	SessionStart / SessionEnd — session lifecycle.
//	TurnStart / TurnEnd / StopFailure / Interrupt — turn lifecycle.
//	PreCompact / PostCompact — compaction; PreCompact hooks can block it.
package hooks

// Hook event names.
const (
	EventPreToolUse         = "PreToolUse"
	EventPostToolUse        = "PostToolUse"
	EventPostToolUseFailure = "PostToolUseFailure"
	EventPermissionRequest  = "PermissionRequest"
	EventPermissionResult   = "PermissionResult"
	EventSessionStart       = "SessionStart"
	EventSessionEnd         = "SessionEnd"
	EventTurnStart          = "TurnStart"
	EventTurnEnd            = "TurnEnd"
	EventStopFailure        = "StopFailure"
	EventInterrupt          = "Interrupt"
	EventPreCompact         = "PreCompact"
	EventPostCompact        = "PostCompact"
)

// carriesTool maps each event name to whether it carries a tool call a
// matcher can be tested against.
var carriesTool = map[string]bool{
	EventPreToolUse:         true,
	EventPostToolUse:        true,
	EventPostToolUseFailure: true,
	EventPermissionRequest:  true,
	EventPermissionResult:   true,
}

// Event describes one firing of the hook system. Tool is nil for
// lifecycle events; the remaining fields carry the event-specific
// context the payload exposes on stdin.
type Event struct {
	Name      string
	SessionID string

	// Tool is the call a tool event is about; nil for lifecycle events.
	Tool *ToolCall

	// ToolResponse is the tool's output (PostToolUse).
	ToolResponse *string
	// Error describes the failure (PostToolUseFailure, StopFailure).
	Error string
	// LastAssistantMessage is the assistant's text for the turn (TurnEnd).
	LastAssistantMessage *string
	// Decision is the permission outcome (PermissionResult).
	Decision string
	// Source is why the session started (SessionStart).
	Source string
	// Reason is why the session ended (SessionEnd).
	Reason string
	// Trigger is why compaction ran (PreCompact, PostCompact).
	Trigger string
}

// ToolCall is the tool invocation a tool event is about.
type ToolCall struct {
	Name  string
	ID    string
	Input string // raw JSON object
}

func (ev Event) toolName() string {
	if ev.Tool == nil {
		return ""
	}
	return ev.Tool.Name
}
