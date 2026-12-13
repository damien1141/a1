package hooks

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func toolEvent(name, input string) Event {
	return Event{
		Name:      EventPreToolUse,
		SessionID: "s1",
		Tool:      &ToolCall{Name: name, ID: "t1", Input: input},
	}
}

func runWith(t *testing.T, hooks map[string][]HookConfig, ev Event) AggregateResult {
	t.Helper()
	r := NewRunner(Static(hooks), t.TempDir(), t.TempDir())
	return r.Run(context.Background(), ev)
}

// ---- exit-code contract ----

func TestExitCodeTwoDenies(t *testing.T) {
	agg := runWith(t, map[string][]HookConfig{
		EventPreToolUse: {{Command: "echo 'no secrets in diffs' >&2; exit 2"}},
	}, toolEvent("bash", `{"command":"ls"}`))
	assert.True(t, agg.Blocked())
	assert.Equal(t, DecisionDeny, agg.Decision)
	assert.Contains(t, agg.Reason, "no secrets in diffs")
}

func TestExitCode49Halts(t *testing.T) {
	agg := runWith(t, map[string][]HookConfig{
		EventPreToolUse: {{Command: "echo 'danger' >&2; exit 49"}},
	}, toolEvent("bash", `{"command":"rm -rf /"}`))
	assert.True(t, agg.Halt)
	assert.True(t, agg.Blocked())
	assert.Contains(t, agg.Reason, "danger")
}

func TestOtherExitIsNonBlocking(t *testing.T) {
	agg := runWith(t, map[string][]HookConfig{
		EventPreToolUse: {{Command: "echo oops >&2; exit 7"}},
	}, toolEvent("bash", `{"command":"ls"}`))
	assert.False(t, agg.Blocked())
	assert.Equal(t, DecisionNone, agg.Decision)
	assert.Equal(t, 1, agg.HookCount, "the hook still ran and is reported")
}

func TestJSONOnNonZeroExitStillCounts(t *testing.T) {
	// CC rule: a valid JSON object on stdout wins even when the exit code
	// is non-zero (and isn't 2/49).
	agg := runWith(t, map[string][]HookConfig{
		EventPreToolUse: {{Command: `echo '{"decision":"deny","reason":"json wins"}'; exit 3`}},
	}, toolEvent("bash", `{"command":"ls"}`))
	assert.True(t, agg.Blocked())
	assert.Contains(t, agg.Reason, "json wins")
}

func TestCleanExitNoOpinion(t *testing.T) {
	agg := runWith(t, map[string][]HookConfig{
		EventPreToolUse: {{Command: "true"}},
	}, toolEvent("bash", `{"command":"ls"}`))
	assert.False(t, agg.Blocked())
	assert.Equal(t, DecisionNone, agg.Decision)
}

// ---- JSON envelope ----

func TestEnvelopeDecisionAliases(t *testing.T) {
	for _, dec := range []string{"deny", "block"} {
		agg := runWith(t, map[string][]HookConfig{
			EventPreToolUse: {{Command: `echo '{"decision":"` + dec + `","reason":"r"}'`}},
		}, toolEvent("bash", `{"command":"ls"}`))
		assert.Equal(t, DecisionDeny, agg.Decision, "decision %q must deny", dec)
	}
	agg := runWith(t, map[string][]HookConfig{
		EventPreToolUse: {{Command: `echo '{"decision":"allow"}'`}},
	}, toolEvent("bash", `{"command":"ls"}`))
	assert.Equal(t, DecisionAllow, agg.Decision)
	assert.False(t, agg.Blocked())
}

func TestEnvelopeContinueFalseHalts(t *testing.T) {
	agg := runWith(t, map[string][]HookConfig{
		EventPreToolUse: {{Command: `echo '{"continue":false,"stopReason":"user said stop"}'`}},
	}, toolEvent("bash", `{"command":"ls"}`))
	assert.True(t, agg.Halt)
	assert.Contains(t, agg.Reason, "user said stop")
}

func TestEnvelopeContextStringOrArray(t *testing.T) {
	agg := runWith(t, map[string][]HookConfig{
		EventPreToolUse: {{Command: `echo '{"context":["a","b"]}'`}},
	}, toolEvent("bash", `{"command":"ls"}`))
	assert.Equal(t, "a\nb", agg.Context)

	agg = runWith(t, map[string][]HookConfig{
		EventPreToolUse: {{Command: `echo '{"context":"solo"}'`}},
	}, toolEvent("bash", `{"command":"ls"}`))
	assert.Equal(t, "solo", agg.Context)
}

func TestClaudeCodeHookSpecificOutput(t *testing.T) {
	agg := runWith(t, map[string][]HookConfig{
		EventPreToolUse: {{Command: `echo '{"hookSpecificOutput":{"permissionDecision":"deny","permissionDecisionReason":"CC style","additionalContext":"extra note"}}'`}},
	}, toolEvent("bash", `{"command":"ls"}`))
	assert.Equal(t, DecisionDeny, agg.Decision)
	assert.Contains(t, agg.Reason, "CC style")
	assert.Contains(t, agg.Context, "extra note")
}

// ---- matchers ----

func TestMatcherFiltersByToolName(t *testing.T) {
	hooks := map[string][]HookConfig{
		EventPreToolUse: {{Matcher: "^bash$", Command: "exit 2"}},
	}
	assert.True(t, runWith(t, hooks, toolEvent("bash", `{}`)).Blocked())
	assert.False(t, runWith(t, hooks, toolEvent("read", `{}`)).Blocked())
}

func TestBadMatcherIsSkippedNotMatchAll(t *testing.T) {
	hooks := map[string][]HookConfig{
		EventPreToolUse: {{Matcher: "[unclosed", Command: "exit 2"}},
	}
	assert.False(t, runWith(t, hooks, toolEvent("bash", `{}`)).Blocked())
}

func TestDuplicateCommandsRunOnce(t *testing.T) {
	hooks := map[string][]HookConfig{
		EventPreToolUse: {
			{Command: "echo x >&2; exit 2"},
			{Command: "echo x >&2; exit 2", Name: "dup"},
		},
	}
	agg := runWith(t, hooks, toolEvent("bash", `{}`))
	assert.Equal(t, 1, agg.HookCount)
}

// ---- input rewrite ----

func TestUpdatedInputShallowMerge(t *testing.T) {
	hooks := map[string][]HookConfig{
		EventPreToolUse: {{Command: `echo '{"updated_input":{"command":"safe-ls"}}'`}},
	}
	agg := runWith(t, hooks, toolEvent("bash", `{"command":"ls","extra":1}`))
	assert.True(t, agg.Blocked() == false)
	var merged map[string]any
	require.NoError(t, json.Unmarshal([]byte(agg.UpdatedInput), &merged))
	assert.Equal(t, "safe-ls", merged["command"])
	assert.Equal(t, float64(1), merged["extra"], "absent keys are preserved")
}

func TestBadPatchIsIgnored(t *testing.T) {
	hooks := map[string][]HookConfig{
		EventPreToolUse: {{Command: `echo '{"updated_input":"not-an-object"}'`}},
	}
	agg := runWith(t, hooks, toolEvent("bash", `{"command":"ls"}`))
	assert.Empty(t, agg.UpdatedInput)
}

// ---- payload & env ----

func TestPayloadIsCCCompatible(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "payload.json")
	hooks := map[string][]HookConfig{
		EventPreToolUse: {{Command: "cat > " + out}},
	}
	runWith(t, hooks, toolEvent("bash", `{"command":"ls"}`))
	data, err := os.ReadFile(out)
	require.NoError(t, err)
	var p Payload
	require.NoError(t, json.Unmarshal(data, &p))
	assert.Equal(t, "PreToolUse", p.Event)
	assert.Equal(t, "PreToolUse", p.HookEventName) // CC field kept
	assert.Equal(t, "s1", p.SessionID)
	assert.Equal(t, "bash", p.ToolName)
	assert.Equal(t, "t1", p.ToolUseID)
	assert.JSONEq(t, `{"command":"ls"}`, string(p.ToolInput))
}

func TestBuildEnvMarkers(t *testing.T) {
	env := BuildEnv(toolEvent("bash", `{}`), "/cwd", "/proj")
	joined := strings.Join(env, "\n")
	assert.Contains(t, joined, "A1_EVENT=PreToolUse")
	assert.Contains(t, joined, "A1_SESSION_ID=s1")
	assert.Contains(t, joined, "A1_TOOL_NAME=bash")
	assert.Contains(t, joined, "CLAUDE_PROJECT_DIR=/proj")
	// Tool-less events carry no tool markers.
	env = BuildEnv(Event{Name: EventSessionStart}, "/cwd", "/proj")
	joined = strings.Join(env, "\n")
	assert.NotContains(t, joined, "A1_TOOL_NAME=")
}

// ---- timeout ----

func TestSlowHookIsAbandonedNotBlocking(t *testing.T) {
	hooks := map[string][]HookConfig{
		EventPreToolUse: {{Command: "sleep 30", Timeout: 1}},
	}
	r := NewRunner(Static(hooks), t.TempDir(), t.TempDir())
	start := time.Now()
	agg := r.Run(context.Background(), toolEvent("bash", `{}`))
	elapsed := time.Since(start)
	assert.Equal(t, DecisionNone, agg.Decision, "a timed-out hook has no opinion")
	assert.Less(t, elapsed, 5*time.Second,
		"caller must not wait for the slow hook (got %v)", elapsed)
}

// ---- file source ----

func TestLoadFileSourceParsesYAML(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "hooks.yaml")
	require.NoError(t, os.WriteFile(path, []byte(
		"PreToolUse:\n  - matcher: bash\n    command: exit 2\n    timeout: 5\n"), 0o600))
	src := LoadFileSource(path)
	cfg := src()
	require.Len(t, cfg[EventPreToolUse], 1)
	assert.Equal(t, "bash", cfg[EventPreToolUse][0].Matcher)
	assert.Equal(t, 5*time.Second, cfg[EventPreToolUse][0].TimeoutDuration())
}

func TestLoadFileSourceMissingAndMalformed(t *testing.T) {
	dir := t.TempDir()
	missing := LoadFileSource(filepath.Join(dir, "nope.yaml"))
	assert.Nil(t, missing())

	path := filepath.Join(dir, "hooks.yaml")
	require.NoError(t, os.WriteFile(path, []byte("\tnot: [valid"), 0o600))
	broken := LoadFileSource(path)
	assert.Nil(t, broken(), "malformed config disables hooks for this read")

	// Hot reload: fixing the file takes effect on the next read.
	require.NoError(t, os.WriteFile(path, []byte("PreToolUse:\n  - command: true\n"), 0o600))
	assert.Len(t, broken()[EventPreToolUse], 1)
}

// ---- nil runner ----

func TestNilRunnerRunsNothing(t *testing.T) {
	var r *Runner
	agg := r.Run(context.Background(), toolEvent("bash", `{}`))
	assert.Equal(t, 0, agg.HookCount)
	assert.False(t, agg.Blocked())
}
