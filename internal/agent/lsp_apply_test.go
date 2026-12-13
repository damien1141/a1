package agent

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/damien1141/a1/internal/lsp"
	"github.com/damien1141/a1/internal/permission"
	"github.com/damien1141/a1/internal/tools"
)

// NewManagerForTest builds a manager whose server list is empty, so
// ClientForFile always reports "no server" without touching disk.
func NewManagerForTest(cwd string, _ *testing.T) *lsp.Manager {
	return lsp.NewManager(cwd, []lsp.ServerConfig{})
}

func TestEditedPathsExtraction(t *testing.T) {
	cases := []struct {
		tool string
		args string
		want []string
	}{
		{"edit", `{"path":"a.go","old_str":"x","new_str":"y"}`, []string{"a.go"}},
		{"write", `{"path":"b.go","content":"x"}`, []string{"b.go"}},
		{"multi_edit", `{"edits":[{"path":"c.go"},{"path":"d.go"},{"path":""}]}`, []string{"c.go", "d.go"}},
		{"bash", `{"command":"ls"}`, nil},
		{"edit", `{"old_str":"x"}`, nil},
		{"multi_edit", `not json`, nil},
	}
	for _, c := range cases {
		assert.Equal(t, c.want, editedPaths(c.tool, json.RawMessage(c.args)), c.tool)
	}
}

// Without a manager (or with one that has no server for the file), the
// apply pass is silent — it never fails or noise-fills the tool result.
func TestPostEditDiagnosticsSilentWithoutServer(t *testing.T) {
	ex := NewExecutor(tools.Registry{}, permission.AllowAll{}, nil, nil, nil)
	ex.SetMeta("s1", t.TempDir())
	// No SetLspManager: nil manager path.
	assert.Empty(t, ex.postEditDiagnostics(context.Background(), "edit",
		json.RawMessage(`{"path":"x.go"}`)))

	ex.SetLspManager(NewManagerForTest(t.TempDir(), nil))
	assert.Empty(t, ex.postEditDiagnostics(context.Background(), "edit",
		json.RawMessage(`{"path":"notes.txt"}`)), "non-Go file: silent")
	assert.Empty(t, ex.postEditDiagnostics(context.Background(), "bash",
		json.RawMessage(`{"command":"ls"}`)), "non-mutating tool: silent")
}
