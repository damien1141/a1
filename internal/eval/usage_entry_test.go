package eval

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/damien1141/a1/internal/llm"
	"github.com/damien1141/a1/internal/session"
)

// TestWalkAssistantEntry_ReadsEntryUsage_Positive is the regression pin for a run
// that reported "tokens 0" for every task while the session files held real counts.
//
// llm.Message.Usage is json:"-" — it is a live-only field, so a re-loaded session
// has a zero struct there. The counts ride SessionMessageEntry.Usage instead, and
// the scorer was reading the wrong one.
func TestWalkAssistantEntry_ReadsEntryUsage_Positive(t *testing.T) {
	res := &EvalResult{TokensByModel: map[string]int64{}}
	e := session.SessionMessageEntry{
		Message: llm.Message{Role: llm.RoleAssistant, Content: "done"},
		// The entry carries the counts; Message.Usage is deliberately zero,
		// matching a session that was written to disk and read back.
		Usage: llm.Usage{TotalTokens: 10858, PromptTokens: 9000, CompletionTokens: 1858},
	}
	walkAssistantEntry(e, "m", res)
	assert.Equal(t, int64(10858), res.TotalTokens, "the entry's usage must be read")
	assert.Equal(t, int64(10858), res.TokensByModel["m"])
}

// TestWalkAssistantEntry_FallsBackToMessageUsage_Negative: an in-memory entry
// mirrors the message's usage, and that path must keep working.
func TestWalkAssistantEntry_FallsBackToMessageUsage_Negative(t *testing.T) {
	res := &EvalResult{TokensByModel: map[string]int64{}}
	e := session.SessionMessageEntry{
		Message: llm.Message{
			Role:    llm.RoleAssistant,
			Content: "done",
			Usage:   llm.Usage{TotalTokens: 420},
		},
	}
	walkAssistantEntry(e, "m", res)
	assert.Equal(t, int64(420), res.TotalTokens)
}

// TestWalkAssistantEntry_NoUsageIsZero_Negative: a message with no counts must not
// invent a row.
func TestWalkAssistantEntry_NoUsageIsZero_Negative(t *testing.T) {
	res := &EvalResult{TokensByModel: map[string]int64{}}
	walkAssistantEntry(session.SessionMessageEntry{
		Message: llm.Message{Role: llm.RoleAssistant, Content: "hi"},
	}, "m", res)
	assert.Zero(t, res.TotalTokens)
}
