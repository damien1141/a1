package writetool

import (
	"fmt"
	"strings"
)

// Edit-miss diagnostics.
//
// `edit` used to fail with "old_str not found — ensure it matches exactly", which
// is true and useless: the model knows it meant to match, and gets nothing to act
// on. The recovery was to leave the tool entirely for a shell heredoc, which is
// how a one-character mismatch becomes a 700-character python script in the
// transcript.
//
// A near-miss report costs a few hundred bytes and usually saves the round trip:
// "line 41 has this text but with 8 spaces instead of a tab" is one more call,
// while "not found" is a dead end.

// editMiss describes why an edit did not apply, with something to act on.
type editMiss struct {
	// candidates are plausible nearby occurrences, best first.
	candidates []editCandidate
	// whitespaceOnly reports that the text exists but differs only in
	// indentation — the most common near-miss by far.
	whitespaceOnly bool
}

// editCandidate is one plausible location for a failed old_str.
type editCandidate struct {
	Line int    // 1-based line where the match starts
	Text string // the actual file text at that line (trimmed for display)
	Note string // why this candidate is worth looking at
}

// diagnoseEditMiss explains a failed exact match.
//
// Order of attempts, cheapest and most likely first:
//  1. whitespace-normalised match (leading/trailing per line) — indentation
//     differences are the dominant failure;
//  2. line-window match ignoring all leading whitespace — a re-indent;
//  3. first-line anchor — the model got the surrounding context wrong but the
//     opening line is right, which is enough to point at the right place.
func diagnoseEditMiss(fileStr, oldStr string) editMiss {
	var miss editMiss
	if oldStr == "" {
		return miss
	}
	fileLines := strings.Split(fileStr, "\n")
	oldLines := strings.Split(strings.TrimRight(oldStr, "\n"), "\n")
	if len(oldLines) == 0 {
		return miss
	}

	// 1. Whitespace-normalised: same lines up to leading/trailing space.
	normOld := make([]string, len(oldLines))
	for i, l := range oldLines {
		normOld[i] = strings.TrimSpace(l)
	}
	for i := 0; i+len(oldLines) <= len(fileLines); i++ {
		match := true
		for j := range oldLines {
			if strings.TrimSpace(fileLines[i+j]) != normOld[j] {
				match = false
				break
			}
		}
		if match {
			miss.whitespaceOnly = true
			miss.candidates = append(miss.candidates, editCandidate{
				Line: i + 1,
				Text: strings.TrimSpace(fileLines[i]),
				Note: "same text, different whitespace",
			})
			if len(miss.candidates) >= 3 {
				return miss
			}
		}
	}
	if len(miss.candidates) > 0 {
		return miss
	}

	// 2. First-line anchor: the opening line appears (trimmed) somewhere. Points
	// at the region even when the following lines were guessed wrong.
	anchor := strings.TrimSpace(oldLines[0])
	if anchor == "" {
		return miss
	}
	for i, l := range fileLines {
		if strings.TrimSpace(l) == anchor {
			miss.candidates = append(miss.candidates, editCandidate{
				Line: i + 1,
				Text: strings.TrimSpace(l),
				Note: "first line of old_str appears here",
			})
			if len(miss.candidates) >= 3 {
				break
			}
		}
	}
	return miss
}

// render builds the error text for a failed edit. fuzzy reports whether the
// caller already asked for whitespace-tolerant matching — suggesting it
// again would send the model in a circle.
func (m editMiss) render(path, oldStr string, fuzzy bool) string {
	var b strings.Builder
	if m.whitespaceOnly {
		if fuzzy {
			fmt.Fprintf(&b, "old_str not found in %s, but the same text appears with different "+
				"whitespace. Fuzzy matching is already on and did not match, so the difference "+
				"is beyond leading/trailing space — read the range and copy the exact text.\n", path)
		} else {
			fmt.Fprintf(&b, "old_str not found in %s, but the same text appears with different "+
				"whitespace. Copy the exact indentation from the file (read the range first), "+
				"or set \"fuzzy\": true to match ignoring leading and trailing whitespace.\n", path)
		}
	} else {
		fmt.Fprintf(&b, "old_str not found in %s. It must match the file byte for byte, "+
			"including indentation and blank lines.\n", path)
	}

	if len(m.candidates) > 0 {
		b.WriteString("\nClosest matches:\n")
		for _, c := range m.candidates {
			fmt.Fprintf(&b, "  line %d: %s  (%s)\n", c.Line, clipLine(c.Text, 120), c.Note)
		}
		b.WriteString("\nRead those lines and retry with the exact text, or use " +
			"start_line/end_line to replace a range directly.\n")
		return b.String()
	}

	// Nothing close: help the model narrow down rather than guess again.
	b.WriteString("\nNo close match. Use `search` (mode=grep) to find the exact text " +
		"first, or start_line/end_line to replace a known range.\n")
	first := clipLine(strings.TrimSpace(oldStr), 160)
	if first != "" {
		fmt.Fprintf(&b, "Looking for: %s\n", first)
	}
	return b.String()
}

// ambiguityReport lists where an ambiguous old_str appears, so the next call can
// include enough context without a blind search for the other occurrences.
func ambiguityReport(fileStr, oldStr, path string, count int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "old_str appears %d times in %s. Add surrounding lines to make it unique, "+
		"pass \"replace_all\": true to replace every occurrence, or use start_line/end_line.\n\nOccurrences:\n", count, path)
	lines := strings.Split(fileStr, "\n")
	// Find each occurrence's starting line by walking the byte offsets.
	offset := 0
	found := 0
	for {
		idx := strings.Index(fileStr[offset:], oldStr)
		if idx < 0 || found >= 5 {
			break
		}
		abs := offset + idx
		line := 1 + strings.Count(fileStr[:abs], "\n")
		text := ""
		if line-1 < len(lines) {
			text = strings.TrimSpace(lines[line-1])
		}
		fmt.Fprintf(&b, "  line %d: %s\n", line, clipLine(text, 120))
		found++
		offset = abs + len(oldStr)
	}
	if found < count {
		fmt.Fprintf(&b, "  … and %d more\n", count-found)
	}
	b.WriteString("\nInclude the surrounding lines (or a start_line/end_line range) to disambiguate.")
	return b.String()
}

// regexAmbiguityReport lists where a pattern matched more than once, with
// the same "narrow it or pass replace_all" guidance the literal report gives.
func regexAmbiguityReport(fileStr, path string, matches [][]int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "regex matches %d times in %s. Narrow the pattern (add surrounding "+
		"text) to make it unique, or pass \"replace_all\": true to replace every match.\n\nMatch locations:\n", len(matches), path)
	lines := strings.Split(fileStr, "\n")
	for i, m := range matches {
		if i >= 5 {
			fmt.Fprintf(&b, "  … and %d more\n", len(matches)-i)
			break
		}
		line := 1 + strings.Count(fileStr[:m[0]], "\n")
		text := ""
		if line-1 < len(lines) {
			text = strings.TrimSpace(lines[line-1])
		}
		fmt.Fprintf(&b, "  line %d: %s\n", line, clipLine(text, 120))
	}
	return b.String()
}

// clipLine shortens one line for a diagnostic, rune-safe.
func clipLine(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}

// replacementRange resolves a start_line/end_line edit to a byte range.
//
// Line numbers are 1-based and INCLUSIVE, the convention every editor uses.
// Returns the text that would have been old_str, so the caller can reuse the same
// diff path.
func replacementRange(fileStr string, startLine, endLine int) (string, error) {
	if startLine < 1 {
		return "", fmt.Errorf("start_line must be >= 1 (got %d)", startLine)
	}
	if endLine < startLine {
		return "", fmt.Errorf("end_line (%d) must be >= start_line (%d)", endLine, startLine)
	}
	lines := strings.SplitAfter(fileStr, "\n")
	// SplitAfter yields a trailing empty element when the file ends in a newline.
	if n := len(lines); n > 0 && lines[n-1] == "" {
		lines = lines[:n-1]
	}
	if startLine > len(lines) {
		return "", fmt.Errorf("start_line %d is past the end of the file (%d lines)", startLine, len(lines))
	}
	if endLine > len(lines) {
		endLine = len(lines)
	}
	var b strings.Builder
	for i := startLine - 1; i < endLine; i++ {
		b.WriteString(lines[i])
	}
	return b.String(), nil
}

// findIgnoringWhitespace locates oldStr in fileStr ignoring LEADING AND
// TRAILING whitespace on each line, and returns the file's own text for that
// span.
//
// Returning the file's text matters: replacing with the model's spacing would
// silently reindent the file, turning a "just fix this line" edit into a
// whitespace churn the user never asked for.
//
// Leading AND trailing both, because the whitespace-only miss diagnostic
// (diagnoseEditMiss) compares with TrimSpace on both sides — fuzzy matching
// that tolerated only indentation would fail the very case the diagnostic
// tells the model to retry with fuzzy.
func findIgnoringWhitespace(fileStr, oldStr string) (string, bool) {
	fileLines := strings.SplitAfter(fileStr, "\n")
	oldLines := strings.Split(strings.TrimRight(oldStr, "\n"), "\n")
	if len(oldLines) == 0 || len(oldLines) > len(fileLines) {
		return "", false
	}
	want := make([]string, len(oldLines))
	for i, l := range oldLines {
		want[i] = strings.TrimSpace(l)
	}
	for i := 0; i+len(oldLines) <= len(fileLines); i++ {
		ok := true
		for j := range oldLines {
			line := strings.TrimSuffix(fileLines[i+j], "\n")
			if strings.TrimSpace(line) != want[j] {
				ok = false
				break
			}
		}
		if ok {
			var b strings.Builder
			for j := range oldLines {
				line := fileLines[i+j]
				if j == len(oldLines)-1 {
					// old_str's last line carries no newline (it was split on
					// one), so the span must not consume the file's line break
					// either — replacing it would silently eat the file's
					// trailing newline as a side effect.
					line = strings.TrimSuffix(line, "\n")
				}
				b.WriteString(line)
			}
			return b.String(), true
		}
	}
	return "", false
}
