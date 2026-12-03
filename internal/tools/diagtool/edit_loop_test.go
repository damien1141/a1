package diagtool_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/damien1141/a1/internal/tools/diagtool"
	"github.com/damien1141/a1/internal/tools/tooldef"
	"github.com/damien1141/a1/internal/tools/writetool"
)

// TestDiagnosticsEditLoop_EndToEnd_Positive exercises the workflow the system
// prompt actually prescribes: a rename breaks a call site, `diagnostics` names it,
// `multi_edit` fixes it, `diagnostics` confirms clean.
//
// This is the test that would have caught the tools being "correct but unusable":
// unit tests proved each tool parses its input, and nothing proved the pair forms a
// working loop. It also pins the real `go vet` output shape — a package header, then
// `vet: file:line:col: message` — which the parser has to survive.
func TestDiagnosticsEditLoop_EndToEnd_Positive(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "pkg"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"),
		[]byte("module example.com/refac\n\ngo 1.21\n"), 0o644))
	// The rename happened in lib.go; the caller is stale.
	require.NoError(t, os.WriteFile(filepath.Join(dir, "pkg", "lib.go"),
		[]byte("package pkg\n\nfunc NewName(a int) int { return a * 2 }\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "pkg", "use.go"),
		[]byte("package pkg\n\nfunc Caller() int { return OldName(3) }\n"), 0o644))

	ctx := tooldef.WithCwd(context.Background(), dir)
	diag := diagtool.DiagnosticsTool()

	// 1. The break is named with a file:line the model can act on.
	broken, err := diag.Run(ctx, json.RawMessage(`{"path":"./..."}`))
	require.NoError(t, err)
	assert.Contains(t, broken.Content, "1 problem", "the break is found")
	assert.Contains(t, broken.Content, "use.go", "the file is named")
	assert.Contains(t, broken.Content, "OldName", "the missing symbol is named")
	assert.NotContains(t, broken.Content, "clean")

	// 2. multi_edit fixes it.
	body, err := json.Marshal(map[string]any{"edits": []map[string]any{
		{"path": "pkg/use.go", "old_str": "OldName(3)", "new_str": "NewName(3)"},
	}})
	require.NoError(t, err)
	_, err = writetool.MultiEditTool().Run(ctx, body)
	require.NoError(t, err)

	// 3. The same tool now reports clean — the loop closes.
	fixed, err := diag.Run(ctx, json.RawMessage(`{"path":"./..."}`))
	require.NoError(t, err)
	assert.Contains(t, fixed.Content, "clean")
}
