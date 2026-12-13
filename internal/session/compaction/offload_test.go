package compaction

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/damien1141/a1/internal/llm"
)

// The offloaded-region companion: compaction drops a region from the model's
// context; the region's full text must stay reachable (markdown file +
// pointer in the summary). Fail-open: write errors never break compaction.

func offloadPrep(dir string) CompactionPreparation {
	return CompactionPreparation{
		OffloadDir: dir,
		MessagesToSummarize: []llm.Message{
			{Role: llm.RoleUser, Content: "what did we decide about the valve?"},
			{Role: llm.RoleAssistant, Content: "Let me check the settings.", ToolCalls: []llm.ToolCall{
				{ID: "call_1", Type: "function", Function: llm.Function{Name: "grep", Arguments: `{"query":"reverseTokens"}`}},
			}},
			{Role: llm.RoleTool, ToolCallID: "call_1", Content: "setting.go:116: reverseTokens: 16384"},
			{Role: llm.RoleAssistant, Content: "The valve keeps 16384 tokens of headroom."},
		},
		TurnPrefixMessages: nil,
	}
}

func TestApplyRegionOffloadWritesFileAndPointer(t *testing.T) {
	dir := t.TempDir()
	prep := offloadPrep(dir)
	prep.TurnPrefixMessages = nil // keep the count assertion simple

	out := applyRegionOffload(prep, "base summary")

	// The pointer is appended, naming the file and teaching the fix.
	assert.Contains(t, out, "base summary")
	assert.Contains(t, out, "[Offloaded history:")
	assert.Contains(t, out, "read that file instead of guessing")
	pathIdx := strings.Index(out, dir+string(os.PathSeparator)+"compacted-")
	require.Greater(t, pathIdx, 0, "the pointer must name the offload file")

	// The file exists and renders the region: roles, tool call, tool result.
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	assert.True(t, strings.HasPrefix(entries[0].Name(), "compacted-"))
	assert.True(t, strings.HasSuffix(entries[0].Name(), ".md"))

	body, err := os.ReadFile(filepath.Join(dir, entries[0].Name()))
	require.NoError(t, err)
	text := string(body)
	assert.Contains(t, text, "# Compacted history")
	assert.Contains(t, text, "## User\n\nwhat did we decide about the valve?")
	assert.Contains(t, text, "### Tool call: grep")
	assert.Contains(t, text, `{"query":"reverseTokens"}`)
	assert.Contains(t, text, "### Tool result [call_1]")
	assert.Contains(t, text, "reverseTokens: 16384")
	assert.Contains(t, text, "## Assistant\n\nThe valve keeps 16384 tokens of headroom.")
}

func TestApplyRegionOffloadIncludesTurnPrefix(t *testing.T) {
	dir := t.TempDir()
	prep := offloadPrep(dir)
	prep.TurnPrefixMessages = []llm.Message{
		{Role: llm.RoleUser, Content: "a mid-turn user message"},
	}
	out := applyRegionOffload(prep, "summary")
	assert.Contains(t, out, "[Offloaded history:")
	assert.Contains(t, out, "the 5 messages", "history + turn-prefix messages are counted together")

	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	body, err := os.ReadFile(filepath.Join(dir, entries[0].Name()))
	require.NoError(t, err)
	assert.Contains(t, string(body), "a mid-turn user message",
		"the turn-prefix region is part of the offload")
}

func TestApplyRegionOffloadNoDirIsNoOp(t *testing.T) {
	prep := offloadPrep("")
	out := applyRegionOffload(prep, "summary")
	assert.Equal(t, "summary", out)
}

func TestApplyRegionOffloadEmptyRegionIsNoOp(t *testing.T) {
	dir := t.TempDir()
	prep := CompactionPreparation{OffloadDir: dir}
	out := applyRegionOffload(prep, "summary")
	assert.Equal(t, "summary", out)
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	assert.Empty(t, entries, "no file is written for an empty region")
}

func TestApplyRegionOffloadWriteFailureIsFailOpen(t *testing.T) {
	// OffloadDir points at an existing FILE: the join produces a path under
	// a file, so the write fails — compaction must survive without the
	// pointer.
	dir := t.TempDir()
	blocker := filepath.Join(dir, "not-a-dir")
	require.NoError(t, os.WriteFile(blocker, []byte("x"), 0o644))

	prep := offloadPrep(blocker)
	prep.TurnPrefixMessages = nil
	out := applyRegionOffload(prep, "summary")
	assert.Equal(t, "summary", out, "a failed offload leaves the summary untouched")
}

func TestRenderOffloadedRegionIncludesReasoning(t *testing.T) {
	text := renderOffloadedRegion([]llm.Message{
		{
			Role:             llm.RoleAssistant,
			Content:          "thinking out loud",
			ReasoningContent: "the hidden chain of thought",
		},
	})
	assert.Contains(t, text, "### Reasoning\n\nthe hidden chain of thought")
}
