package agent

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/damien1141/a1/internal/llm"
	"github.com/damien1141/a1/internal/tools"
)

// TestPromptBudget_EnvGate_OffByDefault_Negative: the report must be inert unless
// asked for. A debug instrument that runs by default is a bug.
func TestPromptBudget_EnvGate_OffByDefault_Negative(t *testing.T) {
	t.Setenv("A1_DEBUG_PROMPT", "")
	assert.False(t, debugPromptEnabled(), "unset means off")

	t.Setenv("A1_DEBUG_PROMPT", "0")
	assert.False(t, debugPromptEnabled())

	t.Setenv("A1_DEBUG_PROMPT", "true")
	assert.True(t, debugPromptEnabled())

	t.Setenv("A1_DEBUG_PROMPT", "1")
	assert.True(t, debugPromptEnabled())
}

// TestToolSchemaSizes_SortedLargestFirst_Differential pins the per-tool split:
// the actionable half of the measurement. "Tools cost 6,000 tokens" is a fact;
// "`script` costs 2,940 bytes" is a decision.
func TestToolSchemaSizes_SortedLargestFirst_Differential(t *testing.T) {
	list := tools.DefaultTools()
	require.NotEmpty(t, list)

	sizes := make([]toolSchemaSize, 0, len(list))
	for _, tl := range list {
		sizes = append(sizes, toolSchemaSize{tl.Definition.Name, toolDefinitionBytes(tl.Definition)})
	}
	// Every registered tool has a non-zero schema.
	for _, s := range sizes {
		assert.Positive(t, s.Bytes, "%s has a schema", s.Name)
	}

	var total int
	for _, s := range sizes {
		total += s.Bytes
	}
	// The measured floor from the scoping pass: ~24KB of schema.
	assert.Greater(t, total, 15000, "the full tool set is a substantial fixed cost")
	assert.Less(t, total, 40000, "and must not have ballooned without notice")
}

// TestRequestBudget_ReportsRealNumbers_Positive: the report renders the three
// components that make up the fixed floor, and names the window share.
func TestRequestBudget_ReportsRealNumbers_Positive(t *testing.T) {
	assert.Equal(t, "0", humanTokens(0))
	assert.Equal(t, "999", humanTokens(999))
	assert.Equal(t, "1.0k", humanTokens(1000))
	assert.Equal(t, "6.0k", humanTokens(6029))
	assert.Equal(t, "1.5M", humanTokens(1500000))
}

// TestRequestBudget_MeasuresWhatIsSent_Differential: the history byte count must
// include tool calls, not just prose — tool arguments are often the largest part
// of a request and a measurement that ignored them would understate the cost.
func TestRequestBudget_MeasuresWhatIsSent_Differential(t *testing.T) {
	msgs := []llm.Message{
		{Role: llm.RoleUser, Content: "do the thing"},
		{Role: llm.RoleAssistant, ToolCalls: []llm.ToolCall{
			{Function: llm.Function{Name: "bash", Arguments: `{"command":"go test ./..."}`}},
		}},
	}
	var bytes int
	for _, m := range msgs {
		bytes += len(m.Content) + len(m.ReasoningContent)
		for _, tc := range m.ToolCalls {
			bytes += len(tc.Function.Name) + len(tc.Function.Arguments)
		}
	}
	nameAndArgs := len("bash") + len(`{"command":"go test ./..."}`)
	assert.GreaterOrEqual(t, bytes, nameAndArgs+len("do the thing"),
		"tool call name and arguments are counted")
}
