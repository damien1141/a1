package writetool

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// --- regex mode: sed's expressiveness under the edit tool's discipline —
// one match unless replace_all, diffed output, literal replacement text.

func TestEditRegexReplacesPattern(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "v.txt")
	require.NoError(t, os.WriteFile(path, []byte("version = v1.2\nname = x\n"), 0o644))

	raw, err := json.Marshal(editInput{Path: path, OldStr: `v\d+\.\d+`, NewStr: "v2.0", Regex: true})
	require.NoError(t, err)
	res, err := EditTool().Run(t.Context(), raw)
	require.NoError(t, err)
	require.Contains(t, res.Content, "Updated")

	got, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, "version = v2.0\nname = x\n", string(got))
}

func TestEditRegexUniquenessAndReplaceAll(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "dup.txt")
	require.NoError(t, os.WriteFile(path, []byte("foo 1\nbar\nfoo 2\n"), 0o644))

	// Two matches without replace_all: refused, naming both locations.
	raw, _ := json.Marshal(editInput{Path: path, OldStr: `foo \d`, NewStr: "baz", Regex: true})
	_, err := EditTool().Run(t.Context(), raw)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "matches 2 times")
	assert.Contains(t, err.Error(), "line 1")
	assert.Contains(t, err.Error(), "line 3")
	assert.Contains(t, err.Error(), "replace_all")

	// With replace_all: every match goes.
	raw, _ = json.Marshal(editInput{Path: path, OldStr: `foo \d`, NewStr: "baz", Regex: true, ReplaceAll: true})
	_, err = EditTool().Run(t.Context(), raw)
	require.NoError(t, err)
	got, _ := os.ReadFile(path)
	require.Equal(t, "baz\nbar\nbaz\n", string(got))
}

func TestEditRegexInvalidPattern(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "x.txt")
	require.NoError(t, os.WriteFile(path, []byte("abc\n"), 0o644))

	raw, _ := json.Marshal(editInput{Path: path, OldStr: "([a-z", NewStr: "y", Regex: true})
	_, err := EditTool().Run(t.Context(), raw)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid")
	assert.Contains(t, err.Error(), "escape the metacharacters", "the error teaches the fix")
}

func TestEditRegexNoMatchSuggestsLiteral(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "x.txt")
	require.NoError(t, os.WriteFile(path, []byte("price: 10.00\n"), 0o644))

	raw, _ := json.Marshal(editInput{Path: path, OldStr: "999+", NewStr: "0", Regex: true})
	_, err := EditTool().Run(t.Context(), raw)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no match")
	assert.Contains(t, err.Error(), "drop regex:true", "the error teaches the fix")
}

func TestEditRegexNewStrStaysLiteral(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "x.txt")
	require.NoError(t, os.WriteFile(path, []byte("aaa\n"), 0o644))

	// $1 in new_str must NOT be expanded by regexp replacement semantics:
	// the replacement is spliced manually, verbatim.
	raw, _ := json.Marshal(editInput{Path: path, OldStr: "aaa", NewStr: "$1-keep", Regex: true})
	_, err := EditTool().Run(t.Context(), raw)
	require.NoError(t, err)
	got, _ := os.ReadFile(path)
	require.Equal(t, "$1-keep\n", string(got))
}

func TestEditRegexValidation(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "x.txt")
	require.NoError(t, os.WriteFile(path, []byte("aaa\n"), 0o644))

	cases := []editInput{
		{Path: path, OldStr: "a+", NewStr: "b", Regex: true, StartLine: 1},
		{Path: path, OldStr: "a+", NewStr: "b", Regex: true, Fuzzy: true},
	}
	for i, in := range cases {
		raw, _ := json.Marshal(in)
		_, err := EditTool().Run(t.Context(), raw)
		require.Error(t, err, "case %d should be rejected", i)
		assert.Contains(t, err.Error(), "mutually exclusive")
	}
}

// --- append mode: echo >> semantics under the guard and the diff.

func TestWriteAppend(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "log.txt")
	require.NoError(t, os.WriteFile(path, []byte("line1\nline2\n"), 0o644))

	tool := WriteTool()
	b, _ := json.Marshal(map[string]any{"mode": "append", "path": path, "new_str": "line3\n"})
	res, err := tool.Run(t.Context(), b)
	require.NoError(t, err)
	require.Contains(t, res.Content, "Updated")

	got, _ := os.ReadFile(path)
	require.Equal(t, "line1\nline2\nline3\n", string(got))
}

func TestWriteAppendInsertsSeparatingNewline(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "x.txt")
	require.NoError(t, os.WriteFile(path, []byte("no trailing newline"), 0o644))

	tool := WriteTool()
	b, _ := json.Marshal(map[string]any{"mode": "append", "path": path, "new_str": "added\n"})
	_, err := tool.Run(t.Context(), b)
	require.NoError(t, err)

	got, _ := os.ReadFile(path)
	require.Equal(t, "no trailing newline\nadded\n", string(got), "append must never glue onto the last line")
}

func TestWriteAppendCreatesMissingFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "new.txt")

	tool := WriteTool()
	b, _ := json.Marshal(map[string]any{"mode": "append", "path": path, "new_str": "created\n"})
	res, err := tool.Run(t.Context(), b)
	require.NoError(t, err)
	require.Contains(t, res.Content, "Created")

	got, _ := os.ReadFile(path)
	require.Equal(t, "created\n", string(got))
}

func TestWriteAppendValidation(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "x.txt")
	require.NoError(t, os.WriteFile(path, []byte("a\n"), 0o644))

	tool := WriteTool()
	cases := []map[string]any{
		{"mode": "append", "path": path, "new_str": "x", "old_str": "a"},
		{"mode": "append", "path": path, "new_str": ""},
		{"mode": "append", "path": path, "new_str": "x", "regex": true},
		{"mode": "append", "path": path, "new_str": "x", "replace_all": true},
	}
	for i, tc := range cases {
		b, _ := json.Marshal(tc)
		_, err := tool.Run(t.Context(), b)
		require.Error(t, err, "case %d should be rejected", i)
		assert.Contains(t, err.Error(), "append")
	}
}

// --- batch surface carries the new modes too (shared applyEdit).

func TestMultiEditRegexAndAppend(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.txt")
	b := filepath.Join(dir, "b.txt")
	require.NoError(t, os.WriteFile(a, []byte("x = 1\n"), 0o644))
	require.NoError(t, os.WriteFile(b, []byte("tail\n"), 0o644))

	raw, _ := json.Marshal(map[string]any{"edits": []map[string]any{
		{"path": a, "old_str": `x = \d`, "new_str": "x = 2", "regex": true},
		{"path": b, "new_str": "appended\n", "append": true},
	}})
	res, err := MultiEditTool().Run(t.Context(), raw)
	require.NoError(t, err)
	require.Contains(t, res.Content, "Applied")

	gotA, _ := os.ReadFile(a)
	require.Equal(t, "x = 2\n", string(gotA))
	gotB, _ := os.ReadFile(b)
	require.Equal(t, "tail\nappended\n", string(gotB))
}

// --- CRLF fidelity: a surgical edit must not convert the file's line
// endings as a side effect (the old behaviour silently rewrote whole files).

func TestEditCRLFPreserved(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "crlf.txt")
	require.NoError(t, os.WriteFile(path, []byte("a\r\nb\r\nc\r\n"), 0o644))

	tool := WriteTool()
	b, _ := json.Marshal(map[string]any{"mode": "edit", "path": path, "old_str": "b", "new_str": "B"})
	_, err := tool.Run(t.Context(), b)
	require.NoError(t, err)

	got, _ := os.ReadFile(path)
	require.Equal(t, "a\r\nB\r\nc\r\n", string(got), "a surgical edit must not convert line endings")
}

func TestMultiEditCRLFPreserved(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "crlf.txt")
	require.NoError(t, os.WriteFile(path, []byte("a\r\nb\r\nc\r\n"), 0o644))

	raw, _ := json.Marshal(map[string]any{"edits": []map[string]any{
		{"path": path, "old_str": "b", "new_str": "B"},
	}})
	_, err := MultiEditTool().Run(t.Context(), raw)
	require.NoError(t, err)

	got, _ := os.ReadFile(path)
	require.Equal(t, "a\r\nB\r\nc\r\n", string(got))
}
