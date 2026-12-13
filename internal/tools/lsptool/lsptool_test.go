package lsptool

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestToolRegistration(t *testing.T) {
	tools := LspTools()
	require.Len(t, tools, 7)
	names := []string{"lsp_definition", "lsp_references", "lsp_hover", "lsp_diagnostics", "lsp_rename", "lsp_call_hierarchy", "lsp_configure"}
	for i, name := range names {
		assert.Equal(t, name, tools[i].Definition.Name)
		assert.NotEmpty(t, tools[i].Definition.Description)
	}
}

// Every tool must degrade gracefully when the context carries no LSP
// manager (sub-agents, tests, non-session contexts): an explanatory
// result, never a panic or a hard error.
func TestRunWithoutManagerIsGraceful(t *testing.T) {
	ctx := context.Background()
	for _, tool := range LspTools() {
		// Every tool gets a fully-valid input, so each reaches the
		// manager lookup (extra fields are ignored per tool).
		res, err := tool.Run(ctx, json.RawMessage(`{"path":"x.go","line":1,"character":1,"new_name":"y","direction":"incoming","name":"x","command":"true","file_types":["go"]}`))
		require.NoError(t, err, tool.Definition.Name)
		assert.Contains(t, res.Content, "not available", tool.Definition.Name)
	}
}

func TestFormatRenameProposal(t *testing.T) {
	// A synthetic WorkspaceEdit in its JSON form — the formatter must not
	// depend on the protocol types' internal shape.
	edit := map[string]any{
		"Changes": map[string]any{
			"file:///w/a.go": []any{
				map[string]any{
					"Range":   map[string]any{"Start": map[string]any{"Line": 4, "Character": 5}},
					"NewText": "gadget",
				},
				map[string]any{
					"Range":   map[string]any{"Start": map[string]any{"Line": 9, "Character": 15}},
					"NewText": "gadget",
				},
			},
		},
	}
	out := formatRenameProposal(edit, "gadget")
	assert.Contains(t, out, "2 change(s) across 1 file(s)")
	assert.Contains(t, out, "line 5, col 6")
	assert.Contains(t, out, "line 10, col 16")
	assert.Contains(t, out, "did not write any files")

	// Empty changes render honestly.
	out = formatRenameProposal(map[string]any{"Changes": map[string]any{}}, "x")
	assert.Contains(t, out, "no changes")
}

func TestRenameToolRequiresNewName(t *testing.T) {
	tool := RenameTool()
	res, err := tool.Run(context.Background(), json.RawMessage(`{"path":"x.go","line":1,"character":1,"new_name":""}`))
	require.NoError(t, err)
	assert.Contains(t, res.Content, "new_name is required")
}
