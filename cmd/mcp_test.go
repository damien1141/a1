package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/damien1141/a1/internal/mcp"
)

func TestParseEnvPairs(t *testing.T) {
	got, err := parseEnvPairs([]string{"A=1", "B=x=y"})
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"A": "1", "B": "x=y"}, got)

	_, err = parseEnvPairs([]string{"noequals"})
	assert.Error(t, err)
	_, err = parseEnvPairs([]string{"=novalue"})
	assert.Error(t, err)

	empty, err := parseEnvPairs(nil)
	require.NoError(t, err)
	assert.Nil(t, empty)
}

func TestParseHeaders(t *testing.T) {
	got, err := parseHeaders([]string{"Authorization: Bearer tok", "X-A:b"})
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"Authorization": "Bearer tok", "X-A": "b"}, got)

	_, err = parseHeaders([]string{"novalue"})
	assert.Error(t, err)
	_, err = parseHeaders([]string{": empty key"})
	assert.Error(t, err)
}

func TestLooksLikeURL(t *testing.T) {
	assert.True(t, looksLikeURL("https://mcp.sentry.dev/mcp"))
	assert.True(t, looksLikeURL("http://127.0.0.1:3000/sse"))
	assert.True(t, looksLikeURL("localhost:8080/mcp"))
	assert.False(t, looksLikeURL("npx"))
	assert.False(t, looksLikeURL("./bin/server"))
}

func TestBuildServerConfig(t *testing.T) {
	cfg, err := buildServerConfig([]string{"npx", "-y", "pkg"}, "stdio", []string{"K=V"}, nil)
	require.NoError(t, err)
	assert.True(t, cfg.IsStdio())
	assert.Equal(t, []string{"npx"}, cfg.Command)
	assert.Equal(t, []string{"-y", "pkg"}, cfg.Args)
	assert.Equal(t, map[string]string{"K": "V"}, cfg.Env)

	cfg, err = buildServerConfig([]string{"https://x/mcp"}, "http", nil, []string{"A: B"})
	require.NoError(t, err)
	assert.True(t, cfg.IsHTTP())
	assert.Equal(t, "https://x/mcp", cfg.URL)
	assert.Equal(t, map[string]string{"A": "B"}, cfg.Headers)

	_, err = buildServerConfig(nil, "stdio", nil, nil)
	assert.Error(t, err)
	_, err = buildServerConfig(nil, "http", nil, nil)
	assert.Error(t, err)
	_, err = buildServerConfig([]string{"https://x/mcp"}, "sse", nil, nil)
	require.NoError(t, err)
}

func TestMcpAddCommandDispatch(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	err := mcpCommand.Dispatch([]string{
		"add", "-t", "http", "-H", "Authorization: Bearer t", "sentry",
		"https://mcp.sentry.dev/mcp",
	})
	require.NoError(t, err)

	path := filepath.Join(home, ".a1", "mcp.json")
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	var doc struct {
		Servers map[string]mcp.ServerConfig `json:"servers"`
	}
	require.NoError(t, json.Unmarshal(data, &doc))
	cfg, ok := doc.Servers["sentry"]
	require.True(t, ok)
	assert.True(t, cfg.IsHTTP())
	assert.Equal(t, "https://mcp.sentry.dev/mcp", cfg.URL)
	assert.Equal(t, map[string]string{"Authorization": "Bearer t"}, cfg.Headers)
}

func TestMcpAddCommandRepeatableEnvFlags(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	err := mcpCommand.Dispatch([]string{
		"add", "-e", "A=1", "-e", "B=2", "srv", "--", "my-cmd", "--flag",
	})
	require.NoError(t, err)

	servers, err := mcp.Load(filepath.Join(home, "absent.json"))
	require.NoError(t, err)
	cfg := servers["srv"]
	assert.Equal(t, []string{"my-cmd"}, cfg.Command)
	assert.Equal(t, []string{"--flag"}, cfg.Args)
	assert.Equal(t, map[string]string{"A": "1", "B": "2"}, cfg.Env,
		"repeatable -e must accumulate every occurrence")
}

func TestMcpAddCommandRejectsBadInput(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	assert.Error(t, mcpCommand.Dispatch([]string{"add", "srv"}), "stdio needs a command")
	assert.Error(t, mcpCommand.Dispatch([]string{"add", "-t", "ftp", "srv", "--", "c"}), "bad transport")
	assert.Error(t, mcpCommand.Dispatch([]string{"add", "-s", "weird", "srv", "--", "c"}), "bad scope")
	assert.Error(t, mcpCommand.Dispatch([]string{"add", "-e", "novalue", "srv", "--", "c"}), "bad env")

	servers, err := mcp.Load(filepath.Join(home, ".a1", "mcp.json"))
	require.NoError(t, err)
	assert.Empty(t, servers, "rejected adds must not write config")
}

func TestMcpRemoveCommandScopes(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	require.NoError(t, mcpCommand.Dispatch([]string{"add", "gone", "--", "true"}))

	require.NoError(t, mcpRemoveCommand.Run([]string{"gone"}, nil))
	err := mcpRemoveCommand.Run([]string{"gone"}, nil)
	assert.Error(t, err, "second remove must report absence")
}

func TestMcpServerTarget(t *testing.T) {
	assert.Equal(t, "http https://x/mcp", mcpServerTarget(mcp.ServerConfig{
		Transport: "http", URL: "https://x/mcp",
	}))
	assert.Equal(t, "echo hi", mcpServerTarget(mcp.ServerConfig{
		Command: []string{"echo"}, Args: []string{"hi"},
	}))
	assert.Contains(t, mcpServerTarget(mcp.ServerConfig{}), "invalid config")
}
