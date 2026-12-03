package prompt

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestPromptNamesMultiEditAndDiagnostics_Positive pins the discovery path for the
// two tools added alongside it.
//
// A tool the model has never been told about is a schema it will not reach for:
// `multi_edit` and `diagnostics` both shipped, both work, and both went unused
// until the system prompt said when to prefer them over N `edit` calls / a failing
// test. The `# Change` section is where that guidance lives, so this asserts the
// guidance survives edits to the template.
func TestPromptNamesMultiEditAndDiagnostics_Positive(t *testing.T) {
	p := Build("", false, 0, nil)

	assert.Contains(t, p, "multi_edit",
		"the prompt must name multi_edit, or the model will keep chaining edit calls")
	assert.Contains(t, p, "diagnostics",
		"the prompt must name diagnostics, or the model will keep learning from failing tests")

	// The reason to prefer it, not just the name: atomicity.
	lower := strings.ToLower(p)
	assert.Contains(t, lower, "validates every edit first",
		"say WHY multi_edit beats N edits — otherwise it reads as a synonym")
}

// TestPromptKeepsEditGuidance_Positive: the pre-existing edit guidance must
// survive additions around it.
func TestPromptKeepsEditGuidance_Positive(t *testing.T) {
	p := Build("", false, 0, nil)
	assert.Contains(t, p, "old_str")
	assert.Contains(t, p, "`write` creates or overwrites a file")
}
