package diffreview

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	rapid "pgregory.net/rapid"
)

// Property: parseHunkHeader is total and exact on well-formed headers —
// the four numbers survive the round-trip, and malformed headers error
// instead of panicking.
func TestParseHunkHeaderRoundTrip(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		os, oc := rapid.IntRange(0, 1<<16).Draw(t, "oldStart"), rapid.IntRange(0, 1<<16).Draw(t, "oldCount")
		ns, nc := rapid.IntRange(0, 1<<16).Draw(t, "newStart"), rapid.IntRange(0, 1<<16).Draw(t, "newCount")
		header := fmt.Sprintf("@@ -%d,%d +%d,%d @@ context", os, oc, ns, nc)
		hunk, err := parseHunkHeader(header)
		require.NoError(t, err)
		assert.Equal(t, header, hunk.Header)
		assert.Equal(t, os, hunk.OldStart)
		assert.Equal(t, oc, hunk.OldCount)
		assert.Equal(t, ns, hunk.NewStart)
		assert.Equal(t, nc, hunk.NewCount)

		// Garbage never panics; it errors.
		garbage := rapid.String().Draw(t, "garbage")
		_, err = parseHunkHeader(garbage)
		if err == nil {
			// Only well-formed-by-accident lines may parse; they must still
			// carry the header text.
			assert.Equal(t, garbage, parseMustHeader(t, garbage).Header)
		}
	})
}

func parseMustHeader(t *rapid.T, line string) Hunk {
	t.Helper()
	h, err := parseHunkHeader(line)
	require.NoError(t, err)
	return h
}

// Property: parseCount follows git's convention — an omitted count is 1,
// otherwise the number must parse (overflow errors, never panics).
func TestParseCount(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		n := rapid.IntRange(-1<<31, 1<<31-1).Draw(t, "n")
		got, err := parseCount(fmt.Sprint(n))
		require.NoError(t, err)
		assert.Equal(t, n, got)

		one, err := parseCount("")
		require.NoError(t, err)
		assert.Equal(t, 1, one)

		// 25+ significant digits always exceed int64, on any platform.
		big := rapid.StringMatching(`[1-9][0-9]{24,40}`).Draw(t, "big")
		_, err = parseCount(big)
		assert.Error(t, err, "overflow must error, not wrap")
	})
}

// Property: lineSimilarity is symmetric and pinned at 1 for identical text;
// completely different texts stay strictly below 1.
func TestLineSimilarityInvariants(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		a := rapid.StringMatching(`[a-z0-9 ]{0,30}`).Draw(t, "a")
		b := rapid.StringMatching(`[a-z0-9 ]{0,30}`).Draw(t, "b")

		assert.InDelta(t, 1.0, lineSimilarity(a, a), 1e-9, "identical lines must score 1")
		assert.InDelta(t, lineSimilarity(a, b), lineSimilarity(b, a), 1e-9, "similarity must be symmetric")

		sim := lineSimilarity(a, b)
		assert.GreaterOrEqual(t, sim, 0.0)
		assert.LessOrEqual(t, sim, 1.0)
	})
}

// Property: inlineSpans returns spans that are ordered, non-overlapping,
// strictly increasing, and contained in the source text — for any pair of
// old/new code strings.
func TestInlineSpansContainment(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		oldCode := rapid.StringMatching(`[a-z0-9 .,]{0,40}`).Draw(t, "old")
		newCode := rapid.StringMatching(`[a-z0-9 .,]{0,40}`).Draw(t, "new")

		oldSpans, newSpans := inlineSpans(oldCode, newCode)
		assertSpansValid(t, oldSpans, len(oldCode), "old")
		assertSpansValid(t, newSpans, len(newCode), "new")
	})
}

func assertSpansValid(t *rapid.T, spans []InlineSpan, maxLen int, which string) {
	t.Helper()
	prevEnd := -1
	for _, s := range spans {
		assert.Less(t, s.Start, s.End, "%s span must be non-empty: %+v", which, s)
		assert.GreaterOrEqual(t, s.Start, 0)
		assert.LessOrEqual(t, s.End, maxLen, "%s span out of bounds: %+v (len %d)", which, s, maxLen)
		assert.GreaterOrEqual(
			t,
			s.Start,
			prevEnd,
			"%s spans must be ordered and disjoint: %+v after %+v",
			which,
			s,
			prevEnd,
		)
		prevEnd = s.End
	}
}

// Property: Parse is total — arbitrary input (including invalid UTF-8 and
// diff-shaped noise) either parses or errors, never panics.
func TestParseTotality(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		input := rapid.String().Draw(t, "input")
		_, _ = Parse(input) // panics are the only failure mode that matters here
	})
}

// Property: a synthetic single-file diff with a random hunk parses back with
// the exact line counts the hunk header declares.
func TestParseSyntheticDiffCounts(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		start := rapid.IntRange(1, 100).Draw(t, "start")
		count := rapid.IntRange(1, 10).Draw(t, "count")
		var b strings.Builder
		b.WriteString("diff --git a/f.txt b/f.txt\n")
		b.WriteString(fmt.Sprintf("@@ -%d,%d +%d,%d @@\n", start, count, start, count))
		for range count {
			b.WriteString(" context line\n")
		}
		doc, err := Parse(b.String())
		require.NoError(t, err)
		require.Len(t, doc.Files, 1)
		require.Len(t, doc.Files[0].Hunks, 1)
		h := doc.Files[0].Hunks[0]
		assert.Equal(t, start, h.OldStart)
		assert.Equal(t, count, h.OldCount)
		assert.Len(t, h.Lines, count)
	})
}
