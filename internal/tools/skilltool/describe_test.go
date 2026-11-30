package skilltool

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/damien1141/a1/internal/tools/tooldef"
)

// TestDescribeSkill_ManyNames_OneCall_Positive: describe_skill takes an
// UNCAPPED list, so a model weighing several candidates spends one round trip
// instead of one per candidate.
func TestDescribeSkill_ManyNames_OneCall_Positive(t *testing.T) {
	dir := t.TempDir()
	writeSkill(t, dir, "alpha", "go, golang")
	writeSkill(t, dir, "beta", "rust")
	writeSkill(t, dir, "gamma", "python")

	res, err := DescribeSkillTool(dir).Run(t.Context(),
		json.RawMessage(`{"names":["alpha","beta","gamma"]}`))
	require.NoError(t, err)

	assert.Contains(t, res.Content, "## alpha")
	assert.Contains(t, res.Content, "go, golang")
	assert.Contains(t, res.Content, "## beta")
	assert.Contains(t, res.Content, "## gamma")
	assert.Equal(t, "3 skills", res.Summary)
	// No body: that is activate_skill's job, and a body here would defeat the
	// whole point of having three tools. The fixture body is literally "body".
	assert.NotContains(t, res.Content, "\nbody", "describe must not load SKILL.md bodies")
}

// TestDescribeSkill_PartialMissKeepsTheHits_Negative: one bad name must not
// discard the good ones — a model that got 2 of 3 right should not re-ask.
func TestDescribeSkill_PartialMissKeepsTheHits_Negative(t *testing.T) {
	dir := t.TempDir()
	writeSkill(t, dir, "alpha", "go")

	res, err := DescribeSkillTool(dir).Run(t.Context(),
		json.RawMessage(`{"names":["alpha","nope"]}`))
	require.NoError(t, err)

	assert.Contains(t, res.Content, "## alpha", "the good name still renders")
	assert.Contains(t, res.Content, "! ", "the miss is reported inline")
	assert.Contains(t, res.Content, "nope")
}

// TestDescribeSkill_NearMissSuggests_Differential: a wrong guess returns the
// alternatives, so a near-miss costs one more call rather than a dead end.
func TestDescribeSkill_NearMissSuggests_Differential(t *testing.T) {
	dir := t.TempDir()
	writeSkill(t, dir, "golang-pro", "go")

	res, err := DescribeSkillTool(dir).Run(t.Context(), json.RawMessage(`{"names":["go"]}`))
	require.NoError(t, err)
	assert.Contains(t, res.Content, "golang-pro", "substring match is offered as a suggestion")
}

// TestActivateSkill_ReturnsBody_Positive: activation returns the full SKILL.md,
// which is what `read` on the path used to do.
func TestActivateSkill_ReturnsBody_Positive(t *testing.T) {
	dir := t.TempDir()
	writeSkill(t, dir, "alpha", "go")

	res, err := ActivateSkillTool(dir).Run(t.Context(), json.RawMessage(`{"name":"alpha"}`))
	require.NoError(t, err)
	assert.Contains(t, res.Content, "## alpha")
	assert.Contains(t, res.Content, "body", "the body is what activation is for")
	assert.Equal(t, "alpha", res.Summary)
}

// TestActivateSkill_UnknownNameErrors_Negative: activation of a nonexistent
// skill is an error the model can act on, not an empty success.
func TestActivateSkill_UnknownNameErrors_Negative(t *testing.T) {
	dir := t.TempDir()
	writeSkill(t, dir, "alpha", "go")

	_, err := ActivateSkillTool(dir).Run(t.Context(), json.RawMessage(`{"name":"nope"}`))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "list_skills", "the error names the way forward")
}

// TestSkillTools_NoSkillDir_NoError_Negative: an unconfigured skill directory is
// a plain answer, never an error — the tools stay registered either way.
func TestSkillTools_NoSkillDir_NoError_Negative(t *testing.T) {
	cases := []struct {
		name  string
		tool  tooldef.Tool
		input string
	}{
		{"list", ListSkillsTool(""), `{}`},
		{"describe", DescribeSkillTool(""), `{"names":["x"]}`},
		{"activate", ActivateSkillTool(""), `{"name":"x"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, err := tc.tool.Run(t.Context(), json.RawMessage(tc.input))
			require.NoError(t, err)
			assert.Contains(t, res.Content, "No skill directory configured")
		})
	}
}
