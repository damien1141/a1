package configserver_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestConfigUsageSurvivesUnrelatedSave_Negative: the usage block carries an API
// KEY. A payload from a page predating the panel must not silently drop it.
func TestConfigUsageSurvivesUnrelatedSave_Negative(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte(`models:
  - name: gpt-4o
    api_key: sk-test
    base_url: http://localhost:8080
    default: true
usage:
  provider: nano-gpt
  api_key: sk-usage
  monthly_budget_usd: 25
`), 0o644))

	postConfig(t, path, map[string]any{
		"models": []map[string]any{
			{"name": "gpt-4o", "apiKey": "sk-test", "default": true},
		},
	})

	out, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(out), "provider: nano-gpt")
	assert.Contains(t, string(out), "sk-usage", "the credential must not be dropped")
	assert.Contains(t, string(out), "monthly_budget_usd: 25")
}

// TestConfigUsageWritable_Positive: configurable means the editor can set it.
func TestConfigUsageWritable_Positive(t *testing.T) {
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
		"usage": map[string]any{
			"provider":   "nano-gpt",
			"apiKey":     "sk-usage",
			"refreshSec": 120,
		},
	})

	out, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(out), "provider: nano-gpt")
	assert.Contains(t, string(out), "refresh_sec: 120")
}

// TestConfigUsageAbsentStaysAbsent_Negative: no section must not be invented.
func TestConfigUsageAbsentStaysAbsent_Negative(t *testing.T) {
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
	assert.NotContains(t, string(out), "usage:", "an absent section must not be invented")
}
