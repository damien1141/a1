package agent

import (
	"github.com/damien1141/a1/internal/llm"
	"github.com/damien1141/a1/internal/session"
)

// Crash-window repair for interrupted tool calls.
//
// The engine persists an assistant message BEFORE its tool results ("order
// matters: Append(msg) sets the leaf so each tool message's ParentID points
// at the assistant msg" — engine.go). A crash inside that window leaves an
// assistant message with tool calls that never got results. On resume,
// BuildContext would hand the provider history it rejects — every tool_use
// needs its tool_result — and the session stays unresumable until manual
// surgery.
//
// Crush treats interrupted tool calls as a first-class state
// (interrupted_tool_call_test.go); Turnstone's ledger trichotomy says the
// same thing: a dispatch that never completed is "unknown", never silently
// absent. a1's answer is projection-level repair: the synthetic result is
// emitted right after the dangling assistant message (the only position the
// wire accepts), the append-only tree is never mutated, and the scan is by
// ToolCallID over the whole path — so every build emits exactly one synthetic
// per dangling call, with no duplicates within a projection.

// interruptedToolResultNote is the synthetic result's content: it must teach
// the model what happened and what to do.
const interruptedToolResultNote = "tool result missing — the harness was interrupted before this tool call completed. " +
	"The result is unknown; re-run the tool if you still need it."

// appendInterruptedRepairs appends a synthetic tool result for every tool
// call in m that has no matching tool-result message anywhere in the session
// path. Non-assistant messages and messages without tool calls pass through.
func appendInterruptedRepairs(msgs []llm.Message, entries []session.MessageEntry, m llm.Message) []llm.Message {
	if len(m.ToolCalls) == 0 {
		return msgs
	}
	for _, tc := range m.ToolCalls {
		if tc.ID == "" {
			continue
		}
		found := false
		for _, e := range entries {
			em, ok := e.(session.SessionMessageEntry)
			if !ok {
				continue
			}
			if em.Message.Role == llm.RoleTool && em.Message.ToolCallID == tc.ID {
				found = true
				break
			}
		}
		if !found {
			msgs = append(msgs, llm.Message{
				Role:       llm.RoleTool,
				ToolCallID: tc.ID,
				Content:    interruptedToolResultNote,
			})
		}
	}
	return msgs
}
