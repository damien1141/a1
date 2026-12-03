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
)

// symbolTree writes a small package with every declaration kind the lookup has to
// handle: a method, a plain func, a type, a const and a var.
func symbolTree(t *testing.T) context.Context {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"),
		[]byte("module example.com/sym\n\ngo 1.21\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a.go"), []byte(`package sym

// Store holds things.
type Store struct{ n int }

// Forget removes ids.
func (s *Store) Forget(ids ...int64) error { return nil }

// Helper is a free function.
func Helper(a, b int) int { return a + b }

const maxItems = 10

var defaultName = "x"
`), 0o644))
	return tooldef.WithCwd(context.Background(), dir)
}

func runMode(t *testing.T, ctx context.Context, mode, symbol string) tooldef.Result {
	t.Helper()
	b, err := json.Marshal(map[string]any{"mode": mode, "symbol": symbol})
	require.NoError(t, err)
	res, err := diagtool.DiagnosticsTool().Run(ctx, b)
	require.NoError(t, err)
	return res
}

// TestDefinition_FindsEveryDeclKind_Differential: a lookup that handled only funcs
// would silently miss the rest, which is worse than failing.
func TestDefinition_FindsEveryDeclKind_Differential(t *testing.T) {
	ctx := symbolTree(t)
	cases := []struct {
		symbol string
		want   string // substring proving the KIND was identified
	}{
		{"Forget", "method on *Store"},
		{"Helper", "func"},
		{"Store", "type"},
		{"maxItems", "const"},
		{"defaultName", "var"},
	}
	for _, c := range cases {
		res := runMode(t, ctx, "definition", c.symbol)
		assert.Contains(t, res.Content, c.want, "definition of %s", c.symbol)
		assert.Contains(t, res.Content, "a.go", "definition of %s names its file", c.symbol)
	}
}

// TestHover_ReturnsSignatureAndDoc_Positive: the point of hover is the signature
// plus the doc, in one line the model can read.
func TestHover_ReturnsSignatureAndDoc_Positive(t *testing.T) {
	ctx := symbolTree(t)
	res := runMode(t, ctx, "hover", "Forget")
	assert.Contains(t, res.Content, "func (s *Store) Forget(ids ...int64) error",
		"the signature, not the body")
	assert.Contains(t, res.Content, "Forget removes ids.",
		"the doc comment rides along")
	assert.NotContains(t, res.Content, "return nil",
		"the body is noise in a hover")
}

// TestSymbolLookup_UnknownNameIsHonest_Negative: say what this does not do rather
// than implying a failed search is a failed program.
func TestSymbolLookup_UnknownNameIsHonest_Negative(t *testing.T) {
	ctx := symbolTree(t)
	res := runMode(t, ctx, "definition", "AbsolutelyNotHere")
	assert.Contains(t, res.Content, "no declaration named")
	assert.Contains(t, res.Content, "does not resolve imports",
		"the limitation is stated, not hidden — a name reached through an "+
			"interface will not appear and the model must know that")
}

// TestSymbolMode_RequiresSymbol_Negative
func TestSymbolMode_RequiresSymbol_Negative(t *testing.T) {
	ctx := symbolTree(t)
	b, err := json.Marshal(map[string]any{"mode": "definition"})
	require.NoError(t, err)
	_, err = diagtool.DiagnosticsTool().Run(ctx, b)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "requires `symbol`")
}

// TestDefinition_RecursiveFindsNestedPackages_Positive: ./... must descend, or a
// definition in a subpackage reads as missing.
func TestDefinition_RecursiveFindsNestedPackages_Positive(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"),
		[]byte("module example.com/deep\n\ngo 1.21\n"), 0o644))
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "sub"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "sub", "b.go"),
		[]byte("package sub\n\nfunc Nested() {}\n"), 0o644))

	ctx := tooldef.WithCwd(context.Background(), dir)
	res := runMode(t, ctx, "definition", "Nested")
	assert.Contains(t, res.Content, "sub/b.go", "found in a nested package")
}
