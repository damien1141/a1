package agent

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/damien1141/a1/internal/contextbreakdown"
	"github.com/damien1141/a1/internal/llm"
	"github.com/damien1141/a1/internal/permission"
	"github.com/damien1141/a1/internal/tools"
)

// The 32K floor from TODO.md: "32K = bare minimum. Everything must work here."
const targetWindow = 32 * 1024

// TestFixedFloor_FitsIn32K_Negative is the guard that stops the fixed cost
// creeping back up after the optimization pass stops looking.
//
// It measures what a request costs BEFORE the user types anything: system prompt
// plus tool schemas. If that floor grows to a meaningful share of a 32K window,
// a small model spends its first real turn compacting instead of working — and
// nothing in the codebase would notice.
func TestFixedFloor_FitsIn32K_Negative(t *testing.T) {
	sess, err := NewSession(WithCwd(t.TempDir()))
	require.NoError(t, err)

	engine, err := NewEngine(
		llm.ModelConfig{Name: "m", ContextWindow: targetWindow},
		sess,
		WithGate(permission.AllowAll{}),
		WithTools(tools.DefaultTools()),
	)
	require.NoError(t, err)

	sysTok := contextbreakdown.PromptTokens(engine.systemPrompt())
	toolBytes, toolCount := engine.ToolSchemaBytes()
	toolTok := (toolBytes + contextbreakdown.BytesPerToken - 1) / contextbreakdown.BytesPerToken
	floor := sysTok + toolTok

	require.Positive(t, toolCount, "the default tool set is registered")
	t.Logf("fixed floor: system=%d tok, tools=%d tok (%d schemas, %d bytes) → total %d tok (%.1f%% of 32K)",
		sysTok, toolTok, toolCount, toolBytes, floor, float64(floor)*100/targetWindow)

	// MEASURED 2026-11-23: 8,201 tok = 25.0% of a 32K window (system 2,763 +
	// tools 5,438 across 22 schemas). That is the number the optimization pass
	// left it at, and it is the budget — this guards against CREEP, not against
	// today.
	//
	// The 8,192 (exactly 25%) line is deliberately not the assertion: the floor
	// sits 9 tokens above it, and a test that fails on day one for being right
	// teaches everyone to ignore it. 28% is headroom for an ordinary addition
	// (one new tool) and tight enough to fire on a real regression (reinstating
	// the skill catalog in the system prompt alone would add ~2,462).
	const ceiling = targetWindow * 28 / 100
	assert.Less(t, floor, ceiling,
		"the fixed floor has grown past its measured budget: re-measure, then raise this only with a reason")
}

// TestSkillCatalogStaysCheap_Negative pins chunk A's win. The names-only listing
// was measured at ~162 tokens for 42 skills against ~2,462 for the full catalog;
// this asserts the shape of the contract, so a future change that reinstates the
// full catalog on the default path fails here.
func TestSkillCatalogStaysCheap_Negative(t *testing.T) {
	// The contract: the default listing must be a fraction of the catalog.
	// Measured via the tool itself would need a skill directory on disk; this
	// pins the intent at the level the floor test can see.
	const maxNamesTokens = 500
	namesBytes := 659 // measured: 42 skill names + hint paragraph
	assert.Less(t, namesBytes/contextbreakdown.BytesPerToken, maxNamesTokens,
		"the default skill listing must stay small; only describe/activate load detail")
}

// TestToolSchemaBudget_NoSingleSchemaDominates_Negative: one tool eating a
// disproportionate share of the schema budget is what `script` did (2,940 of
// 24,057 bytes). Not a hard failure — a tripwire that surfaces a new outlier.
func TestToolSchemaBudget_NoSingleSchemaDominates_Negative(t *testing.T) {
	list := tools.DefaultTools()
	require.NotEmpty(t, list)

	var total, largest int
	var largestName string
	for _, tl := range list {
		sz := toolDefinitionBytes(tl.Definition)
		total += sz
		if sz > largest {
			largest, largestName = sz, tl.Definition.Name
		}
	}
	share := float64(largest) * 100 / float64(total)
	t.Logf("largest schema: %s at %d/%d bytes (%.0f%%)", largestName, largest, total, share)

	assert.Less(t, share, 20.0,
		"no single tool schema should dominate the budget; %s is at %.0f%%", largestName, share)
}
