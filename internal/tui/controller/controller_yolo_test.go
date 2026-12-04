package controller

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/damien1141/a1/internal/permission"
	"github.com/damien1141/a1/internal/project"
)

func newYoloTestController(t *testing.T) *EngineController {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("A1_MODEL", "test-model")
	t.Setenv("A1_API_KEY", "test-key")
	t.Setenv("A1_BASE_URL", "http://127.0.0.1:9")

	cwd := t.TempDir()
	proj, err := project.Discover(cwd)
	require.NoError(t, err)
	require.NoError(t, proj.LoadConfig())

	ctrl, err := NewController(NewBus(nil), proj, cwd)
	require.NoError(t, err)
	require.NotNil(t, ctrl)
	return ctrl
}

// TestSetPermissionMode_YoloReachesEngineGate is the reported bug: a TUI that
// did NOT preload --yolo switches to yolo at runtime and unlimited tool calls
// must then apply. The engine decides that with
// toolBudgetUnlimited → permission.Unrestricted(engine.gate), and
// SetPermissionMode is the only path that rebinds that gate — so the assertion
// is on the live gate, not on the mode label.
//
// The settings path clears the session allow-all override before switching
// (settings.go setPermissions), so this pins the harder shape: a StaticGate with
// Mode=yolo behind a DISARMED SessionAllowGate.
func TestSetPermissionMode_YoloReachesEngineGate(t *testing.T) {
	ctrl := newYoloTestController(t)

	// Boot state: a TUI without --yolo — interactive, override cleared.
	ctrl.SetAllowAll(false)
	ctrl.SetPermissionMode(permission.ModeInteractive)
	require.False(t, permission.Unrestricted(ctrl.gate),
		"interactive must keep the per-turn tool-call cap")

	// The runtime switch under test.
	ctrl.SetPermissionMode(permission.ModeYolo)

	assert.Equal(t, permission.ModeYolo, ctrl.PermissionMode())
	assert.True(t, permission.Unrestricted(ctrl.gate),
		"the live gate must read as unrestricted after switching to yolo")
}

// TestSetPermissionMode_BackToInteractiveRearms is the other half: leaving yolo
// must restore the cap, or the fix would be "once yolo, always unlimited".
func TestSetPermissionMode_BackToInteractiveRearms(t *testing.T) {
	ctrl := newYoloTestController(t)
	ctrl.SetAllowAll(false)

	ctrl.SetPermissionMode(permission.ModeYolo)
	require.True(t, permission.Unrestricted(ctrl.gate))

	ctrl.SetPermissionMode(permission.ModeInteractive)
	assert.False(t, permission.Unrestricted(ctrl.gate),
		"switching out of yolo must re-arm the per-turn tool-call cap")
}

// TestMaxToolCalls_PaletteSeesUnlimitedInYolo is the surface half: the palette
// reads Controller.MaxToolCalls(), which must report 0 (unlimited) while yolo
// is live — even though the user's stored budget is some N. Otherwise the
// settings menu shows a cap the engine is not enforcing.
func TestMaxToolCalls_PaletteSeesUnlimitedInYolo(t *testing.T) {
	ctrl := newYoloTestController(t)
	ctrl.SetAllowAll(false)

	// A concrete stored budget the user picked before switching.
	require.NoError(t, ctrl.SetMaxToolCalls(7))
	require.Equal(t, 7, ctrl.MaxToolCalls(), "interactive reports the stored cap")

	ctrl.SetPermissionMode(permission.ModeYolo)
	assert.Equal(t, 0, ctrl.MaxToolCalls(),
		"yolo must report unlimited to the palette regardless of the stored cap")

	// The stored choice survives: leaving yolo re-arms exactly it.
	ctrl.SetPermissionMode(permission.ModeInteractive)
	assert.Equal(t, 7, ctrl.MaxToolCalls(),
		"the stored budget must survive the yolo switch untouched")
}