package agent

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/damien1141/a1/internal/llm"
	"github.com/damien1141/a1/internal/session"
)

// Crash-window repair: an assistant message persisted before its tool
// results, with the harness dying in between, must still produce wire-valid
// history on resume — synthetic results right after the dangling assistant,
// tree never mutated.

func repairSession(t *testing.T) *Session {
	t.Helper()
	sess, err := NewSession(WithCwd(t.TempDir()))
	require.NoError(t, err)
	return sess
}

func assistantWithCalls(ids ...string) llm.Message {
	m := llm.Message{Role: llm.RoleAssistant, Content: "working on it"}
	for _, id := range ids {
		m.ToolCalls = append(m.ToolCalls, llm.ToolCall{
			ID: id, Type: "function",
			Function: llm.Function{Name: "grep", Arguments: `{}`},
		})
	}
	return m
}

func TestBuildContextRepairsDanglingToolCalls(t *testing.T) {
	sess := repairSession(t)
	require.NoError(t, sess.Append(llm.Message{Role: llm.RoleUser, Content: "run two greps"}))
	require.NoError(t, sess.Append(assistantWithCalls("call_a", "call_b")))
	// The crash window: only call_a's result made it to disk.
	require.NoError(t, sess.Append(llm.Message{Role: llm.RoleTool, ToolCallID: "call_a", Content: "result a"}))

	msgs := sess.BuildContext()

	// Locate the assistant message. The repair emits the synthetic right
	// after the dangling assistant (the wire-safe position), so the order is
	// synthetic(call_b) then the real result(call_a) as its entry emits later.
	// Both orders are wire-valid (providers match by tool_call_id); this pins
	// the actual emission order.
	ai := -1
	for i, m := range msgs {
		if m.Role == llm.RoleAssistant && len(m.ToolCalls) == 2 {
			ai = i
			break
		}
	}
	require.GreaterOrEqual(t, ai, 0)
	require.GreaterOrEqual(t, len(msgs), ai+3)

	assert.Equal(t, llm.RoleTool, msgs[ai+1].Role)
	assert.Equal(t, "call_b", msgs[ai+1].ToolCallID)
	assert.Contains(t, msgs[ai+1].Content, "harness was interrupted")
	assert.Contains(t, msgs[ai+1].Content, "re-run the tool")

	assert.Equal(t, llm.RoleTool, msgs[ai+2].Role)
	assert.Equal(t, "call_a", msgs[ai+2].ToolCallID)
	assert.Equal(t, "result a", msgs[ai+2].Content, "the real result keeps its content")
}

func TestBuildContextCleanHistoryUnchanged(t *testing.T) {
	sess := repairSession(t)
	require.NoError(t, sess.Append(llm.Message{Role: llm.RoleUser, Content: "hi"}))
	require.NoError(t, sess.Append(assistantWithCalls("call_a", "call_b")))
	require.NoError(t, sess.Append(llm.Message{Role: llm.RoleTool, ToolCallID: "call_a", Content: "r1"}))
	require.NoError(t, sess.Append(llm.Message{Role: llm.RoleTool, ToolCallID: "call_b", Content: "r2"}))

	msgs := sess.BuildContext()
	toolMsgs := 0
	for _, m := range msgs {
		if m.Role == llm.RoleTool {
			toolMsgs++
		}
	}
	assert.Equal(t, 2, toolMsgs, "a complete history gets no synthetics")
	for _, m := range msgs {
		assert.NotContains(t, m.Content, "harness was interrupted")
	}
}

func TestBuildContextRepairIsStableAcrossBuilds(t *testing.T) {
	sess := repairSession(t)
	require.NoError(t, sess.Append(llm.Message{Role: llm.RoleUser, Content: "hi"}))
	require.NoError(t, sess.Append(assistantWithCalls("call_a")))

	first := sess.BuildContext()
	second := sess.BuildContext()
	require.Equal(t, first, second, "the repair is deterministic across builds")

	count := 0
	for _, m := range first {
		if m.Role == llm.RoleTool && m.ToolCallID == "call_a" {
			count++
		}
	}
	assert.Equal(t, 1, count, "exactly one synthetic per dangling call, no duplicates")
}

func TestRepairDoesNotMutateTheTree(t *testing.T) {
	sess := repairSession(t)
	require.NoError(t, sess.Append(llm.Message{Role: llm.RoleUser, Content: "hi"}))
	require.NoError(t, sess.Append(assistantWithCalls("call_a")))

	_ = sess.BuildContext() // repair runs in the projection

	full := sess.AllEntries()
	for _, e := range full {
		m, ok := e.(session.SessionMessageEntry)
		if !ok {
			continue
		}
		assert.NotContains(t, m.Message.Content, "harness was interrupted",
			"the append-only tree never carries synthetics")
	}
}

func TestRepairIgnoresNonAssistantMessages(t *testing.T) {
	// A user message "with tool calls" is not a thing on the wire; the repair
	// only fires for messages that actually carry ToolCalls.
	sess := repairSession(t)
	require.NoError(t, sess.Append(llm.Message{Role: llm.RoleUser, Content: "plain"}))
	msgs := sess.BuildContext()
	for _, m := range msgs {
		assert.NotContains(t, m.Content, "harness was interrupted")
	}
}
