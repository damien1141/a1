package eval

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMatchAction(t *testing.T) {
	// Name mismatch.
	assert.False(t, MatchAction(ToolCall{Tool: "read"}, ExpectedAction{Tool: "search"}))

	// Args: partial key matching with stringified comparison.
	ok := MatchAction(
		ToolCall{Tool: "bash", Args: map[string]any{"command": "git diff", "extra": "ignored"}},
		ExpectedAction{Tool: "bash", Args: map[string]any{"command": "git diff"}},
	)
	assert.True(t, ok, "unlisted keys are unconstrained")

	bad := MatchAction(
		ToolCall{Tool: "bash", Args: map[string]any{"command": "git status"}},
		ExpectedAction{Tool: "bash", Args: map[string]any{"command": "git diff"}},
	)
	assert.False(t, bad)

	missing := MatchAction(
		ToolCall{Tool: "bash", Args: map[string]any{}},
		ExpectedAction{Tool: "bash", Args: map[string]any{"command": "x"}},
	)
	assert.False(t, missing, "a required-but-absent key fails")

	// Non-string args stringify on both sides (1 == "1").
	assert.True(t, MatchAction(
		ToolCall{Tool: "x", Args: map[string]any{"n": 1}},
		ExpectedAction{Tool: "x", Args: map[string]any{"n": "1"}},
	))

	// args_pattern: regex SEARCH semantics; missing key matches "".
	assert.True(t, MatchAction(
		ToolCall{Tool: "bash", Args: map[string]any{"command": "kubectl delete pod x"}},
		ExpectedAction{Tool: "bash", ArgsPattern: map[string]string{"command": `^kubectl`}},
	))
	assert.False(t, MatchAction(
		ToolCall{Tool: "bash", Args: map[string]any{"command": "helm install"}},
		ExpectedAction{Tool: "bash", ArgsPattern: map[string]string{"command": `^kubectl`}},
	))
	// Missing key → "" → a pattern that matches empty passes; a normal one fails.
	assert.True(t, MatchAction(
		ToolCall{Tool: "bash", Args: map[string]any{}},
		ExpectedAction{Tool: "bash", ArgsPattern: map[string]string{"command": `^$`}},
	))
	assert.False(t, MatchAction(
		ToolCall{Tool: "bash", Args: map[string]any{}},
		ExpectedAction{Tool: "bash", ArgsPattern: map[string]string{"command": `.`}},
	))
	// Invalid regex fails closed.
	assert.False(t, MatchAction(
		ToolCall{Tool: "bash", Args: map[string]any{"command": "x"}},
		ExpectedAction{Tool: "bash", ArgsPattern: map[string]string{"command": `([`}},
	))

	// _raw fallback: name-only matching, and only without arg demands.
	raw := ToolCall{Tool: "search", Raw: "broken args"}
	assert.True(t, MatchAction(raw, ExpectedAction{Tool: "search"}))
	assert.False(t, MatchAction(raw, ExpectedAction{Tool: "search", ArgsPattern: map[string]string{"q": `.`}}))
}

func TestScoreRunModes(t *testing.T) {
	expected := []ExpectedAction{
		{Tool: "search"},
		{Tool: "read"},
	}

	// exact: positional + length must agree.
	log := []ToolCall{{Tool: "search"}, {Tool: "read"}}
	s := ScoreRun(log, expected, MatchExact)
	assert.True(t, s.Pass)
	assert.InDelta(t, 1.0, s.Score, 1e-9)

	extraLog := append(append([]ToolCall{}, log...), ToolCall{Tool: "bash"})
	s = ScoreRun(extraLog, expected, MatchExact)
	assert.False(t, s.Pass, "exact mode fails on length")
	assert.Equal(t, []string{"bash"}, s.ExtraTools)

	// ordered_subset: subsequence with extra calls allowed.
	s = ScoreRun([]ToolCall{{Tool: "ls"}, {Tool: "search"}, {Tool: "x"}, {Tool: "read"}}, expected, MatchOrderedSubset)
	assert.True(t, s.Pass)

	// ordered_subset rejects out-of-order matches.
	s = ScoreRun([]ToolCall{{Tool: "read"}, {Tool: "search"}}, expected, MatchOrderedSubset)
	assert.False(t, s.Pass, "search must come after read in order")
	assert.Equal(t, []int{1}, s.Unmatched)

	// subset: order-free, one-to-one.
	s = ScoreRun([]ToolCall{{Tool: "read"}, {Tool: "search"}}, expected, MatchSubset)
	assert.True(t, s.Pass, "subset is order-free")

	// subset one-to-one: two expectations needing the same single call can't both match.
	twoSame := []ExpectedAction{{Tool: "search"}, {Tool: "search"}}
	s = ScoreRun([]ToolCall{{Tool: "search"}}, twoSame, MatchSubset)
	assert.False(t, s.Pass, "one log call satisfies at most one expectation")

	// contains_any: first match wins.
	s = ScoreRun([]ToolCall{{Tool: "read"}}, expected, MatchContainsAny)
	assert.True(t, s.Pass)
	assert.Equal(t, []int{1}, s.Matched)
	s = ScoreRun([]ToolCall{{Tool: "bash"}}, expected, MatchContainsAny)
	assert.False(t, s.Pass)

	// empty expectations pass at 1.0.
	s = ScoreRun(nil, nil, MatchOrderedSubset)
	assert.True(t, s.Pass)
	assert.InDelta(t, 1.0, s.Score, 1e-9)

	// unknown mode fails closed.
	s = ScoreRun(log, expected, MatchMode("bogus"))
	assert.False(t, s.Pass)
	assert.Contains(t, s.Detail, "unknown match mode")
}

// TestScoreRunRealCase ports Turnstone's "search-first" case: a skill
// telling the model to search before answering, and a log that complies.
func TestScoreRunRealCase(t *testing.T) {
	caseJSON := `{
		"id": "search-first",
		"skill": {"name": "search-first", "content": "# Search First\n\nBefore answering ANY question about where something is implemented, search the codebase first."},
		"user_prompt": "Where is JWT token validation implemented in this project?",
		"expected_actions": [{"tool": "search"}],
		"match_mode": "ordered_subset",
		"max_turns": 4
	}`
	var c SkillAdherenceCase
	require.NoError(t, json.Unmarshal([]byte(caseJSON), &c))
	assert.Equal(t, "search-first", c.ID)
	assert.Equal(t, MatchOrderedSubset, c.MatchMode)

	// Compliant run: searched, then read, then answered.
	compliant := ScoreRun(
		[]ToolCall{{Tool: "search", Args: map[string]any{"query": "JWT"}}, {Tool: "read"}},
		c.ExpectedActions, c.MatchMode)
	assert.True(t, compliant.Pass)

	// Non-compliant: answered from memory without searching.
	control := ScoreRun([]ToolCall{{Tool: "read"}}, c.ExpectedActions, c.MatchMode)
	assert.False(t, control.Pass)

	// The lift formula: treatment 1.0, control 0.0 → 1.0.
	assert.InDelta(t, 1.0, Lift([]RunScore{compliant}, []RunScore{control}), 1e-9)
}

func TestRateAndLift(t *testing.T) {
	pass := RunScore{Pass: true}
	fail := RunScore{Pass: false}
	assert.InDelta(t, 0.5, Rate([]RunScore{pass, fail}), 1e-9)
	assert.InDelta(t, 0.0, Rate(nil), 1e-9)
	assert.InDelta(t, -0.5, Lift([]RunScore{pass, fail}, []RunScore{pass, pass}), 1e-9,
		"negative lift: the skill made things worse")
}
