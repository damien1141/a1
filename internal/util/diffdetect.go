package util

import "strings"

// Diff detection for tool output (port of Crush's internal/diffdetect).
//
// When a tool result carries a unified diff — `git diff` output, a patch
// file, an edit report — the TUI can render it line-styled instead of as
// plain text. Detection is marker-scanning only: no parsing, no
// interpretation, cheap enough to run once per block (memoized).

// DiffSignal describes which unified-diff markers were found while
// scanning text.
type DiffSignal struct {
	HasHunk       bool
	HasFileHeader bool
	HasGitHeader  bool
}

// InspectDiff scans content for unified-diff markers.
func InspectDiff(content string) DiffSignal {
	var signal DiffSignal
	for line := range strings.SplitSeq(content, "\n") {
		if strings.HasPrefix(line, "@@") {
			signal.HasHunk = true
		}
		if strings.HasPrefix(line, "--- ") || strings.HasPrefix(line, "+++ ") {
			signal.HasFileHeader = true
		}
		if strings.HasPrefix(line, "diff --git ") {
			signal.HasGitHeader = true
		}
	}
	return signal
}

// IsUnifiedDiff reports whether content appears to be a unified diff.
// Two marker classes must co-occur — a lone "@@" in prose or a markdown
// "---" rule (no trailing space) must not trigger it.
func IsUnifiedDiff(content string) bool {
	signal := InspectDiff(content)
	if signal.HasGitHeader && signal.HasFileHeader {
		return true
	}
	return signal.HasHunk && signal.HasFileHeader
}
