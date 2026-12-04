package vector

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestBudget_UnderCapIsUntouched(t *testing.T) {
	text := "a\nb\nc"
	got, cut := Budget(text, 100)
	assert.Equal(t, text, got)
	assert.False(t, cut)
}

func TestBudget_ZeroMeansNoCap(t *testing.T) {
	text := strings.Repeat("x\n", 1000)
	got, cut := Budget(text, 0)
	assert.Equal(t, text, got)
	assert.False(t, cut, "0 disables the cap rather than cutting everything")
}

func TestBudget_CutsOnLineBoundary(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 100; i++ {
		b.WriteString("0123456789\n") // 11 bytes per line
	}
	got, cut := Budget(b.String(), 10) // 40 chars
	assert.True(t, cut)
	assert.LessOrEqual(t, len(got), 40)
	assert.True(t, strings.HasSuffix(got, "\n") == false, "the trailing newline is trimmed")
	for _, ln := range strings.Split(got, "\n") {
		assert.Len(t, ln, 10, "no line is cut mid-way")
	}
}

func TestBestCosine(t *testing.T) {
	best, ok := BestCosine([]Chunk{{Score: 0.2}, {Score: 0.9}, {}})
	assert.True(t, ok)
	assert.Equal(t, 0.9, best)

	_, ok = BestCosine([]Chunk{{}, {}})
	assert.False(t, ok, "no scored chunk means no dense opinion")

	_, ok = BestCosine(nil)
	assert.False(t, ok)
}

func TestLowConfidenceThreshold(t *testing.T) {
	assert.Less(t, LowConfidenceCosine, 0.5,
		"a cosine of 0.5 is a reasonable match; the low mark must sit well below it")
	assert.Greater(t, LowConfidenceCosine, 0.0)
}