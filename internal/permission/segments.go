package permission

import "strings"

// splitBashSegments splits a command at its top-level separators — `;`,
// `&&`, `||`, `|`, `&`, and newlines — and returns the trimmed segments.
// Empty segments (trailing `;`, doubled separators) are dropped.
//
// Quote and escape handling mirrors hasBashControlSyntax: single quotes
// swallow everything, double quotes swallow everything except escapes, and
// a backslash escapes the next character outside single quotes. Separators
// inside quotes are literal text, never split points.
//
// This is the granularity fix for the allowlist: checkBash refuses the
// allowlist for ANY command with control syntax, so `git status && ls`
// fell through to the risk classifier (a model round-trip) or Ask even
// though both segments are individually allowlisted. Splitting lets every
// segment be classified on its own and the worst verdict win.
//
// The splitter deliberately knows NOTHING about what a segment means —
// substitutions, subshells, and redirects stay inside the segment they
// appear in, and the caller re-runs hasBashControlSyntax on each segment
// to decide whether it is a simple command the lists may judge.
func splitBashSegments(cmd string) []string {
	var (
		segs    []string
		cur     strings.Builder
		inSing  bool
		inDoub  bool
		escaped bool
	)
	flush := func() {
		if s := strings.TrimSpace(cur.String()); s != "" {
			segs = append(segs, s)
		}
		cur.Reset()
	}
	for i := 0; i < len(cmd); i++ {
		c := cmd[i]
		switch {
		case escaped:
			escaped = false
			cur.WriteByte(c)
			continue
		case c == '\\' && !inSing:
			escaped = true
			cur.WriteByte(c)
			continue
		case c == '\'' && !inDoub:
			inSing = !inSing
			cur.WriteByte(c)
			continue
		case c == '"' && !inSing:
			inDoub = !inDoub
			cur.WriteByte(c)
			continue
		case inSing || inDoub:
			cur.WriteByte(c)
			continue
		case c == ';' || c == '\n' || c == '\r' || c == '|' || c == '&':
			// Consume a doubled separator (|| / &&) as one split point.
			if (c == '|' || c == '&') && i+1 < len(cmd) && cmd[i+1] == c {
				i++
			}
			flush()
			continue
		}
		cur.WriteByte(c)
	}
	flush()
	return segs
}
