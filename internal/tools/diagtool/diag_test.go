package diagtool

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

// TestParsePositionedLine_Formats_Differential pins the two output shapes vet and
// build actually emit. A parser that only handled one would silently report "clean"
// for the other — the worst failure mode for a verification tool.
func TestParsePositionedLine_Formats_Differential(t *testing.T) {
	cases := []struct {
		line string
		want problem
		ok   bool
	}{
		{"./x.go:12:5: undefined: Foo", problem{"./x.go", 12, 5, "undefined: Foo"}, true},
		{"./x.go:7: unused variable: n", problem{"./x.go", 7, 0, "unused variable: n"}, true},
		// vet prefixes the tool name.
		{
			"vet: ./y.go:3:1: composite literal uses unkeyed fields",
			problem{"./y.go", 3, 1, "composite literal uses unkeyed fields"},
			true,
		},
		// A message containing a colon must not be mis-split as a position.
		{"a.go:1:1: cannot use x (variable of type int) as string", problem{"a.go", 1, 1, "cannot use x (variable of type int) as string"}, true},
		// Package headers and blank lines are not problems.
		{"# example.com/pkg", problem{}, false},
		{"", problem{}, false},
		{"no position here at all", problem{}, false},
	}
	for _, tc := range cases {
		got, ok := parsePositionedLine(tc.line)
		assert.Equal(t, tc.ok, ok, "line %q", tc.line)
		if tc.ok {
			assert.Equal(t, tc.want, got, "line %q", tc.line)
		}
	}
}

// TestParseProblems_StopsAtLimit_Negative: a broken dependency graph can emit
// hundreds of cascading errors, and past a couple of dozen the model is reading
// noise instead of a next step.
func TestParseProblems_StopsAtLimit_Negative(t *testing.T) {
	var out string
	for i := 0; i < 50; i++ {
		out += "a.go:1:1: error\n"
	}
	assert.Len(t, parseProblems(out, 10), 10)
}

// TestRunDiagnostics_CleanModule_Positive: a valid module reports clean.
func TestRunDiagnostics_CleanModule_Positive(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"),
		[]byte("module example.com/ok\n\ngo 1.21\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "ok.go"),
		[]byte("package ok\n\nfunc Add(a, b int) int { return a + b }\n"), 0o644))

	res, err := runDiagnostics(tooldef.WithCwd(context.Background(), dir), json.RawMessage(`{}`))
	require.NoError(t, err)
	assert.Contains(t, res.Content, "clean")
}

// TestRunDiagnostics_TypeErrorIsReported_Positive is the whole point of the tool:
// a broken call site is named with file:line in one round trip.
func TestRunDiagnostics_TypeErrorIsReported_Positive(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"),
		[]byte("module example.com/bad\n\ngo 1.21\n"), 0o644))
	// Undefined identifier — a type error, not a syntax error.
	require.NoError(t, os.WriteFile(filepath.Join(dir, "bad.go"),
		[]byte("package bad\n\nfunc F() int { return undefinedThing }\n"), 0o644))

	res, err := runDiagnostics(tooldef.WithCwd(context.Background(), dir), json.RawMessage(`{"mode":"build"}`))
	require.NoError(t, err)
	assert.Contains(t, res.Content, "bad.go", "the file is named")
	assert.Contains(t, res.Content, "undefined", "the reason is named")
	assert.NotContains(t, res.Content, "clean")
}

// TestRunDiagnostics_NonGoWorkspace_Negative: outside a module the tool says so
// plainly instead of surfacing "cannot find main module" as a code failure.
func TestRunDiagnostics_NonGoWorkspace_Negative(t *testing.T) {
	res, err := runDiagnostics(tooldef.WithCwd(context.Background(), t.TempDir()), json.RawMessage(`{}`))
	require.NoError(t, err)
	assert.Contains(t, res.Content, "no go.mod")
	assert.Contains(t, res.Content, "only understands Go")
}
