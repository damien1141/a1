package permission

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

// The escalation floor: below jev.FloorEscalate the decision model is not
// trusted enough to act on, so the session LLM decides instead — and only
// an unset, failed, or still-hedged escalation falls through to the policy
// default. These tests pin each leg of that ladder.

type fixedRiskClassifier struct {
	v   BashRiskVerdict
	err error
}

func (f fixedRiskClassifier) AskRisk(ctx context.Context, command string) (BashRiskVerdict, error) {
	return f.v, f.err
}

type countingEscalator struct {
	v     BashRiskVerdict
	err   error
	calls int
}

func (c *countingEscalator) AskRisk(ctx context.Context, command string) (BashRiskVerdict, error) {
	c.calls++
	return c.v, c.err
}

// escalationCmd matches neither list and is not read-only: it reaches the
// risk zone intact.
const escalationCmd = "weird-tool --flag"

func TestRiskEscalationBelowFloor(t *testing.T) {
	g, err := NewGate(DefaultPolicy(), t.TempDir())
	require.NoError(t, err)
	g.riskClassifier = fixedRiskClassifier{v: BashRiskVerdict{
		Destructive: true, Irreversible: true, Confidence: 0.45, Reason: "hedged",
	}}
	esc := &countingEscalator{v: BashRiskVerdict{
		Destructive: true, Irreversible: true, Confidence: 1.0, Reason: "deletes the branch ref",
	}}
	g.SetRiskEscalator(esc)

	dec, reason := g.checkBash(t.Context(), Request{Action: ActionBash, Tool: "bash", Command: escalationCmd})
	require.Equal(t, Ask, dec)
	require.Equal(t, 1, esc.calls, "a below-floor verdict must escalate")
	require.Contains(t, reason, "session LLM", "the reason must name who decided")
	require.Contains(t, reason, "deletes the branch ref")
	// The decision survives the full path too; the full Check recomposes
	// Ask reasons through the trajectory layer, so the annotation is only
	// asserted on the direct path (same pattern as risk_test.go).
	decFull, _ := g.Check(t.Context(), Request{Action: ActionBash, Tool: "bash", Command: escalationCmd})
	require.Equal(t, Ask, decFull)
}

func TestRiskEscalationMissFallsToDefault(t *testing.T) {
	g, err := NewGate(DefaultPolicy(), t.TempDir())
	require.NoError(t, err)
	g.riskClassifier = fixedRiskClassifier{v: BashRiskVerdict{
		Destructive: true, Irreversible: true, Confidence: 0.45,
	}}
	esc := &countingEscalator{err: errors.New("provider down")}
	g.SetRiskEscalator(esc)

	dec, reason := g.Check(t.Context(), Request{Action: ActionBash, Tool: "bash", Command: escalationCmd})
	require.Equal(t, Ask, dec, "a missed escalation leaves the default standing")
	require.Equal(t, 1, esc.calls)
	require.NotContains(t, reason, "session LLM")
}

func TestRiskAboveEscalationFloorActs(t *testing.T) {
	// 0.65 confidence: between the old 0.70 floor and FloorEscalate. It acts
	// on the decision model WITHOUT escalating — the escalation band is only
	// below the floor.
	g, err := NewGate(DefaultPolicy(), t.TempDir())
	require.NoError(t, err)
	g.riskClassifier = fixedRiskClassifier{v: BashRiskVerdict{
		Destructive: true, Irreversible: true, Confidence: 0.65, Reason: "clear",
	}}
	esc := &countingEscalator{v: BashRiskVerdict{Destructive: false}}
	g.SetRiskEscalator(esc)

	dec, reason := g.checkBash(t.Context(), Request{Action: ActionBash, Tool: "bash", Command: escalationCmd})
	require.Equal(t, Ask, dec)
	require.Equal(t, 0, esc.calls, "above-floor verdicts must not escalate")
	require.Contains(t, reason, "risk model")
}

func TestRiskEscalationAutopilotDenies(t *testing.T) {
	p := DefaultPolicy()
	p.Mode = ModeAutopilot
	g, err := NewGate(p, t.TempDir())
	require.NoError(t, err)
	g.riskClassifier = fixedRiskClassifier{v: BashRiskVerdict{
		Destructive: true, Irreversible: true, Confidence: 0.45,
	}}
	esc := &countingEscalator{v: BashRiskVerdict{
		Destructive: true, Irreversible: true, Confidence: 1.0, Reason: "wipes the index",
	}}
	g.SetRiskEscalator(esc)

	dec, reason := g.Check(t.Context(), Request{Action: ActionBash, Tool: "bash", Command: escalationCmd})
	require.Equal(t, Deny, dec, "an escalated blocking verdict denies in autonomous modes")
	require.Contains(t, reason, "session LLM")
}

func TestRiskBelowFloorWithoutEscalator(t *testing.T) {
	// No escalator wired: the old behavior stands — a below-floor verdict is
	// a miss, the policy default decides.
	g, err := NewGate(DefaultPolicy(), t.TempDir())
	require.NoError(t, err)
	g.riskClassifier = fixedRiskClassifier{v: BashRiskVerdict{
		Destructive: true, Irreversible: true, Confidence: 0.45,
	}}

	dec, reason := g.Check(t.Context(), Request{Action: ActionBash, Tool: "bash", Command: escalationCmd})
	require.Equal(t, Ask, dec)
	require.NotContains(t, reason, "session LLM")
}

func TestRiskEscalationSafeVerdictAllows(t *testing.T) {
	// The escalator says safe: no opinion, the command proceeds as the
	// policy would have… except the ambiguity zone had nothing else to say,
	// so this lands on the default. The escalation only blocks when it
	// confirms a mutation.
	g, err := NewGate(DefaultPolicy(), t.TempDir())
	require.NoError(t, err)
	g.riskClassifier = fixedRiskClassifier{v: BashRiskVerdict{
		Destructive: true, Irreversible: true, Confidence: 0.45,
	}}
	esc := &countingEscalator{v: BashRiskVerdict{
		Destructive: false, Irreversible: false, Confidence: 1.0, Reason: "read-only listing",
	}}
	g.SetRiskEscalator(esc)

	dec, _ := g.Check(t.Context(), Request{Action: ActionBash, Tool: "bash", Command: escalationCmd})
	require.Equal(t, Ask, dec, "a safe escalation is a miss; the default stands")
	require.Equal(t, 1, esc.calls)
}
