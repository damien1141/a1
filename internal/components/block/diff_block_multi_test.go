package block_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/damien1141/a1/internal/components"
	"github.com/damien1141/a1/internal/components/block"
	"github.com/damien1141/a1/internal/components/status"
)

// A multi_edit batch carries one "Updated <path>." + diff block per file. The
// row must still read as one card: the header stat is the SUM across files, and
// every file's changes stay visible in the body with its own path.
const multiDiff = `Applied 2 edit(s) across 2 file(s).

Updated a.go.

--- a/a.go
+++ b/a.go
@@ -1,2 +1,3 @@
 package a
+
+// A does things.
 func A() {}

Updated b.go.

--- a/b.go
+++ b/b.go
@@ -10,2 +10,3 @@
 func B() {
+	helper()
 }
`

func TestDiffBlockMultiFileStatSumsEveryFile(t *testing.T) {
	d := &block.DiffBlock{Path: "2 files", Diff: multiDiff}
	added, removed := d.Stat()
	assert.Equal(t, 3, added, "two additions in a.go, one in b.go")
	assert.Equal(t, 0, removed)
}

func TestDiffBlockMultiFileShowsEveryPath(t *testing.T) {
	d := &block.DiffBlock{
		Path:     "2 files",
		Diff:     multiDiff,
		Status:   status.ToolDone,
		Expanded: true,
		Theme:    components.DefaultTheme(),
	}
	s := d.Draw(components.DrawContext{Max: components.Size{Width: 60, Height: 40}})
	got := components.SurfaceText(s)
	assert.Contains(t, got, "Updated a.go.")
	assert.Contains(t, got, "Updated b.go.")
	assert.Contains(t, got, "+ // A does things.")
	// The gutter is fixed-width, so the marker and text are separate cells.
	assert.Contains(t, got, "helper()", "the second file's addition is rendered too")
}

// The header keeps the count, not the first path: a batch is not one file, and
// claiming it is would be the one lie the row cannot afford.
func TestDiffBlockMultiFileHeaderKeepsCount(t *testing.T) {
	d := &block.DiffBlock{
		Path:     "2 files",
		Diff:     multiDiff,
		Status:   status.ToolDone,
		Expanded: false,
		Theme:    components.DefaultTheme(),
	}
	s := d.Draw(components.DrawContext{Max: components.Size{Width: 60, Height: 40}})
	got := components.SurfaceText(s)
	require.Contains(t, got, "2 files")
	assert.NotContains(t, got, "Updated a.go.", "collapsed hides the body")
}