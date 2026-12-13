package compaction

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/damien1141/a1/internal/llm"
)

// toolResult builds one tool-result message with `chars` of content.
func toolResult(id string, chars int) llm.Message {
	return llm.Message{Role: llm.RoleTool, ToolCallID: id, Content: strings.Repeat("x", chars)}
}

func userMsg(content string) llm.Message {
	return llm.Message{Role: llm.RoleUser, Content: content}
}

func TestMaybeMicroCompactClearsOldResults(t *testing.T) {
	// 8 large tool results (2000 tokens each), keep the 5 most recent:
	// the oldest 3 are tombstoned.
	msgs := []llm.Message{userMsg("start")}
	for i := 1; i <= 8; i++ {
		msgs = append(msgs, toolResult("c"+string(rune('0'+i)), 8000))
	}
	cfg := DefaultMicrocompactConfig()
	cfg.ThresholdTokens = 1000

	res := MaybeMicroCompact(msgs, cfg)
	require.True(t, res.Applied)
	require.Equal(t, []string{"c1", "c2", "c3"}, res.ClearedToolCallIDs)
	assert.GreaterOrEqual(t, res.SavedTokens, 3*2000-10)

	// The returned copy carries the tombstones; the input is never mutated.
	assert.Equal(t, MicrocompactClearedTombstone, res.Messages[1].Content)
	assert.Equal(t, MicrocompactClearedTombstone, res.Messages[3].Content)
	assert.NotEqual(t, MicrocompactClearedTombstone, res.Messages[4].Content, "the 4th result is inside the recent window")
	assert.NotEqual(t, MicrocompactClearedTombstone, res.Messages[8].Content, "the most recent result is kept")
	assert.NotEqual(t, MicrocompactClearedTombstone, msgs[1].Content, "input must not be mutated")
}

func TestMaybeMicroCompactKeepsRecent(t *testing.T) {
	// 6 results, keep=5: only one candidate, and it is small — not worth it.
	msgs := []llm.Message{userMsg("start")}
	msgs = append(msgs, toolResult("old", 8000))
	for i := 0; i < 5; i++ {
		msgs = append(msgs, toolResult("recent", 8000))
	}
	cfg := DefaultMicrocompactConfig()
	cfg.ThresholdTokens = 1000

	res := MaybeMicroCompact(msgs, cfg)
	assert.True(t, res.Applied, "the one old large result clears")
	assert.Equal(t, []string{"old"}, res.ClearedToolCallIDs)

	// Within the recent window: no candidates at all.
	msgs2 := []llm.Message{userMsg("start")}
	for i := 0; i < 5; i++ {
		msgs2 = append(msgs2, toolResult("recent", 8000))
	}
	res2 := MaybeMicroCompact(msgs2, cfg)
	assert.False(t, res2.Applied, "5 results with keep=5: nothing to clear")
}

func TestMaybeMicroCompactSizeFloor(t *testing.T) {
	// Old results below the size floor are left alone even when triggered.
	msgs := []llm.Message{userMsg("start")}
	msgs = append(msgs, toolResult("old", 400)) // 100 tokens < 512 floor
	for i := 0; i < 5; i++ {
		msgs = append(msgs, toolResult("recent", 8000))
	}
	cfg := DefaultMicrocompactConfig()
	cfg.ThresholdTokens = 1000

	res := MaybeMicroCompact(msgs, cfg)
	assert.False(t, res.Applied, "a 100-token result is below the size floor")
	assert.NotEqual(t, MicrocompactClearedTombstone, res.Messages[1].Content)
}

func TestMaybeMicroCompactMinSavings(t *testing.T) {
	// Candidates above the size floor but total savings below the minimum.
	msgs := []llm.Message{userMsg("start")}
	msgs = append(msgs, toolResult("old", 2100)) // 525 tokens: above floor…
	for i := 0; i < 5; i++ {
		msgs = append(msgs, toolResult("recent", 8000))
	}
	cfg := DefaultMicrocompactConfig()
	cfg.ThresholdTokens = 1000
	cfg.MinSavingsTokens = 600 // …but 525 < 600

	res := MaybeMicroCompact(msgs, cfg)
	assert.False(t, res.Applied, "savings below the minimum: don't bother")
	assert.NotEqual(t, MicrocompactClearedTombstone, res.Messages[1].Content)
}

func TestMaybeMicroCompactThresholdGates(t *testing.T) {
	msgs := []llm.Message{userMsg("start")}
	msgs = append(msgs, toolResult("old", 8000))
	for i := 0; i < 5; i++ {
		msgs = append(msgs, toolResult("recent", 8000))
	}
	cfg := DefaultMicrocompactConfig()
	cfg.ThresholdTokens = 10_000_000 // far above the context

	res := MaybeMicroCompact(msgs, cfg)
	assert.False(t, res.Applied, "below the pressure threshold: the tier stays quiet")
	assert.NotEqual(t, MicrocompactClearedTombstone, res.Messages[1].Content)

	cfg.ThresholdTokens = 0
	res = MaybeMicroCompact(msgs, cfg)
	assert.False(t, res.Applied, "threshold 0 disables the trigger")
}

func TestMaybeMicroCompactDisabled(t *testing.T) {
	msgs := []llm.Message{userMsg("start")}
	msgs = append(msgs, toolResult("old", 8000))
	for i := 0; i < 5; i++ {
		msgs = append(msgs, toolResult("recent", 8000))
	}
	cfg := DefaultMicrocompactConfig()
	cfg.ThresholdTokens = 1000
	cfg.Enabled = false

	res := MaybeMicroCompact(msgs, cfg)
	assert.False(t, res.Applied)
}

func TestMaybeMicroCompactIdempotent(t *testing.T) {
	msgs := []llm.Message{userMsg("start")}
	msgs = append(msgs, toolResult("old", 8000))
	for i := 0; i < 5; i++ {
		msgs = append(msgs, toolResult("recent", 8000))
	}
	cfg := DefaultMicrocompactConfig()
	cfg.ThresholdTokens = 1000

	first := MaybeMicroCompact(msgs, cfg)
	require.True(t, first.Applied)

	// Feeding the tombstoned output back in: the tombstone is not re-counted.
	second := MaybeMicroCompact(first.Messages, cfg)
	assert.False(t, second.Applied, "already-tombstoned results are not re-cleared")
	assert.Empty(t, second.ClearedToolCallIDs)
}

func TestMicrocompactThreshold(t *testing.T) {
	// Window 0: the tier stays quiet (same discipline as the triggers).
	assert.Equal(t, 0, MicrocompactThreshold(0))
	assert.Equal(t, 0, MicrocompactThreshold(-5))

	// Realistic windows: the threshold sits below the safety valve and
	// scales with it. valve = W - max(2048, 0.125W).
	for _, w := range []int{16_000, 64_000, 200_000, 1_000_000} {
		thr := MicrocompactThreshold(w)
		valve := w - 2048
		tVal := int(float64(w) * reverseFraction)
		if tVal >= 2048 {
			valve = w - tVal
		}
		assert.Greater(t, thr, 0, "window %d must produce a positive threshold", w)
		assert.Less(t, thr, valve, "the tier must fire before the full tier's valve (window %d)", w)
		assert.Less(t, thr, w, "window %d", w)
	}

	// Monotonic: a larger window never lowers the threshold.
	prev := 0
	for _, w := range []int{16_000, 32_000, 64_000, 128_000, 200_000, 400_000, 1_000_000} {
		thr := MicrocompactThreshold(w)
		assert.GreaterOrEqual(t, thr, prev, "threshold must be monotonic in the window")
		prev = thr
	}
}
