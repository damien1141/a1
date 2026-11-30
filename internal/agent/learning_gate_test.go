package agent

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/damien1141/a1/internal/project"
)

// enableLearningForTest installs a project whose config turns the learning loop
// on, so tests that exercise the loop opt in explicitly.
//
// This exists because it must: `learning.enabled` defaults to OFF (nil), and
// configuring a skills directory is no longer consent to write into it. A test
// that wants background reviews has to say so — the same way a user does.
func enableLearningForTest(t *testing.T, mutate func(*string)) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	cfgDir := filepath.Join(home, ".a1")
	require.NoError(t, os.MkdirAll(cfgDir, 0o755))

	yaml := `models:
  - name: learn-test
    api_key: sk-test
learning:
  enabled: true
`
	if mutate != nil {
		extra := yaml
		mutate(&extra)
		yaml = extra
	}
	require.NoError(t, os.WriteFile(filepath.Join(cfgDir, "config.yaml"), []byte(yaml), 0o644))

	installed, err := project.Discover("")
	require.NoError(t, err)
	require.NoError(t, installed.LoadConfig())
	project.SetDefaultProject(installed)
	t.Cleanup(func() { project.SetDefaultProject(nil) })
}

// TestLearningGate_OffByDefault_Negative is the regression pin for the reported
// bug: the loop used to be gated only on "a skills directory is configured", so
// every install with skills enabled accumulated generated skills whether the
// user wanted them or not.
func TestLearningGate_OffByDefault_Negative(t *testing.T) {
	// No project config at all.
	project.SetDefaultProject(nil)
	t.Cleanup(func() { project.SetDefaultProject(nil) })

	cfg := learningConfig()
	assert.False(t, cfg.EnabledResolved(), "a missing section is OFF, not ON")
	assert.False(t, cfg.SkillsResolved())
	assert.False(t, cfg.MemoryResolved())

	// An engine with a configured skill path must still refuse to learn.
	engine := &Engine{}
	engine.modelCfg.SkillPath = t.TempDir()
	assert.False(t, engine.skillSubstrateLive(),
		"configuring a skills directory is not consent to write into it")
}

// TestLearningGate_EnabledResolves_Positive: turning it on in config enables the
// loop without a restart, because the accessor reads live config.
func TestLearningGate_EnabledResolves_Positive(t *testing.T) {
	enableLearningForTest(t, nil)

	cfg := learningConfig()
	assert.True(t, cfg.EnabledResolved())
	assert.True(t, cfg.SkillsResolved(), "no narrow override means the master switch decides")
	assert.True(t, cfg.MemoryResolved())
}

// TestLearningGate_SkillsNarrowed_Negative: a user may want memory reviews
// without the harness authoring new skills.
func TestLearningGate_SkillsNarrowed_Negative(t *testing.T) {
	enableLearningForTest(t, func(s *string) {
		*s += "  skills_enabled: false\n"
	})

	cfg := learningConfig()
	assert.True(t, cfg.EnabledResolved(), "the master switch is still on")
	assert.False(t, cfg.SkillsResolved(), "but skill authoring is off")
	assert.True(t, cfg.MemoryResolved(), "memory reviews are unaffected")

	engine := &Engine{}
	engine.modelCfg.SkillPath = t.TempDir()
	assert.False(t, engine.skillSubstrateLive())
}
