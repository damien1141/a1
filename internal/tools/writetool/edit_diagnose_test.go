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

// writeTemp creates a file with the given content and returns its path plus a
// context rooted at the temp dir (so ResolveToCwd lands inside it).
func writeTemp(t *testing.T, content string) (string, context.Context) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "subject.go")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	return path, tooldef.WithCwd(context.Background(), dir)
}

// run drives the edit tool with a JSON payload.
func runEditJSON(t *testing.T, ctx context.Context, v map[string]any) (tooldef.Result, error) {
	t.Helper()
	body, err := json.Marshal(v)
	require.NoError(t, err)
	return runEdit(ctx, body)
}

const sampleFile = `package main

func alpha() {
	println("a")
}

func beta() {
	println("b")
}
`

// TestEdit_WhitespaceMissNamesTheLine_Positive is the friction fix: a
// whitespace-only mismatch must say WHERE, not just that it failed. Before this,
// the only recovery was a shell heredoc.
func TestEdit_WhitespaceMissNamesTheLine_Positive(t *testing.T) {
	path, ctx := writeTemp(t, sampleFile)

	// Wrong indentation: two spaces instead of a tab.
	_, err := runEditJSON(t, ctx, map[string]any{
		"path":    path,
		"old_str": "func alpha() {\n  println(\"a\")\n}",
		"new_str": "func alpha() {\n  println(\"A\")\n}",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "whitespace", "the miss is diagnosed as whitespace")
	assert.Contains(t, err.Error(), "line ", "and it names the line")
	assert.Contains(t, err.Error(), "fuzzy", "and points at the escape hatch")
}

// TestEdit_FuzzyMatchesIgnoringIndent_Positive: the fallback applies, and it
// keeps the FILE's indentation rather than rewriting it to the model's.
func TestEdit_FuzzyMatchesIgnoringIndent_Positive(t *testing.T) {
	content := "func alpha() {\n\tprintln(\"a\")\n}\n"
	path, ctx := writeTemp(t, content)

	_, err := runEditJSON(t, ctx, map[string]any{
		"path":    path,
		"old_str": "func alpha() {\nprintln(\"a\")\n}", // no leading tab
		"new_str": "func alpha() {\n\tprintln(\"A\")\n}",
		"fuzzy":   true,
	})
	require.NoError(t, err, "fuzzy ignores leading whitespace")

	got, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(got), "println(\"A\")")
}

// TestEdit_AmbiguityListsOccurrences_Positive: an ambiguous match reports where
// each occurrence is, so the next call can disambiguate without guessing.
func TestEdit_AmbiguityListsOccurrences_Positive(t *testing.T) {
	path, ctx := writeTemp(t, "a := 1\nb := 2\na := 1\n")

	_, err := runEditJSON(t, ctx, map[string]any{
		"path":    path,
		"old_str": "a := 1",
		"new_str": "a := 9",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "appears 2 times")
	assert.Contains(t, err.Error(), "line 1")
	assert.Contains(t, err.Error(), "line 3")
	assert.Contains(t, err.Error(), "start_line", "offers the range escape hatch")
}

// TestEdit_LineRangeReplaces_Positive: the model already knows where the text is,
// so no string match should be required.
func TestEdit_LineRangeReplaces_Positive(t *testing.T) {
	path, ctx := writeTemp(t, "line one\nline two\nline three\n")

	_, err := runEditJSON(t, ctx, map[string]any{
		"path":       path,
		"start_line": 2,
		"end_line":   2,
		"new_str":    "LINE TWO REPLACED\n",
	})
	require.NoError(t, err)

	got, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "line one\nLINE TWO REPLACED\nline three\n", string(got))
}

// TestEdit_LineRangeRejectsBadBounds_Negative: out-of-range lines are a clear
// error, not a silent partial edit.
func TestEdit_LineRangeRejectsBadBounds_Negative(t *testing.T) {
	path, ctx := writeTemp(t, "only one line\n")

	_, err := runEditJSON(t, ctx, map[string]any{
		"path":       path,
		"start_line": 5,
		"new_str":    "x",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "past the end")

	_, err = runEditJSON(t, ctx, map[string]any{
		"path":       path,
		"start_line": 0,
		"end_line":   1,
		"new_str":    "x",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "must be >= 1")
}

// TestEdit_NoCloseMatchGuidesToSearch_Negative: when nothing is close, the error
// says what to do next instead of inviting another blind guess.
func TestEdit_NoCloseMatchGuidesToSearch_Negative(t *testing.T) {
	path, ctx := writeTemp(t, "completely unrelated content\n")

	_, err := runEditJSON(t, ctx, map[string]any{
		"path":    path,
		"old_str": "nothing like this exists",
		"new_str": "x",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "No close match")
	assert.Contains(t, err.Error(), "search", "points at the tool that finds it")
}

// TestEdit_ExactMatchStillWorks_Negative: the common path is unchanged. A
// diagnostics feature that perturbed the happy path would be a net loss.
func TestEdit_ExactMatchStillWorks_Negative(t *testing.T) {
	path, ctx := writeTemp(t, sampleFile)

	res, err := runEditJSON(t, ctx, map[string]any{
		"path":    path,
		"old_str": "println(\"b\")",
		"new_str": "println(\"B\")",
	})
	require.NoError(t, err)
	assert.Contains(t, res.Content, "Updated")

	got, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(got), "println(\"B\")")
	assert.NotContains(t, string(got), "println(\"b\")")
}

// TestEdit_FuzzyIgnoresTrailingWhitespace_Positive: the whitespace-only
// diagnostic compares with TrimSpace on both sides, so fuzzy must tolerate
// trailing space too. Before, fuzzy ignored leading whitespace only, and this
// exact case failed after the diagnostic suggested retrying with fuzzy.
func TestEdit_FuzzyIgnoresTrailingWhitespace_Positive(t *testing.T) {
	content := "func alpha() {\n\tprintln(\"a\")   \n}\n" // trailing spaces on line 2
	path, ctx := writeTemp(t, content)

	_, err := runEditJSON(t, ctx, map[string]any{
		"path":    path,
		"old_str": "func alpha() {\n\tprintln(\"a\")\n}",
		"new_str": "func alpha() {\n\tprintln(\"A\")\n}",
		"fuzzy":   true,
	})
	require.NoError(t, err)

	got, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "func alpha() {\n\tprintln(\"A\")\n}\n", string(got))
}

// TestEditMissRender_FuzzySetDoesNotSuggestFuzzy: with fuzzy already on, the
// report must not send the model in a circle.
func TestEditMissRender_FuzzySetDoesNotSuggestFuzzy(t *testing.T) {
	miss := editMiss{
		whitespaceOnly: true,
		candidates:     []editCandidate{{Line: 1, Text: "x", Note: "same text, different whitespace"}},
	}
	got := miss.render("f.go", "old", true)
	assert.Contains(t, got, "already on")
	assert.NotContains(t, got, "set \"fuzzy\"")
}
