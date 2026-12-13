package permission

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

// The classifier's gate-level contract: read-only commands skip the prompt
// (and the JEV round trip) entirely; everything else decides exactly as it
// did before the classifier existed.

// recordingRiskClassifier counts calls and refuses to answer, so a test can
// prove the fast path never reaches the ambiguity zone.
type recordingRiskClassifier struct{ calls int }

func (r *recordingRiskClassifier) AskRisk(ctx context.Context, command string) (BashRiskVerdict, error) {
	r.calls++
	return BashRiskVerdict{}, errors.New("recording classifier: should not be called")
}

func TestReadGuardAllowsUnlistedReadOnlyCommands(t *testing.T) {
	withSandboxSupport(t, false)
	p := DefaultPolicy() // BashDefault: Ask
	p.BashRiskGuard = true
	g, err := NewGate(p, t.TempDir())
	require.NoError(t, err)
	clf := &recordingRiskClassifier{}
	g.riskClassifier = clf

	ctx := t.Context()
	for _, cmd := range []string{
		"grep -r TODO internal/",         // not in the allow list, read-only
		"du -sh ~/.a1",                   // not in the allow list, read-only
		"grep -r TODO internal/ | wc -l", // chain: grep unlisted, wc listed
		"find . -name '*.go' | head -3",  // chain of read-only segments
		"systemctl status a1",            // not in the allow list, read-only
	} {
		dec, why := g.Check(ctx, Request{Action: ActionBash, Tool: "bash", Command: cmd})
		require.Equal(t, Allow, dec, "%s must not prompt", cmd)
		require.Contains(t, why, "semantic classifier", "%s: the note must say why", cmd)
	}
	require.Equal(t, 0, clf.calls, "read-only commands must never reach the risk classifier")
}

func TestReadGuardLeavesAmbiguousCommandsAlone(t *testing.T) {
	withSandboxSupport(t, false)
	p := DefaultPolicy() // BashDefault: Ask
	p.BashRiskGuard = true
	g, err := NewGate(p, t.TempDir())
	require.NoError(t, err)
	clf := &recordingRiskClassifier{}
	g.riskClassifier = clf

	ctx := t.Context()
	// Not read-only: the classifier must stay out and the ambiguity zone
	// must behave exactly as before.
	dec, _ := g.Check(ctx, Request{Action: ActionBash, Tool: "bash", Command: "weird-tool --flag"})
	require.Equal(t, Ask, dec)
	require.Equal(t, 1, clf.calls, "ambiguous commands still reach the risk classifier")

	dec, _ = g.Check(ctx, Request{Action: ActionBash, Tool: "bash", Command: "git push"})
	require.Equal(t, Ask, dec, "git push is a mutation, not read-only")
}

func TestReadGuardNeverOverridesDeny(t *testing.T) {
	withSandboxSupport(t, false)
	g, err := NewGate(DefaultPolicy(), t.TempDir())
	require.NoError(t, err)

	ctx := t.Context()
	// Deny list fires before the classifier: even a read-only-looking
	// command matching a deny pattern stays denied.
	dec, _ := g.Check(ctx, Request{Action: ActionBash, Tool: "bash", Command: "sudo ls"})
	require.Equal(t, Deny, dec)
	dec, _ = g.Check(ctx, Request{Action: ActionBash, Tool: "bash", Command: "cat x | sudo tee y"})
	require.Equal(t, Deny, dec)
}

func TestReadGuardRespectsBashDefaultDeny(t *testing.T) {
	withSandboxSupport(t, false)
	p := DefaultPolicy()
	p.BashDefault = Deny // the operator said no
	g, err := NewGate(p, t.TempDir())
	require.NoError(t, err)

	dec, _ := g.Check(t.Context(), Request{Action: ActionBash, Tool: "bash", Command: "grep -r TODO ."})
	require.Equal(t, Deny, dec, "a stated BashDefault=Deny wins over the classifier")
}

func TestReadGuardAllowsInAutonomousModes(t *testing.T) {
	// The unattended modes benefit most: no human to ask, but safe commands
	// should still make progress.
	for _, mode := range []Mode{ModeAutopilot, ModeHeadlessStrict} {
		t.Run(string(mode), func(t *testing.T) {
			withSandboxSupport(t, false)
			p := DefaultPolicy()
			p.Mode = mode
			g, err := NewGate(p, t.TempDir())
			require.NoError(t, err)
			dec, _ := g.Check(t.Context(), Request{Action: ActionBash, Tool: "bash", Command: "grep -r TODO ."})
			require.Equal(t, Allow, dec, "read-only commands proceed unattended")
		})
	}
}

func TestReadGuardReadonlyModeStillAllows(t *testing.T) {
	withSandboxSupport(t, false)
	p := DefaultPolicy()
	p.Mode = ModeReadonly
	g, err := NewGate(p, t.TempDir())
	require.NoError(t, err)
	dec, _ := g.Check(t.Context(), Request{Action: ActionBash, Tool: "bash", Command: "grep -r TODO ."})
	require.Equal(t, Allow, dec, "read-only commands in a readonly session")
	// Mutations still fold to Deny in readonly mode.
	dec, _ = g.Check(t.Context(), Request{Action: ActionBash, Tool: "bash", Command: "weird-tool --flag"})
	require.NotEqual(t, Allow, dec)
}

// The allowlist tightening: git diff/log/show/branch left the prefix regex
// (it matched "git branch -D x" and "git log --output=f"), and the semantic
// classifier judges them instead. These tests pin both halves: the mutating
// shapes are no longer allowed, the read-only shapes still are.
func TestGitAllowlistTightening(t *testing.T) {
	withSandboxSupport(t, false)
	g, err := NewGate(DefaultPolicy(), t.TempDir())
	require.NoError(t, err)
	ctx := t.Context()

	for _, cmd := range []string{
		"git branch -D feature",
		"git branch -d feature",
		"git branch newbranch",
		"git branch -m old new",
		"git diff --output=/tmp/x",
		"git log --output=/tmp/x",
		"git show --output=/tmp/x",
	} {
		dec, _ := g.Check(ctx, Request{Action: ActionBash, Tool: "bash", Command: cmd})
		require.NotEqual(t, Allow, dec, "%s must not slip through the prefix allowlist", cmd)
	}

	for _, cmd := range []string{
		"git status", "git branch", "git branch -a", "git branch -vv",
		"git diff", "git diff HEAD~1 --stat", "git log --oneline -5", "git show",
	} {
		dec, _ := g.Check(ctx, Request{Action: ActionBash, Tool: "bash", Command: cmd})
		require.Equal(t, Allow, dec, "%s must still be allowed (classifier path)", cmd)
	}

	// A mutating segment still drags the chain down.
	dec, _ := g.Check(ctx, Request{Action: ActionBash, Tool: "bash", Command: "git status && git branch -D x"})
	require.NotEqual(t, Allow, dec, "chain with a mutating branch op")

	// Edge documented: BashDefault=Deny operators no longer get diff/log/
	// show/branch from the prefix regex; the classifier respects the stated
	// default. They re-add an entry to BashAllow if they want it back.
	p := DefaultPolicy()
	p.BashDefault = Deny
	g2, err := NewGate(p, t.TempDir())
	require.NoError(t, err)
	dec, _ = g2.Check(ctx, Request{Action: ActionBash, Tool: "bash", Command: "git diff"})
	require.Equal(t, Deny, dec, "BashDefault=Deny folds the classifier away")
}
