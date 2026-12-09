package writetool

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

// multiTree writes a small tree and returns a cwd-rooted context.
func multiTree(t *testing.T, files map[string]string) context.Context {
	t.Helper()
	dir := t.TempDir()
	for rel, body := range files {
		full := filepath.Join(dir, rel)
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
		require.NoError(t, os.WriteFile(full, []byte(body), 0o644))
	}
	return tooldef.WithCwd(context.Background(), dir)
}

func runMulti(t *testing.T, ctx context.Context, edits []map[string]any) (tooldef.Result, error) {
	t.Helper()
	body, err := json.Marshal(map[string]any{"edits": edits})
	require.NoError(t, err)
	return runMultiEdit(ctx, body)
}

// TestMultiEdit_AppliesAcrossFiles_Positive: the headline case — a rename that
// touches several files lands in one step.
func TestMultiEdit_AppliesAcrossFiles_Positive(t *testing.T) {
	ctx := multiTree(t, map[string]string{
		"a.go": "func oldName() int { return 1 }\n",
		"b.go": "func use() int { return oldName() }\n",
	})
	res, err := runMulti(t, ctx, []map[string]any{
		{"path": "a.go", "old_str": "func oldName()", "new_str": "func newName()"},
		{"path": "b.go", "old_str": "return oldName()", "new_str": "return newName()"},
	})
	require.NoError(t, err)
	assert.Contains(t, res.Content, "2 file(s)")

	a, _ := os.ReadFile(filepath.Join(mustCwd(t, ctx), "a.go"))
	b, _ := os.ReadFile(filepath.Join(mustCwd(t, ctx), "b.go"))
	assert.Contains(t, string(a), "newName")
	assert.Contains(t, string(b), "newName")
}

// TestMultiEdit_FailureWritesNothing_Positive is the whole reason this tool
// exists. A batch that partly applies leaves the tree in a state the model then
// has to reason about — and the failure is usually a stale old_str, which is
// predictable and therefore avoidable.
func TestMultiEdit_FailureWritesNothing_Positive(t *testing.T) {
	ctx := multiTree(t, map[string]string{
		"a.go": "package a\n\nconst X = 1\n",
		"b.go": "package b\n\nconst Y = 2\n",
	})
	beforeA, _ := os.ReadFile(filepath.Join(mustCwd(t, ctx), "a.go"))

	_, err := runMulti(t, ctx, []map[string]any{
		// This one would succeed...
		{"path": "a.go", "old_str": "const X = 1", "new_str": "const X = 99"},
		// ...but this one cannot match, so nothing may be written.
		{"path": "b.go", "old_str": "NO SUCH TEXT", "new_str": "whatever"},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "NOTHING was written")
	assert.Contains(t, err.Error(), "edit 2 of 2", "the failing edit is named")

	afterA, _ := os.ReadFile(filepath.Join(mustCwd(t, ctx), "a.go"))
	assert.Equal(t, string(beforeA), string(afterA),
		"the first edit must not have been applied")
}

// TestMultiEdit_SameFileComposes_Positive: two edits to one file must see each
// other, not both start from the on-disk copy.
func TestMultiEdit_SameFileComposes_Positive(t *testing.T) {
	ctx := multiTree(t, map[string]string{"a.go": "one two\n"})
	_, err := runMulti(t, ctx, []map[string]any{
		{"path": "a.go", "old_str": "one", "new_str": "ONE"},
		{"path": "a.go", "old_str": "ONE two", "new_str": "ONE TWO"},
	})
	require.NoError(t, err)

	got, _ := os.ReadFile(filepath.Join(mustCwd(t, ctx), "a.go"))
	assert.Equal(t, "ONE TWO\n", string(got))
}

// TestMultiEdit_LineRangeMode_Positive: the escape hatch works in a batch too.
func TestMultiEdit_LineRangeMode_Positive(t *testing.T) {
	ctx := multiTree(t, map[string]string{"a.go": "l1\nl2\nl3\n"})
	_, err := runMulti(t, ctx, []map[string]any{
		{"path": "a.go", "start_line": 2, "end_line": 2, "new_str": "TWO\n"},
	})
	require.NoError(t, err)

	got, _ := os.ReadFile(filepath.Join(mustCwd(t, ctx), "a.go"))
	assert.Equal(t, "l1\nTWO\nl3\n", string(got))
}

// TestMultiEdit_RejectsOversizedBatch_Negative: past the cap the batch is hard to
// diagnose when it fails, which defeats the point.
func TestMultiEdit_RejectsOversizedBatch_Negative(t *testing.T) {
	ctx := multiTree(t, map[string]string{"a.go": "x\n"})
	edits := make([]map[string]any, multiEditMaxEdits+1)
	for i := range edits {
		edits[i] = map[string]any{"path": "a.go", "old_str": "x", "new_str": "y"}
	}
	_, err := runMulti(t, ctx, edits)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "at most")
}

// TestMultiEdit_EmptyIsRejected_Negative
func TestMultiEdit_EmptyIsRejected_Negative(t *testing.T) {
	ctx := multiTree(t, map[string]string{"a.go": "x\n"})
	_, err := runMulti(t, ctx, []map[string]any{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "at least one edit")
}

// mustCwd returns the resolved cwd for fixture paths.
func mustCwd(t *testing.T, ctx context.Context) string {
	t.Helper()
	cwd, err := tooldef.Cwd(ctx)
	require.NoError(t, err)
	return cwd
}

// TestMultiEdit_ReplaceAllPerEdit_Positive: replace_all rides on an individual
// edit, so a batch can clear every occurrence of one file in a single item.
func TestMultiEdit_ReplaceAllPerEdit_Positive(t *testing.T) {
	ctx := multiTree(t, map[string]string{
		"a.go": "x := 1\ny := 2\nx := 1\n",
	})
	res, err := runMulti(t, ctx, []map[string]any{
		{"path": "a.go", "old_str": "x := 1", "new_str": "x := 9", "replace_all": true},
	})
	require.NoError(t, err)
	assert.Contains(t, res.Content, "Applied 1 edit(s) across 1 file(s)")

	got, _ := os.ReadFile(filepath.Join(mustCwd(t, ctx), "a.go"))
	assert.Equal(t, "x := 9\ny := 2\nx := 9\n", string(got))
}

// TestMultiEdit_RangeWithReplaceAllRejected_Negative: replace_all has no
// meaning on a line range — reject before writing.
func TestMultiEdit_RangeWithReplaceAllRejected_Negative(t *testing.T) {
	ctx := multiTree(t, map[string]string{"a.go": "l1\nl2\nl3\n"})
	before, _ := os.ReadFile(filepath.Join(mustCwd(t, ctx), "a.go"))

	_, err := runMulti(t, ctx, []map[string]any{
		{"path": "a.go", "start_line": 2, "end_line": 2, "new_str": "TWO\n", "replace_all": true},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "replace_all")

	after, _ := os.ReadFile(filepath.Join(mustCwd(t, ctx), "a.go"))
	assert.Equal(t, string(before), string(after), "nothing may be written")
}
