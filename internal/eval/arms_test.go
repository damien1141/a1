package eval

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The harness proof: treatment runs follow the skill, control runs don't,
// and the lift math comes out exactly.
func TestRunArmsLift(t *testing.T) {
	cases := []SkillAdherenceCase{
		{
			ID:              "search-first",
			MatchMode:       MatchOrderedSubset,
			ExpectedActions: []ExpectedAction{{Tool: "search"}},
		},
	}
	runner := ScriptedRunner{Outcomes: map[string]map[Arm]RunResult{
		"search-first": {
			ArmTreatment: RunResult{Log: []ToolCall{{Tool: "search", Args: map[string]any{"query": "jwt"}}}},
			ArmControl:   RunResult{Log: []ToolCall{{Tool: "read"}}},
		},
	}}

	report, err := RunArms(context.Background(), cases, ArmConfig{RunsPerArm: 2}, runner)
	require.NoError(t, err)
	require.Len(t, report.Cases, 1)
	got := report.Cases[0]
	assert.InDelta(t, 1.0, got.TreatmentRate, 1e-9)
	assert.InDelta(t, 0.0, got.ControlRate, 1e-9)
	assert.InDelta(t, 1.0, got.Lift, 1e-9)
	assert.InDelta(t, 1.0, report.MeanLift, 1e-9)
	assert.Len(t, got.Treatment, 2)
	assert.Len(t, got.Control, 2)
}

func TestRunArmsNegativeLift(t *testing.T) {
	// The skill makes things worse: control complies, treatment doesn't.
	cases := []SkillAdherenceCase{{
		ID:              "anti-pattern",
		MatchMode:       MatchContainsAny,
		ExpectedActions: []ExpectedAction{{Tool: "search"}},
	}}
	runner := ScriptedRunner{Outcomes: map[string]map[Arm]RunResult{
		"anti-pattern": {
			ArmTreatment: RunResult{Log: []ToolCall{{Tool: "bash"}}},
			ArmControl:   RunResult{Log: []ToolCall{{Tool: "search"}}},
		},
	}}
	report, err := RunArms(context.Background(), cases, ArmConfig{RunsPerArm: 1}, runner)
	require.NoError(t, err)
	assert.InDelta(t, -1.0, report.Cases[0].Lift, 1e-9)
}

func TestRunArmsValidation(t *testing.T) {
	_, err := RunArms(context.Background(), nil, ArmConfig{RunsPerArm: 0}, ScriptedRunner{})
	assert.Error(t, err, "zero runs per arm is rejected")

	_, err = RunArms(context.Background(), []SkillAdherenceCase{{ID: "missing"}},
		ArmConfig{RunsPerArm: 1}, ScriptedRunner{})
	assert.Error(t, err, "a case without scripted logs is an error, not a silent zero")
}
