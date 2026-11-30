package searchtool

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/damien1141/a1/internal/tools/tooldef"
)

// searchTree builds a small tree where the same word appears in ordinary code, a
// test file, and a vendor directory.
func searchTree(t *testing.T) context.Context {
	t.Helper()
	dir := t.TempDir()
	write := func(rel, body string) {
		full := filepath.Join(dir, rel)
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
		require.NoError(t, os.WriteFile(full, []byte(body), 0o644))
	}
	write("main.go", "package main\n// needle here\nfunc main() {}\n")
	write("main_test.go", "package main\n// needle in a test\n")
	write("vendor/lib.go", "package lib\n// needle in vendor\n")
	return tooldef.WithCwd(context.Background(), dir)
}

// runIn drives the real SearchTool rooted at ctx's cwd and returns its content.
// (The package's runSearchJSON helper searches the process cwd; these tests build
// their own tree.)
func runIn(t *testing.T, ctx context.Context, args map[string]any) string {
	t.Helper()
	raw, err := json.Marshal(args)
	require.NoError(t, err)
	res, err := SearchTool().Run(ctx, raw)
	require.NoError(t, err)
	return res.Content
}

// TestSearch_ExcludeDropsFiles_Positive: "where is X, but not in tests" is an
// everyday grep query that previously required dropping to bash.
func TestSearch_ExcludeDropsFiles_Positive(t *testing.T) {
	ctx := searchTree(t)

	// Sanity: without exclude, every file matches.
	all := runIn(t, ctx, map[string]any{"query": "needle", "mode": "text"})
	assert.Contains(t, all, "main.go")
	assert.Contains(t, all, "main_test.go")

	filtered := runIn(t, ctx, map[string]any{
		"query":   "needle",
		"mode":    "text",
		"exclude": "*_test.go",
	})
	assert.Contains(t, filtered, "main.go")
	assert.NotContains(t, filtered, "main_test.go",
		"the excluded glob must drop the test file")
}

// TestSearch_ExcludeAcceptsBangForm_Negative: the model should not need rg's
// negation syntax, but passing it anyway must not break.
func TestSearch_ExcludeAcceptsBangForm_Negative(t *testing.T) {
	ctx := searchTree(t)

	got := runIn(t, ctx, map[string]any{
		"query":   "needle",
		"mode":    "text",
		"exclude": "!*_test.go",
	})
	assert.NotContains(t, got, "main_test.go")
	assert.Contains(t, got, "main.go")
}

// TestSearch_CountReturnsNumbersNotLines_Positive: the small-context win — one
// number per file instead of a line per match.
func TestSearch_CountReturnsNumbersNotLines_Positive(t *testing.T) {
	ctx := searchTree(t)

	counted := runIn(t, ctx, map[string]any{
		"query": "needle",
		"mode":  "text",
		"count": true,
	})
	assert.Contains(t, counted, "counts only")
	assert.Contains(t, counted, "main.go")

	// The matching line's TEXT must not appear — that is the whole point.
	assert.NotContains(t, counted, "needle here",
		"count mode must not include the matching lines")

	full := runIn(t, ctx, map[string]any{"query": "needle", "mode": "text"})
	assert.Less(t, len(counted), len(full), "counts are cheaper than lines")
}

// TestSearch_ExcludeWithCountCompose_Positive: the two features are orthogonal
// and must work together.
func TestSearch_ExcludeWithCountCompose_Positive(t *testing.T) {
	ctx := searchTree(t)

	got := runIn(t, ctx, map[string]any{
		"query":   "needle",
		"mode":    "text",
		"exclude": "*_test.go",
		"count":   true,
	})
	assert.Contains(t, got, "main.go")
	assert.NotContains(t, got, "main_test.go")
	assert.Contains(t, got, "counts only")
}
