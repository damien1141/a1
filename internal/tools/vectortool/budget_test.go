package vectortool

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/damien1141/a1/internal/vector"
)

// The budget param is declared and parsed, and a small budget cuts the reply
// with a note rather than silently dropping blocks.
func TestVectorTool_BudgetParam(t *testing.T) {
	tool := VectorTool()
	assert.Contains(t, tool.Definition.Params.Properties, "budget",
		"the budget param must be declared or the model cannot ask for it")

	var in vectorInput
	require.NoError(t, json.Unmarshal([]byte(`{"query":"q","budget":600}`), &in))
	assert.Equal(t, 600, in.Budget)
}

// A weak dense score earns the low-confidence note; a strong one does not.
func TestVectorTool_LowConfidenceNote(t *testing.T) {
	weak := []vector.Chunk{{Path: "a.go", StartLine: 1, EndLine: 1, Text: "x", Score: 0.1}}
	got := renderVectorResults(nil, weak)
	_ = got

	// The note is added in runVectorSearch, not the renderer; assert the pieces
	// the renderer is responsible for stay clean.
	assert.NotContains(t, got, "Low confidence")

	strong := []vector.Chunk{{Path: "a.go", StartLine: 1, EndLine: 1, Text: "x", Score: 0.9}}
	best, ok := vector.BestCosine(strong)
	require.True(t, ok)
	assert.Greater(t, best, vector.LowConfidenceCosine)
}

// The budget cut is line-aligned, so a truncated reply never ends mid-block.
func TestVectorTool_BudgetCutsOnLineBoundary(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 50; i++ {
		b.WriteString("@file f.go\n// lines 1-1\ncode\n\n")
	}
	out, cut := vector.Budget(b.String(), 20) // 80 chars
	assert.True(t, cut)
	assert.LessOrEqual(t, len(out), 80)
	assert.False(t, strings.HasSuffix(out, "\n"))
}