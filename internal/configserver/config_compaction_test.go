package configserver_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestConfigCompactionMode_RoundTrips: the mode must survive an unrelated save,
// or toggling any other setting would silently reset it to the default.
func TestConfigCompactionMode_RoundTrips(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte(`models:
  - name: gpt-4o
    api_key: sk-test
    base_url: http://localhost:8080
    default: true
compaction:
  mode: off
`), 0o644))

	postConfig(t, path, map[string]any{
		"models": []map[string]any{
			{"name": "gpt-4o", "apiKey": "sk-test", "default": true},
		},
	})

	out, err := os.ReadFile(path)
	require.NoError(t, err)
	// yaml quotes "off" because it is a YAML 1.1 boolean keyword — the value is
	// preserved correctly, it just comes back quoted.
	assert.Contains(t, string(out), "mode: \"off\"", "an unrelated save must not reset the mode")
}

// TestConfigCompactionMode_Writable: configurable means the editor can set it.
func TestConfigCompactionMode_Writable(t *testing.T) {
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
		"compaction": map[string]any{"mode": "llm"},
	})

	out, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(out), "mode: llm")
}
