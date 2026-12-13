package permission_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/damien1141/a1/internal/permission"
)

func TestAttenuateMode(t *testing.T) {
	// Restrictive parents propagate: the child can never be broader.
	assert.Equal(t, permission.ModeReadonly, permission.AttenuateMode(permission.ModeReadonly, permission.ModeInteractive))
	assert.Equal(t, permission.ModeReadonly, permission.AttenuateMode(permission.ModeReadonly, permission.ModeYolo))
	assert.Equal(t, permission.ModeHeadlessStrict, permission.AttenuateMode(permission.ModeHeadlessStrict, permission.ModeInteractive))
	// Permissive parents may spawn any role mode.
	assert.Equal(t, permission.ModeInteractive, permission.AttenuateMode(permission.ModeInteractive, permission.ModeInteractive))
	assert.Equal(t, permission.ModeAutopilot, permission.AttenuateMode(permission.ModeYolo, permission.ModeAutopilot))
	assert.Equal(t, permission.ModeReadonly, permission.AttenuateMode(permission.ModeInteractive, permission.ModeReadonly),
		"a broader parent may still spawn a restrictive role")
}

// TestForkAttenuatesSpawnMode: a worker-role child forked from a readonly
// parent is clamped to readonly — its file writes fold to Deny no matter
// what role was requested (Turnstone #7: child grants ⊆ parent grants).
func TestForkAttenuatesSpawnMode(t *testing.T) {
	ws := t.TempDir()
	parent, err := permission.NewGate(permission.ChildPolicy(permission.ModeReadonly), ws)
	require.NoError(t, err)
	child := permission.ForkChildGate(parent, permission.ModeInteractive) // broader role requested
	assert.Equal(t, permission.ModeReadonly, child.Policy.Mode, "readonly parent must propagate")

	ctx := context.Background()
	dec, reason := child.Check(ctx, permission.Request{
		Action: permission.ActionWrite, Tool: "write",
		Paths: []string{ws + "/out.txt"},
	})
	assert.NotEqual(t, permission.Allow, dec, "the clamped child must not write: %s", reason)

	// An interactive parent keeps the requested role mode.
	iparent, err := permission.NewGate(permission.DefaultPolicy(), ws)
	require.NoError(t, err)
	ichild := permission.ForkChildGate(iparent, permission.ModeReadonly)
	assert.Equal(t, permission.ModeReadonly, ichild.Policy.Mode,
		"a broader parent may still spawn a restrictive role")
}
