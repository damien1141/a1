package util

import (
	"strings"
	"unicode/utf8"
)

// EscapeControlChars makes raw tool output safe to render: C0 control
// characters become their Unicode Control Pictures (U+2400–U+241F) and DEL
// becomes ␡ (U+2421, SYMBOL FOR DELETE). A stray ESC (0x1B) in bash output
// can no longer repaint the screen, CR can no longer hide lines, and NUL
// can no longer swallow glyphs. Newlines are kept (multi-line output stays
// multi-line); tabs become four spaces — raw tabs expand to tab-stops and
// desync the cell renderer (the same rule sanitizeComposerText applies to
// input).
//
// Ported in shape from Crush's ansiext.Escape; the difference is deliberate:
// Crush replaces every C0 char including \n and \t (its contexts are
// single-line), while a1's tool bodies are multi-line.
//
// Display-only: never apply this to stored or copied text — the raw output
// is the source of truth.
func EscapeControlChars(s string) string {
	if !strings.ContainsFunc(s, isUnsafeControl) {
		return s
	}
	var b strings.Builder
	b.Grow(len(s) + 16)
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == '\n':
			b.WriteByte('\n')
			i++
		case c == '\t':
			b.WriteString("    ")
			i++
		case c < 0x20:
			b.WriteRune(rune(c) + 0x2400)
			i++
		case c == 0x7f:
			b.WriteRune('\u2421')
			i++
		default:
			// Control chars are all < 0x80; anything else is a full
			// UTF-8 rune (or an invalid byte, copied verbatim).
			_, size := utf8.DecodeRuneInString(s[i:])
			b.WriteString(s[i : i+size])
			i += size
		}
	}
	return b.String()
}

func isUnsafeControl(r rune) bool {
	return (r < 0x20 && r != '\n') || r == '\t' || r == 0x7f
}
