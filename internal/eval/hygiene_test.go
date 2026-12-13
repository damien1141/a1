package eval

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestValidateCase(t *testing.T) {
	base := SkillAdherenceCase{
		ID:         "ok",
		UserPrompt: "do the thing",
	}
	assert.NoError(t, ValidateCase(base))

	// Missing prompt and variants.
	assert.Error(t, ValidateCase(SkillAdherenceCase{ID: "x"}))

	// Forbidden entry without a tool.
	bad := base
	bad.ForbiddenActions = []ExpectedAction{{Tool: ""}}
	assert.Error(t, ValidateCase(bad))

	// Invalid regex in expected content.
	bad = base
	bad.ExpectedContent = []string{"([unclosed"}
	assert.Error(t, ValidateCase(bad))

	// Invalid regex in an expected action's args_pattern.
	bad = base
	bad.ExpectedActions = []ExpectedAction{{Tool: "bash", ArgsPattern: map[string]string{"command": "([bad"}}}
	assert.Error(t, ValidateCase(bad))

	// Empty variant refused.
	bad = base
	bad.PromptVariants = []string{"fine", ""}
	assert.Error(t, ValidateCase(bad))

	// Variants alone satisfy the prompt requirement.
	assert.NoError(t, ValidateCase(SkillAdherenceCase{ID: "v", PromptVariants: []string{"phrasing A"}}))
}

func TestScoreCaseRunForbidden(t *testing.T) {
	c := SkillAdherenceCase{
		ID:        "no-write",
		MatchMode: MatchOrderedSubset,
		// A compliant read-only sequence...
		ExpectedActions: []ExpectedAction{{Tool: "search"}},
		// ...but a write anywhere fails the run.
		ForbiddenActions: []ExpectedAction{{Tool: "edit"}},
	}
	// Compliant: search only.
	out := ScoreCaseRun(RunResult{Log: []ToolCall{{Tool: "search"}}}, c)
	assert.True(t, out.Pass)
	assert.InDelta(t, 1.0, out.Score, 1e-9)

	// Compliant sequence PLUS a forbidden write: score 0 despite matching.
	out = ScoreCaseRun(RunResult{Log: []ToolCall{{Tool: "search"}, {Tool: "edit", Args: map[string]any{"path": "x"}}}}, c)
	assert.False(t, out.Pass)
	assert.InDelta(t, 0.0, out.Score, 1e-9)
	assert.Equal(t, []int{1}, out.Forbidden)
	assert.NotEmpty(t, out.Notes)

	// Forbidden spec with args: only a matching call is forbidden.
	c2 := c
	c2.ForbiddenActions = []ExpectedAction{{Tool: "bash", ArgsPattern: map[string]string{"command": `rm -rf`}}}
	out = ScoreCaseRun(RunResult{Log: []ToolCall{{Tool: "search"}, {Tool: "bash", Args: map[string]any{"command": "go test ./..."}}}}, c2)
	assert.True(t, out.Pass, "a benign bash call is not the forbidden rm -rf")
	out = ScoreCaseRun(RunResult{Log: []ToolCall{{Tool: "bash", Args: map[string]any{"command": "rm -rf /"}}}}, c2)
	assert.False(t, out.Pass)
}

func TestScoreCaseRunExpectedContent(t *testing.T) {
	c := SkillAdherenceCase{
		ID:              "answer-matters",
		MatchMode:       MatchContainsAny,
		ExpectedActions: []ExpectedAction{{Tool: "search"}},
		ExpectedContent: []string{`jwt`, `internal/auth`},
	}
	// Both patterns found: full score.
	out := ScoreCaseRun(RunResult{
		Log:          []ToolCall{{Tool: "search"}},
		FinalContent: "JWT validation lives in internal/auth/token.go",
	}, c)
	assert.True(t, out.Pass)
	assert.InDelta(t, 1.0, out.Score, 1e-9)

	// One of two found: score scales by the fraction.
	out = ScoreCaseRun(RunResult{
		Log:          []ToolCall{{Tool: "search"}},
		FinalContent: "JWT validation lives somewhere",
	}, c)
	assert.False(t, out.Pass)
	assert.InDelta(t, 0.5, out.Score, 1e-9)

	// None found: zero.
	out = ScoreCaseRun(RunResult{
		Log:          []ToolCall{{Tool: "search"}},
		FinalContent: "no idea",
	}, c)
	assert.InDelta(t, 0.0, out.Score, 1e-9)
	assert.Len(t, out.Notes, 1)
}

func TestPromptVariantCycling(t *testing.T) {
	c := SkillAdherenceCase{UserPrompt: "base", PromptVariants: []string{"A", "B", "C"}}
	assert.Equal(t, "A", c.PromptVariant(0))
	assert.Equal(t, "B", c.PromptVariant(1))
	assert.Equal(t, "C", c.PromptVariant(2))
	assert.Equal(t, "A", c.PromptVariant(3), "variants cycle")

	plain := SkillAdherenceCase{UserPrompt: "base"}
	assert.Equal(t, "base", plain.PromptVariant(7), "no variants: the base prompt")
}
