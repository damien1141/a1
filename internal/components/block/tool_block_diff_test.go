package block_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/damien1141/a1/internal/components"
	"github.com/damien1141/a1/internal/components/block"
	"github.com/damien1141/a1/internal/components/status"
)

// A bash result carrying a unified diff must render through the
// diff-styled path (not the flat dim dump) — Crush #11's gap: edit
// results already render as DiffBlock cards, but `git diff` output from
// bash landed in the generic ToolBlock as plain text.
func TestToolBlockDiffStyledBody(t *testing.T) {
	diffOut := "diff --git a/x.go b/x.go\n--- a/x.go\n+++ b/x.go\n@@ -1,2 +1,2 @@\n-old line\n+new line\n context\n"
	b := &block.ToolBlock{
		Name:     "bash",
		Detail:   "git diff",
		Output:   diffOut,
		Status:   status.ToolDone,
		Expanded: true,
		Theme:    components.DefaultTheme(),
	}
	got := components.SurfaceText(b.Draw(components.DrawContext{
		Max: components.Size{Width: 60, Height: 30},
	}))
	assert.Contains(t, got, "old line")
	assert.Contains(t, got, "new line")
	assert.Contains(t, got, "@@")

	p := &block.ToolBlock{
		Name:     "bash",
		Output:   "all tests passed\n",
		Status:   status.ToolDone,
		Expanded: true,
		Theme:    components.DefaultTheme(),
	}
	gotP := components.SurfaceText(p.Draw(components.DrawContext{
		Max: components.Size{Width: 60, Height: 30},
	}))
	assert.Contains(t, gotP, "all tests passed")
}
