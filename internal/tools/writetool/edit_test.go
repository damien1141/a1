package writetool

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRunEditReplacesText(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.txt")
	original := "alpha\nbeta\ngamma"
	require.NoError(t, os.WriteFile(path, []byte(original), 0o644))

	tool := EditTool()
	raw, err := json.Marshal(editInput{
		Path:   path,
		OldStr: "beta",
		NewStr: "BETA",
	})
	require.NoError(t, err)

	res, err := tool.Run(t.Context(), raw)
	require.NoError(t, err)
	require.Contains(t, res.Content, "Updated")
	require.Contains(t, res.Content, "-beta", "the diff shows the removed line")
	require.Contains(t, res.Content, "+BETA", "the diff shows the added line")
	require.NotContains(t, res.Content, "@file ", "no stale hash anchor")

	got, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, "alpha\nBETA\ngamma", string(got))
}

func TestRunEditFailsOnMissing(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.txt")
	require.NoError(t, os.WriteFile(path, []byte("alpha\nbeta\ngamma"), 0o644))

	tool := EditTool()
	raw, err := json.Marshal(editInput{
		Path:   path,
		OldStr: "delta",
		NewStr: "DELTA",
	})
	require.NoError(t, err)

	_, err = tool.Run(t.Context(), raw)
	require.Error(t, err)
	require.Contains(t, err.Error(), "old_str not found")
}

func TestRunEditFailsOnMultipleMatches(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.txt")
	require.NoError(t, os.WriteFile(path, []byte("alpha\nbeta\nalpha"), 0o644))

	tool := EditTool()
	raw, err := json.Marshal(editInput{
		Path:   path,
		OldStr: "alpha",
		NewStr: "ALPHA",
	})
	require.NoError(t, err)

	_, err = tool.Run(t.Context(), raw)
	require.Error(t, err)
	require.Contains(t, err.Error(), "appears 2 times")
	require.Contains(t, err.Error(), "replace_all", "the ambiguity error points at the escape hatch")
}

func TestRunEditDeletesText(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.txt")
	require.NoError(t, os.WriteFile(path, []byte("alpha\nbeta\ngamma"), 0o644))

	tool := EditTool()
	raw, err := json.Marshal(editInput{
		Path:   path,
		OldStr: "beta\n",
		NewStr: "",
	})
	require.NoError(t, err)

	_, err = tool.Run(t.Context(), raw)
	require.NoError(t, err)

	got, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, "alpha\ngamma", string(got))
}

func TestRunEditReplaceAllReplacesEveryOccurrence(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.txt")
	require.NoError(t, os.WriteFile(path, []byte("a := 1\nb := 2\na := 1\na := 3\n"), 0o644))

	tool := EditTool()
	raw, err := json.Marshal(map[string]any{
		"path":        path,
		"old_str":     "a := 1",
		"new_str":     "a := 9",
		"replace_all": true,
	})
	require.NoError(t, err)

	res, err := tool.Run(t.Context(), raw)
	require.NoError(t, err)
	require.Contains(t, res.Content, "Updated")

	got, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, "a := 9\nb := 2\na := 9\na := 3\n", string(got))
}

func TestRunEditRejectsOldStrAndRange(t *testing.T) {
	// edit used to let the range win silently, ignoring old_str. multi_edit
	// already rejected the combination; both surfaces share one validator now.
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.txt")
	require.NoError(t, os.WriteFile(path, []byte("alpha\nbeta\n"), 0o644))

	tool := EditTool()
	raw, err := json.Marshal(map[string]any{
		"path":       path,
		"old_str":    "beta",
		"start_line": 2,
		"end_line":   2,
		"new_str":    "BETA",
	})
	require.NoError(t, err)

	_, err = tool.Run(t.Context(), raw)
	require.Error(t, err)
	require.Contains(t, err.Error(), "mutually exclusive")

	got, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, "alpha\nbeta\n", string(got), "nothing may be written")
}

func TestRunEditRangeWithoutNewStrRejected(t *testing.T) {
	// Before: an empty new_str on a range silently DELETED the range. An empty
	// new_str means delete for old_str edits, but a range with no replacement
	// is a payload bug — multi_edit rejected it; edit must too.
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.txt")
	require.NoError(t, os.WriteFile(path, []byte("alpha\nbeta\n"), 0o644))

	tool := EditTool()
	raw, err := json.Marshal(map[string]any{
		"path":       path,
		"start_line": 2,
		"end_line":   2,
	})
	require.NoError(t, err)

	_, err = tool.Run(t.Context(), raw)
	require.Error(t, err)
	require.Contains(t, err.Error(), "missing new_str")

	got, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, "alpha\nbeta\n", string(got), "the range must not be deleted")
}

func TestRunEditRejectsNegativeLine(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.txt")
	require.NoError(t, os.WriteFile(path, []byte("alpha\n"), 0o644))

	tool := EditTool()
	raw, err := json.Marshal(editInput{Path: path, StartLine: -1, NewStr: "x"})
	require.NoError(t, err)

	_, err = tool.Run(t.Context(), raw)
	require.Error(t, err)
	require.Contains(t, err.Error(), "must be >= 1")
}
