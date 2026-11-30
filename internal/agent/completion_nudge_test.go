package agent

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/damien1141/a1/internal/project"
)

// setCompletionNudge installs a project config whose memory.completion_nudge is
// mode. Written to a temp HOME and loaded, so it exercises the real decode path —
// the same shape enableLearningForTest uses.
func setCompletionNudge(t *testing.T, mode string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	cfgDir := filepath.Join(home, ".a1")
	require.NoError(t, os.MkdirAll(cfgDir, 0o755))

	yaml := "models:\n  - name: nudge-test\n    api_key: sk-test\n"
	if mode != "" {
		yaml += "memory:\n  completion_nudge: " + mode + "\n"
	}
	require.NoError(t, os.WriteFile(filepath.Join(cfgDir, "config.yaml"), []byte(yaml), 0o644))

	installed, err := project.Discover("")
	require.NoError(t, err)
	require.NoError(t, installed.LoadConfig())
	project.SetDefaultProject(installed)
	t.Cleanup(func() { project.SetDefaultProject(nil) })
}

// TestCompletionNudge_OffByDefault_Negative is the decision the fixture supports:
// two of ten verdicts are over-nudges, so enforcing by default would cost the user
// a round trip on finished turns for nothing.
func TestCompletionNudge_OffByDefault_Negative(t *testing.T) {
	assert.Equal(t, "off", project.MemoryConfig{}.CompletionNudgeMode())
	assert.Equal(t, "off", project.MemoryConfig{CompletionNudge: "nonsense"}.CompletionNudgeMode())
	assert.Equal(t, "on", project.MemoryConfig{CompletionNudge: "on"}.CompletionNudgeMode())
	assert.Equal(t, "log", project.MemoryConfig{CompletionNudge: "log"}.CompletionNudgeMode())
}

// TestCompletionNudge_NeedsBothModeAndJudge_Negative: with the mode on but no
// decision model, nothing happens.
func TestCompletionNudge_NeedsBothModeAndJudge_Negative(t *testing.T) {
	setCompletionNudge(t, "on")
	nudges := 0
	engine := &Engine{} // no judge
	assert.Empty(t, engine.CompletionNudgeNote(context.Background(), &nudges))
	assert.Zero(t, nudges)
}

// TestCompletionNudge_RespectsBudget_Negative: the budget is shared with the
// verification gate, so a model that already declined to verify is not nudged
// again for completeness.
func TestCompletionNudge_RespectsBudget_Negative(t *testing.T) {
	setCompletionNudge(t, "on")
	engine := &Engine{completionJudge: &completionJudge{
		asker:   noulStub{p: 0.1},
		timeout: completionJudgeTimeout,
	}}
	spent := defaultVerifyNudgeBudget
	assert.Empty(t, engine.CompletionNudgeNote(context.Background(), &spent),
		"budget spent means the answer stands")

	// A nil counter is also "cannot nudge" — the caller always passes one, so nil
	// means someone wired it wrong rather than an unlimited budget.
	assert.Empty(t, engine.CompletionNudgeNote(context.Background(), nil))
}

// TestCompletionNudge_OffModeTakesNoDecision_Negative: with the mode off the judge
// is never consulted, so a finished turn costs no model call at all.
func TestCompletionNudge_OffModeTakesNoDecision_Negative(t *testing.T) {
	setCompletionNudge(t, "off")
	nudges := 0
	engine := &Engine{completionJudge: &completionJudge{
		asker:   noulStub{p: 0.1}, // would say "partial"
		timeout: completionJudgeTimeout,
	}}
	assert.Empty(t, engine.CompletionNudgeNote(context.Background(), &nudges),
		"off means no nudge regardless of the verdict")
	assert.Zero(t, nudges)
}
