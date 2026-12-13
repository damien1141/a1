package compaction

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/damien1141/a1/internal/llm"
)

// stubCompactor returns a fixed summary regardless of the request.
type stubCompactor struct{ text string }

func (s stubCompactor) Compact(_ context.Context, _ llm.CompactRequest) (llm.CompactResult, error) {
	return llm.CompactResult{Text: s.text}, nil
}

// TestPreviousPreserveDataSurvivesCompaction: the collection side
// (compact.go reads the previous round's PreserveData into the
// preparation) was already wired; the consumer side was missing — the
// new Compaction dropped it. The carry-forward is the contract: whatever
// PreserveData a producer wrote in an earlier round must survive into
// every subsequent round's entry.
func TestPreviousPreserveDataSurvivesCompaction(t *testing.T) {
	prep := CompactionPreparation{
		FirstKeptEntryId: "entry-2",
		MessagesToSummarize: []llm.Message{
			{Role: llm.RoleUser, Content: "old message"},
		},
		PreviousPreserveData: map[string]any{"hook": "preserve-me"},
	}

	out, err := Compact(context.Background(), prep, stubCompactor{text: "summary"})
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"hook": "preserve-me"}, out.PreserveData,
		"previous rounds' preserveData must survive into the new entry")
	assert.Equal(t, "summary", out.Summary)
}

// TestPreviousPreserveDataAbsentStaysAbsent: the no-previous-round case
// stays nil (no empty-map fabrication).
func TestPreviousPreserveDataAbsentStaysAbsent(t *testing.T) {
	prep := CompactionPreparation{
		FirstKeptEntryId: "entry-1",
		MessagesToSummarize: []llm.Message{
			{Role: llm.RoleUser, Content: "first message"},
		},
	}
	out, err := Compact(context.Background(), prep, stubCompactor{text: "summary"})
	require.NoError(t, err)
	assert.Nil(t, out.PreserveData)
}
