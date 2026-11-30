package configserver_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const agentsBase = `models:
  - name: gpt-4o
    api_key: sk-test
    base_url: http://localhost:8080
    default: true
`

// TestConfigModelDescriptionWritable_Positive: the description is what a role
// selector reads, so the editor must be able to set it.
func TestConfigModelDescriptionWritable_Positive(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte(agentsBase), 0o644))

	postConfig(t, path, map[string]any{
		"models": []map[string]any{
			{
				"name":        "gpt-4o",
				"apiKey":      "sk-test",
				"default":     true,
				"description": "strong at Go refactors",
			},
		},
	})

	out, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(out), "description: strong at Go refactors")
}

// TestConfigRoleCandidates_RoundTrip: the candidate pool must survive an unrelated
// save, or the selector silently loses its options.
func TestConfigRoleCandidates_RoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte(agentsBase+`agents:
  models:
    candidates:
      explore: [gpt-4o, cheap-model]
`), 0o644))

	postConfig(t, path, map[string]any{
		"models": []map[string]any{
			{"name": "gpt-4o", "apiKey": "sk-test", "default": true},
		},
	})

	out, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(out), "cheap-model",
		"an unrelated save must not drop the candidate pool")
}
