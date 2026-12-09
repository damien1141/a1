package writetool

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A range edit with no new_str is a payload bug, not intent: empty new_str
// means "delete" for old_str edits, but a model that asked for a line range
// and forgot the replacement almost certainly meant to replace. The batch
// must reject it before writing anything.
func TestMultiEdit_RangeWithoutNewStrRejected_Negative(t *testing.T) {
	ctx := multiTree(t, map[string]string{
		"a.go": "package a\n\nconst X = 1\n",
	})
	before, _ := os.ReadFile(filepath.Join(mustCwd(t, ctx), "a.go"))

	_, err := runMulti(t, ctx, []map[string]any{
		{"path": "a.go", "start_line": 3, "end_line": 3},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "missing new_str")

	after, _ := os.ReadFile(filepath.Join(mustCwd(t, ctx), "a.go"))
	assert.Equal(t, string(before), string(after), "nothing may be written")
}

// old_str plus a line range is ambiguous: does old_str match inside the range,
// or does the range win? Reject it rather than guess.
func TestMultiEdit_OldStrAndRangeRejected_Negative(t *testing.T) {
	ctx := multiTree(t, map[string]string{
		"a.go": "package a\n\nconst X = 1\n",
	})
	before, _ := os.ReadFile(filepath.Join(mustCwd(t, ctx), "a.go"))

	_, err := runMulti(t, ctx, []map[string]any{
		{"path": "a.go", "old_str": "const X = 1", "start_line": 3, "end_line": 3, "new_str": "const X = 2"},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "old_str and start_line")

	after, _ := os.ReadFile(filepath.Join(mustCwd(t, ctx), "a.go"))
	assert.Equal(t, string(before), string(after), "nothing may be written")
}

// The summary must count what was actually written. Two edits landing in one
// file report 2, not 0.
func TestMultiEdit_SummaryCountsAppliedEdits_Positive(t *testing.T) {
	ctx := multiTree(t, map[string]string{
		"a.go": "one two\n",
		"b.go": "three\n",
	})
	res, err := runMulti(t, ctx, []map[string]any{
		{"path": "a.go", "old_str": "one", "new_str": "ONE"},
		{"path": "a.go", "old_str": "two", "new_str": "TWO"},
		{"path": "b.go", "old_str": "three", "new_str": "THREE"},
	})
	require.NoError(t, err)
	assert.Contains(t, res.Content, "Applied 3 edit(s) across 2 file(s)")
}
