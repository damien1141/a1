package permission

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCallHashDeterministic(t *testing.T) {
	req := Request{
		Action: ActionWrite,
		Tool:   "write",
		Paths:  []string{"/tmp/b", "/tmp/a"},
		InputLabels: []Label{
			{Trust: User, ReaderSet: []string{"user"}},
		},
	}
	h1 := CallHash(req)
	h2 := CallHash(req)
	assert.Equal(t, h1, h2, "call hash must be deterministic")
	assert.NotEmpty(t, h1)
}

func TestCallHashDistinguishesArgs(t *testing.T) {
	r1 := Request{Tool: "bash", Command: "ls"}
	r2 := Request{Tool: "bash", Command: "rm -rf /"}
	assert.NotEqual(t, CallHash(r1), CallHash(r2), "different commands must produce different hashes")
}

func TestAuthorityFuncAdaptsFunction(t *testing.T) {
	f := AuthorityFunc(func(ctx context.Context, callHash string, req Request) (Decision, string) {
		return Allow, "authorized:" + callHash
	})
	dec, reason := f.Authorize(nil, "abc123", Request{})
	assert.Equal(t, Allow, dec)
	assert.Contains(t, reason, "abc123")
}

func TestRulingLogAppendAndFilter(t *testing.T) {
	log := NewRulingLog()
	log.Append(Ruling{CallHash: "h1", GapsCovered: []string{"narrowing"}, Decision: Allow})
	log.Append(Ruling{CallHash: "h2", GapsCovered: []string{"trust_floor"}, Decision: Deny})

	assert.Equal(t, 2, log.Len())
	assert.True(t, log.CoveredFor("h1", "narrowing"))
	assert.False(t, log.CoveredFor("h1", "trust_floor"))
	assert.False(t, log.CoveredFor("h3", "narrowing"))
}

func TestConsultAuthorityLogsRuling(t *testing.T) {
	g, err := NewGate(DefaultPolicy(), t.TempDir())
	require.NoError(t, err)

	g.Policy.RequiresAuthority = true
	g.Policy.Authority = AuthorityFunc(func(ctx context.Context, callHash string, req Request) (Decision, string) {
		return Allow, "ok:" + callHash
	})

	// An ambiguous command (not read-only, not listed): Check must fold it to
	// Ask so the authority flow below has something to rule on.
	req := Request{Tool: "bash", Action: ActionBash, Command: "weird-tool --flag"}
	dec, reason := g.Check(t.Context(), req)
	assert.Equal(t, Ask, dec)

	// A ruling must name the gap it covers; an unbounded override is not a
	// ruling the mandate model permits.
	dec, _ = g.ConsultAuthority(t.Context(), dec, reason, req, nil)
	assert.Equal(t, Ask, dec, "a ruling with no target gap changes nothing")
	assert.Zero(t, g.Trajectory().Rulings.Len(), "unscoped ruling is not logged")

	dec, _ = g.ConsultAuthority(t.Context(), Ask, reason, req, []string{"narrowing"})
	assert.Equal(t, Allow, dec)

	traj := g.Trajectory()
	assert.Equal(t, 1, traj.Rulings.Len())
	assert.Equal(t, Allow, traj.Rulings.All()[0].Decision)
	assert.Equal(t, []string{"narrowing"}, traj.Rulings.All()[0].GapsCovered,
		"the ruling records the concrete gap it covers")
	assert.True(t, traj.Rulings.CoveredFor(CallHash(req), "narrowing"),
		"the log can match the ruling back to the call")
}

func TestCheckSurfacesRecoveryPaths(t *testing.T) {
	p := DefaultPolicy()
	p.BashAllow = nil
	g, err := NewGate(p, t.TempDir())
	require.NoError(t, err)

	g.contracts.Register("failing_tool", Contract{
		Tool:         "failing_tool",
		Contribution: Label{Trust: User},
		Requires: []Precondition{
			{Kind: PreconditionPrior, Token: "missing_effect"},
		},
	})

	dec, reason := g.Check(t.Context(), Request{Tool: "failing_tool", Action: ActionBash, Command: "whoami"})
	assert.Equal(t, Ask, dec)
	assert.Contains(t, reason, "recovery:")
}
