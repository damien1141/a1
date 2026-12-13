package block

import (
	"strings"

	"github.com/pulseaiclub/xui"

	"github.com/damien1141/a1/internal/components"
	"github.com/damien1141/a1/internal/util"
)

// Diff rendering for tool output that IS a unified diff (Crush #11).
//
// The interactive diff review lives in the editor's diffpane overlay;
// this is the transcript-side 80/20: when a tool result carries diff
// text, style its lines inline (+ mint, − red, @@ teal, headers bold)
// instead of dumping plain text. Detection is util.IsUnifiedDiff,
// memoized per block; styling is pure so it is directly testable.

// renderDiffBody renders unified-diff text as styled wrapped lines.
func renderDiffBody(out string, th components.Theme, bodyW int, method xui.WidthMethod) []components.RichLine {
	var lines []components.RichLine
	for _, line := range strings.Split(out, "\n") {
		lines = append(lines, components.WrapSpans([]components.Span{
			{Text: line, Style: diffLineStyle(line, th)},
		}, bodyW, method)...)
	}
	return lines
}

// diffLineStyle picks the style for one diff line. Order matters:
// file headers start with "-" or "+" too, so they are checked first.
func diffLineStyle(line string, th components.Theme) xui.Style {
	switch {
	case strings.HasPrefix(line, "diff --git "),
		strings.HasPrefix(line, "--- "),
		strings.HasPrefix(line, "+++ "):
		return th.Title
	case strings.HasPrefix(line, "+"):
		return th.Success
	case strings.HasPrefix(line, "-"):
		return th.Destructive
	case strings.HasPrefix(line, "@@"):
		return th.Accent
	default:
		return th.Foreground
	}
}

// toolBlockIsDiff memoizes diff detection per block instance (Draw runs
// on every repaint).
func (toolBlock *ToolBlock) detectDiff() bool {
	if !toolBlock.diffChecked {
		toolBlock.diffIsDiff = util.IsUnifiedDiff(toolBlock.escapedOutput)
		toolBlock.diffChecked = true
	}
	return toolBlock.diffIsDiff
}
