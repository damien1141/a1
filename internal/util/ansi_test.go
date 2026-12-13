package util

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEscapeControlCharsFastPath(t *testing.T) {
	// Truly clean text (no C0/DEL/tab) is returned as-is — one scan, no
	// rebuild. Tab is NOT fast-path: it transforms to spaces.
	clean := "line one\nline two ✓ ok"
	assert.Equal(t, clean, EscapeControlChars(clean))
}

func TestEscapeControlCharsEscapes(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"ESC injection", "hi\x1b[2Jbye", "hi␛[2Jbye"},
		{"CR hides line", "first\rsecond", "first␍second"},
		{"NUL swallowed", "a\x00b", "a␀b"},
		{"DEL", "x\x7fy", "x␡y"},
		{"all C0 except LF/HT", "\x01\x02\x03\x04\x05\x06\x07\x08\x0b\x0c\x0e\x0f\x10\x11\x12\x13\x14\x15\x16\x17\x18\x19\x1a\x1c\x1d\x1e\x1f",
			"␁␂␃␄␅␆␇␈␋␌␎␏␐␑␒␓␔␕␖␗␘␙␚␜␝␞␟"},
		{"newline kept", "a\nb", "a\nb"},
		{"tab becomes four spaces", "a\tb", "a    b"},
		{"CRLF keeps LF, escapes CR", "a\r\nb", "a␍\nb"},
		{"UTF-8 preserved", "héllo 世界 ✓", "héllo 世界 ✓"},
		{"mixed", "\x1b[0m\x1b[31mred\x1b[0m\nnext\x00line", "␛[0m␛[31mred␛[0m\nnext␀line"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			assert.Equal(t, c.want, EscapeControlChars(c.in))
		})
	}
}

func TestEscapeControlCharsNoControlPicturesLeak(t *testing.T) {
	// The escaped output must itself contain no raw control chars
	// (except newline) — that is the whole contract.
	raw := "\x00\x01\x02\x1b\x7f\t\nok"
	out := EscapeControlChars(raw)
	for _, r := range out {
		assert.True(t, r == '\n' || r >= 0x20,
			"escaped output must be control-free, got %q", r)
	}
	assert.True(t, strings.Contains(out, "␛"), "ESC must become a visible picture")
	assert.True(t, strings.Contains(out, "␡"), "DEL must become the delete symbol")
}

func TestEscapeControlCharsLargeOutput(t *testing.T) {
	// 1MB of text with a single ESC: fast path must stay fast (one scan),
	// and the slow path must not corrupt the rest.
	big := strings.Repeat("x", 1_000_000)
	out := EscapeControlChars(big)
	assert.Equal(t, big, out, "clean big text passes through")

	bigEsc := strings.Repeat("y", 500_000) + "\x1b[2J" + strings.Repeat("z", 500_000)
	out = EscapeControlChars(bigEsc)
	require.Len(t, out, 500_000+len("␛[2J")+500_000)
	assert.Contains(t, out, "␛[2J")
}
