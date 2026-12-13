package agent

import (
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/damien1141/a1/internal/llm"
	"github.com/damien1141/a1/internal/permission"
)

// TestSwitchBudget_YoloModeSwitchUnlimited is the reported bug: a TUI that
// booted WITHOUT --yolo switches to yolo at runtime. The gate the controller
// hands the engine after that switch is
// SessionAllowGate{StaticGate{Mode: yolo}, override possibly disarmed} — not
// the bare AllowAll / armed-override / policy-flag shapes the budget tests in
// toolbudget_test.go pin. The loop must run every call.
func TestSwitchBudget_YoloModeSwitchUnlimited(t *testing.T) {
	for _, tc := range []struct {
		name  string
		armed bool
	}{
		{"settings path (allow-all cleared)", false},
		{"shift-tab path (allow-all kept)", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server, _ := fakeToolSequenceServer(5)
			defer server.Close()

			inner, err := permission.NewGateAt(
				permission.Policy{Mode: permission.ModeYolo}, t.TempDir())
			require.NoError(t, err)
			var enabled atomic.Bool
			enabled.Store(tc.armed)
			gate := &permission.SessionAllowGate{Inner: inner, Enabled: &enabled}

			var runs atomic.Int32
			engine := newBudgetTestEngine(t, server.URL, &runs, 2, gate)

			require.NoError(t, runTurn(t, engine))
			require.Equal(t, int32(5), runs.Load(),
				"a runtime switch to yolo must lift the tool-call budget")

			// And no budget note: the turn ended on its own, not on a cap.
			msgs := engine.session.BuildContext()
			require.NotEmpty(t, msgs)
			require.NotContains(t, msgs[len(msgs)-1].Content, "tool call budget")
		})
	}
}

// TestSwitchBudget_InteractiveEnforced is the control: a NON-yolo gate wrapped
// the same way still enforces the cap, so the case above proves the MODE lifted
// it rather than the budget machinery being dead. plainAllowGate is used inside
// the wrapper because a real interactive StaticGate folds an unknown action's
// Ask to Deny in a headless test, and the count tool would never run at all —
// that gate behaviour is not what this test is about.
func TestSwitchBudget_InteractiveEnforced(t *testing.T) {
	server, _ := fakeToolSequenceServer(5)
	defer server.Close()

	var disarmed atomic.Bool
	gate := &permission.SessionAllowGate{Inner: plainAllowGate{}, Enabled: &disarmed}

	var runs atomic.Int32
	engine := newBudgetTestEngine(t, server.URL, &runs, 2, gate)

	require.NoError(t, runTurn(t, engine))
	require.Equal(t, int32(2), runs.Load(),
		"a non-yolo gate must still enforce the tool-call budget")

	found := false
	for _, msg := range engine.session.BuildContext() {
		if msg.Role == llm.RoleTool && strings.Contains(msg.Content, "tool call budget reached") {
			found = true
		}
	}
	require.True(t, found, "the over-budget call is rejected with a budget note")
}

// TestSwitchBudget_MaxToolCallsReportsUnlimitedInYolo pins the derived half of
// the fix: the STORED budget is untouched by mode switches, but the value the
// surface reads must say "unlimited" while an unrestricted gate is live —
// otherwise a palette that renders MaxToolCalls() shows a cap yolo is not
// enforcing, and an engine rebuild that re-reads it would re-arm the cap.
func TestSwitchBudget_MaxToolCallsReportsUnlimitedInYolo(t *testing.T) {
	inner, err := permission.NewGateAt(
		permission.Policy{Mode: permission.ModeYolo}, t.TempDir())
	require.NoError(t, err)
	var disarmed atomic.Bool
	gate := &permission.SessionAllowGate{Inner: inner, Enabled: &disarmed}

	engine := newBudgetTestEngine(t, "http://127.0.0.1:9", &atomic.Int32{}, 2, gate)
	require.Equal(t, 0, engine.MaxToolCalls(),
		"yolo must report unlimited regardless of the stored budget")

	// Leaving yolo re-arms the stored value: the cap was never destroyed.
	interactive, err := permission.NewGateAt(
		permission.Policy{Mode: permission.ModeInteractive}, t.TempDir())
	require.NoError(t, err)
	engine.SetPermission(&permission.SessionAllowGate{Inner: interactive, Enabled: &disarmed}, nil)
	require.Equal(t, 2, engine.MaxToolCalls(),
		"the stored budget must survive the yolo switch untouched")
}
