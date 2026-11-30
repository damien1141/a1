package configserver_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestConfigNewlyExposedFields_RoundTrip proves the fields added to close the
// editor-coverage gap actually reach the file — a rendered input whose value the
// payload never sends would look configurable and do nothing.
func TestConfigNewlyExposedFields_RoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte(`models:
  - name: gpt-4o
    api_key: sk-test
    base_url: http://localhost:8080
    default: true
`), 0o644))

	postConfig(t, path, map[string]any{
		"models": []map[string]any{{
			"name":        "gpt-4o",
			"apiKey":      "sk-test",
			"default":     true,
			"description": "strong at Go refactors",
			"apiKeys":     []string{"sk-extra-1", "sk-extra-2"},
		}},
		"agents": map[string]any{
			"enabled": true,
			"models": map[string]any{
				"explore": "gpt-4o",
				"candidates": map[string]any{
					"explore": []string{"gpt-4o", "cheap-model"},
				},
			},
		},
		"permissions": map[string]any{
			"sandbox":        "bubblewrap",
			"sandboxNetwork": "deny",
		},
		"tools": map[string]any{"maxToolCalls": 40},
		"discord": map[string]any{
			"token":   "sk-discord",
			"channel": "ch-1",
			"gateway": "wss://gateway.example",
		},
	})

	out, err := os.ReadFile(path)
	require.NoError(t, err)
	got := string(out)

	for _, want := range []string{
		"description: strong at Go refactors",
		"sk-extra-1",
		"sandbox: bubblewrap",
		"sandbox_network: deny",
		"max_tool_calls: 40",
		"wss://gateway.example",
		"cheap-model",
	} {
		assert.Contains(t, got, want, "field must survive the save: %s", want)
	}
}
