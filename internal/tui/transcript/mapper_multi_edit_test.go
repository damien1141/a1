package transcript_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/damien1141/a1/internal/components"
	"github.com/damien1141/a1/internal/components/block"
	"github.com/damien1141/a1/internal/session"
	"github.com/damien1141/a1/internal/tui/transcript"
)

// multiEditOutput is what runMultiEdit returns for a two-file batch: a summary
// line, then one "Updated <path>." + diff block per file.
const multiEditOutput = `Applied 2 edit(s) across 2 file(s).

Updated internal/a.go.

--- a/a.go
+++ b/a.go
@@ -1,1 +1,3 @@
 package a
+
+// A does things.

Updated internal/b.go.

--- a/b.go
+++ b/b.go
@@ -1,1 +1,3 @@
 package b
+
+// B does things.
`

func multiEditSnapshot() session.Snapshot {
	return session.Snapshot{
		Messages: []session.Message{{
			ID:    "m1",
			Role:  session.RoleAssistant,
			State: session.StateComplete,
			Content: []session.ContentBlock{{
				Type:     session.BlockToolUse,
				ID:       "call_multi",
				Name:     "multi_edit",
				Input:    `{"edits":[{"path":"internal/a.go"},{"path":"internal/b.go"}]}`,
				Complete: true,
			}},
		}},
		Tools: map[string]session.ToolRun{
			"call_multi": {
				ToolUseID: "call_multi",
				Name:      "multi_edit",
				Status:    session.ToolDone,
				Detail:    "2 files",
				Output:    multiEditOutput,
			},
		},
	}
}

// A batch is one row, not N rows: the mapper projects one session item to one
// widget, so multi_edit must land on DiffBlock exactly as edit does.
func TestMapperMultiEditRoutesToDiffBlock(t *testing.T) {
	m := transcript.NewMapper(components.DefaultTheme(), nil, nil)
	entries, _, _ := m.Sync(nil, nil, multiEditSnapshot())
	require.Len(t, entries, 1)
	d, ok := entries[0].(*block.DiffBlock)
	require.True(t, ok, "expected *block.DiffBlock, got %T", entries[0])
	assert.Equal(t, "2 files", d.Path, "the header keeps the file count")
	added, removed := d.Stat()
	assert.Equal(t, 4, added, "the stat sums both files")
	assert.Equal(t, 0, removed)
}

// A re-sync must not rewrite the header: the row is already correct, and a
// patch that dirtied it every frame would defeat the height cache.
func TestMapperMultiEditDetailStableAcrossSync(t *testing.T) {
	m := transcript.NewMapper(components.DefaultTheme(), nil, nil)
	entries, ids, _ := m.Sync(nil, nil, multiEditSnapshot())
	again, _, dirty := m.Sync(entries, ids, multiEditSnapshot())
	assert.Empty(t, dirty, "an unchanged batch does not dirty the row")
	d, ok := again[0].(*block.DiffBlock)
	require.True(t, ok)
	assert.Equal(t, "2 files", d.Path)
}

// A single-file batch reads as that file, the way edit does.
func TestMapperMultiEditSingleFileShowsPath(t *testing.T) {
	snap := multiEditSnapshot()
	run := snap.Tools["call_multi"]
	run.Detail = "internal/a.go"
	run.Output = "Applied 1 edit(s) across 1 file(s).\n\nUpdated internal/a.go.\n\n" +
		"--- a/a.go\n+++ b/a.go\n@@ -1,1 +1,3 @@\n package a\n+\n+// A does things.\n"
	snap.Tools["call_multi"] = run

	m := transcript.NewMapper(components.DefaultTheme(), nil, nil)
	entries, _, _ := m.Sync(nil, nil, snap)
	d, ok := entries[0].(*block.DiffBlock)
	require.True(t, ok)
	assert.Equal(t, "internal/a.go", d.Path)
}