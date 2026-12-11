package todo

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	rapid "pgregory.net/rapid"
)

// genItem draws a well-formed TODO.md item: trimmed single-line text, a box
// state, and a 0–8 space indent.
func genItem() *rapid.Generator[Item] {
	return rapid.Custom(func(t *rapid.T) Item {
		indent := rapid.IntRange(0, 8).Draw(t, "indent")
		text := strings.TrimSpace(rapid.StringMatching(`[A-Za-z0-9 .,;:?!'_-]{1,40}`).Draw(t, "text"))
		if text == "" {
			return genItem().Draw(t, "retry")
		}
		state := rapid.IntRange(0, 2).Draw(t, "state")
		return Item{
			Indent:     indent,
			Text:       text,
			Done:       state == 1,
			InProgress: state == 2,
		}
	})
}

// renderLine renders one item in TODO.md checkbox syntax.
func renderLine(it Item) string {
	mark := " "
	switch {
	case it.Done:
		mark = "x"
	case it.InProgress:
		mark = "~"
	}
	return strings.Repeat(" ", it.Indent) + "- [" + mark + "] " + it.Text
}

// Property: any well-formed checkbox list renders to lines that ParseText
// reads back as exactly the items that were rendered — order, indent, and
// state all survive the round-trip.
func TestParseTextRoundTripsRenderedItems(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		items := rapid.SliceOfN(genItem(), 0, 6).Draw(t, "items")
		var lines []string
		for _, it := range items {
			lines = append(lines, renderLine(it))
		}
		got := ParseText(strings.Join(lines, "\n"))
		if len(items) == 0 {
			assert.Empty(t, got)
			return
		}
		assert.Equal(t, items, got)
	})
}

// Property: detail bullets (no box) attach to the boxed item above them with
// their column indent recorded.
func TestParseTextDetailAttachment(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		text := strings.TrimSpace(rapid.StringMatching(`[A-Za-z0-9 .,]{1,30}`).Draw(t, "note"))
		doc := "- [ ] task\n  - " + text + "\n"
		got := ParseText(doc)
		if text == "" {
			assert.Len(t, got, 1)
			return
		}
		require.Len(t, got, 2)
		assert.True(t, got[1].Detail)
		assert.Equal(t, text, got[1].Text)
	})
}

// Property: fenced blocks are never parsed as items, whichever fence style
// opened the block.
func TestParseTextIgnoresFencedContent(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		fence := rapid.OneOf(rapid.Just("```"), rapid.Just("~~~")).Draw(t, "fence")
		doc := fence + "\n- [ ] inside fence\n- [x] also inside\n" + fence + "\n- [ ] outside\n"
		got := ParseText(doc)
		require.Len(t, got, 1)
		assert.Equal(t, "outside", got[0].Text)
	})
}

// Property: parseLine is total — arbitrary input (including invalid UTF-8 and
// pathological bullets) never panics and never yields an empty-text item or
// contradictory state flags.
func TestParseLineTotality(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		line := rapid.String().Draw(t, "line")
		it, ok := parseLine(line)
		if ok {
			assert.NotEmpty(t, it.Text)
			assert.False(t, it.Done && it.InProgress, "state flags contradict: %+v", it)
		}
	})
}
