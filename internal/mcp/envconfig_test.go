package mcp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExpandEnv(t *testing.T) {
	t.Setenv("A1_TEST_SET", "set-value")
	t.Setenv("A1_TEST_EMPTY", "")

	got, missing := ExpandEnv("prefix-${A1_TEST_SET}-suffix")
	assert.Equal(t, "prefix-set-value-suffix", got)
	assert.Empty(t, missing)

	got, missing = ExpandEnv("${A1_TEST_UNSET:-fallback}")
	assert.Equal(t, "fallback", got)
	assert.Empty(t, missing)

	got, missing = ExpandEnv("${A1_TEST_UNSET}")
	assert.Equal(t, "${A1_TEST_UNSET}", got, "unset var keeps raw text")
	assert.Equal(t, []string{"A1_TEST_UNSET"}, missing)

	// Empty-but-set counts as set (claude-code parity: LookupEnv semantics).
	got, missing = ExpandEnv("${A1_TEST_EMPTY}")
	assert.Empty(t, got)
	assert.Empty(t, missing)

	// Default with an empty value separator inside the default is preserved.
	got, _ = ExpandEnv("${A1_TEST_UNSET:-a:-b}")
	assert.Equal(t, "a:-b", got)
}

func TestExpandServerConfig(t *testing.T) {
	t.Setenv("A1_TEST_CMD", "echo")
	cfg := ServerConfig{
		Transport: "stdio",
		Command:   []string{"${A1_TEST_CMD}"},
		Args:      []string{"${A1_TEST_ARG:-default-arg}", "--flag"},
		URL:       "https://${A1_TEST_HOST}/mcp",
		Headers:   map[string]string{"Authorization": "Bearer ${A1_TEST_TOKEN}"},
		Env:       map[string]string{"KEY": "${A1_TEST_ENV_VAL:-x}"},
	}
	expanded, missing := expandServerConfig(cfg)
	// Only vars without a default count as missing.
	assert.Equal(t, []string{"A1_TEST_HOST", "A1_TEST_TOKEN"}, missing)
	assert.Equal(t, []string{"echo"}, expanded.Command)
	assert.Equal(t, []string{"default-arg", "--flag"}, expanded.Args)
	assert.Equal(t, "https://${A1_TEST_HOST}/mcp", expanded.URL, "missing var keeps raw text")
	assert.Equal(t, "Bearer ${A1_TEST_TOKEN}", expanded.Headers["Authorization"])
	assert.Equal(t, "x", expanded.Env["KEY"])
}

func TestUpsertAndDeleteServerAt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "mcp.json")

	err := UpsertServer(path, "a", ServerConfig{Transport: "stdio", Command: []string{"a"}})
	require.NoError(t, err)
	err = UpsertServer(path, "b", ServerConfig{Transport: "http", URL: "https://b/mcp"})
	require.NoError(t, err)

	servers, err := Load(path)
	require.NoError(t, err)
	require.Len(t, servers, 2)
	assert.True(t, servers["b"].IsHTTP())

	// Upsert replaces in place and keeps the other entry.
	err = UpsertServer(path, "a", ServerConfig{Transport: "stdio", Command: []string{"a2"}})
	require.NoError(t, err)
	servers, err = Load(path)
	require.NoError(t, err)
	require.Len(t, servers, 2)
	cmd, err := servers["a"].CmdLine()
	require.NoError(t, err)
	assert.Equal(t, []string{"a2"}, cmd)

	removed, err := DeleteServerFrom(path, "a")
	require.NoError(t, err)
	assert.True(t, removed)
	removed, err = DeleteServerFrom(path, "a")
	require.NoError(t, err)
	assert.False(t, removed, "second delete reports absence")
	servers, err = Load(path)
	require.NoError(t, err)
	assert.Len(t, servers, 1)
}

func TestLoadPoolReportsMissingEnvVars(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", os.Getenv("HOME"))
	t.Setenv("A1_MCP", "on")

	require.NoError(t, UpsertServer(mustUserPath(t), "srv", ServerConfig{
		Transport: "stdio",
		Command:   []string{"${A1_TEST_DEFINITELY_UNSET}"},
	}))

	pool, err := LoadPool(filepath.Join(t.TempDir(), "absent-project.json"))
	require.NoError(t, err)
	require.NotNil(t, pool)
	defer func() { _ = pool.Close() }()

	results := pool.Doctor(context.Background())
	require.Len(t, results, 1)
	assert.False(t, results[0].OK)
	assert.Contains(t, results[0].Detail, "A1_TEST_DEFINITELY_UNSET")
}

// mustUserPath returns the user mcp.json under the test HOME.
func mustUserPath(t *testing.T) string {
	t.Helper()
	path, err := UserConfigPath()
	require.NoError(t, err)
	return path
}

// TestSaveUserShape keeps the on-disk document contract pinned: the web
// editor and the CLI both parse {"servers": {...}}.
func TestSaveUserShape(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", os.Getenv("HOME"))

	require.NoError(t, SaveUser(map[string]ServerConfig{
		"x": {Transport: "http", URL: "https://x/mcp"},
	}))
	data, err := os.ReadFile(mustUserPath(t))
	require.NoError(t, err)
	var doc map[string]map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(data, &doc))
	assert.Contains(t, doc["servers"], "x")
}
