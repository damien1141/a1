package configserver_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestConfigLearningSurvivesUnrelatedSave_Negative: the learning block has no
// carry protection unless it is declared, and a save from a page that predates
// the panel would otherwise turn the loop off silently.
func TestConfigLearningSurvivesUnrelatedSave_Negative(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte(`models:
  - name: gpt-4o
    api_key: sk-test
    base_url: http://localhost:8080
    default: true
learning:
  enabled: true
  skills_enabled: false
`), 0o644))

	// Payload with no learning key: it must ride on the file's value.
	postConfig(t, path, map[string]any{
		"models": []map[string]any{
			{"name": "gpt-4o", "apiKey": "sk-test", "default": true},
		},
	})

	out, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(out), "enabled: true",
		"an unrelated save must not turn auto-learning off")
	assert.Contains(t, string(out), "skills_enabled: false",
		"the narrowed switch round-trips too")
}

// TestConfigLearningWritable_Positive: configurable means the editor can set it.
func TestConfigLearningWritable_Positive(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte(`models:
  - name: gpt-4o
    api_key: sk-test
    base_url: http://localhost:8080
    default: true
`), 0o644))

	postConfig(t, path, map[string]any{
		"models": []map[string]any{
			{"name": "gpt-4o", "apiKey": "sk-test", "default": true},
		},
		"learning": map[string]any{
			"enabled":       true,
			"skillsEnabled": false,
			"memoryEnabled": true,
		},
	})

	out, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(out), "enabled: true")
	assert.Contains(t, string(out), "skills_enabled: false")
	assert.Contains(t, string(out), "memory_enabled: true")
}

// TestConfigLearningAbsentStaysAbsent_Negative: no section must not be invented.
func TestConfigLearningAbsentStaysAbsent_Negative(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte(`models:
  - name: gpt-4o
    api_key: sk-test
    base_url: http://localhost:8080
    default: true
`), 0o644))

	postConfig(t, path, map[string]any{
		"models": []map[string]any{
			{"name": "gpt-4o", "apiKey": "sk-test", "default": true},
		},
	})

	out, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.NotContains(t, string(out), "learning:", "an absent section must not be invented")
}
