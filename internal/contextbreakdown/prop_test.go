package contextbreakdown

import (
	"testing"

	"github.com/stretchr/testify/assert"
	rapid "pgregory.net/rapid"
)

// Property: estimateTokens is exactly ceil(n / BytesPerToken): monotone,
// never negative, and pinned to the arithmetic definition.
func TestEstimateTokensIsCeilRatio(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		n := rapid.IntRange(0, 1<<30).Draw(t, "n")
		got := estimateTokens(n)
		assert.Equal(t, (n+BytesPerToken-1)/BytesPerToken, got)
		assert.GreaterOrEqual(t, got*BytesPerToken, n, "token estimate must cover n bytes")
		assert.Less(t, (got-1)*BytesPerToken, n, "one token less must not cover n bytes")
	})
}

func TestEstimateTokensMonotone(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		a := rapid.IntRange(0, 1<<20).Draw(t, "a")
		b := a + rapid.IntRange(0, 1<<20).Draw(t, "delta")
		assert.LessOrEqual(t, estimateTokens(a), estimateTokens(b), "more bytes cannot estimate fewer tokens")
	})
}

// Property: Total sums exactly the categories without a Note (deferred
// schema bytes stay out), and UsedPercent is floored at 0 and capped at 999,
// returning 0 when the window is unknown.
func TestBreakdownInvariants(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		cats := rapid.SliceOfN(rapid.Custom(func(t *rapid.T) Category {
			note := ""
			if rapid.IntRange(0, 3).Draw(t, "noteFlag") == 0 {
				note = "deferred"
			}
			return Category{
				Name:   "cat",
				Tokens: rapid.IntRange(0, 1<<20).Draw(t, "tokens"),
				Note:   note,
			}
		}), 0, 8).Draw(t, "cats")
		b := Breakdown{Categories: cats}

		want := 0
		for _, c := range cats {
			if c.Note == "" {
				want += c.Tokens
			}
		}
		assert.Equal(t, want, b.Total())

		b.ContextWindow = rapid.IntRange(-10, 1<<24).Draw(t, "window")
		pct := b.UsedPercent()
		assert.GreaterOrEqual(t, pct, 0)
		assert.LessOrEqual(t, pct, 999)
		if b.ContextWindow <= 0 {
			assert.Equal(t, 0, pct)
		}
	})
}
