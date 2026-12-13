package compaction

// The micro-compact tier: a zero-cost pre-emptive stage that tombstones
// stale tool results in the model-facing projection before paying for a
// full LLM summary. The session tree is never mutated — FullBranch keeps
// the whole history for the UI, and the transcript is unaffected; only the
// model's context carries tombstones.
//
// Ported from ZCode's packages/core/src/compact/microcompact.ts (keep the
// recent N tool results, clear older ones worth clearing, refuse to bother
// below a minimum savings, fire on token pressure just below the full
// tier's safety valve). a1 adaptation: ZCode filters candidates by tool
// name; a1 filters by result size, which achieves the same goal without a
// message→tool-name resolver. The idle-time trigger (ZCode's 60-minute
// variant) is not ported — token pressure is the trigger that matters for
// interactive sessions; add it if overnight sessions show pain.

import (
	"github.com/damien1141/a1/internal/llm"
)

// MicrocompactClearedTombstone replaces a cleared tool result's content.
// The model must know it may re-run the tool if it still needs the result.
const MicrocompactClearedTombstone = "[tool result cleared by micro-compaction — re-run the tool if you still need it]"

// MicrocompactConfig shapes the tier. Zero values fall back to the
// defaults in DefaultMicrocompactConfig.
type MicrocompactConfig struct {
	// Enabled false disables the tier entirely.
	Enabled bool
	// ThresholdTokens is the estimated-token count at which the tier fires
	// (see MicrocompactThreshold).
	ThresholdTokens int
	// KeepRecent is the number of most-recent tool results to preserve.
	KeepRecent int
	// MinSavingsTokens: below this reclaim, don't bother (a tombstone that
	// saves 40 tokens is noise in the context).
	MinSavingsTokens int
	// MinResultTokens: only clear results at least this large (estimated).
	MinResultTokens int
}

// DefaultMicrocompactConfig returns the tier's defaults.
func DefaultMicrocompactConfig() MicrocompactConfig {
	return MicrocompactConfig{
		Enabled:          true,
		KeepRecent:       5,
		MinSavingsTokens: 256,
		MinResultTokens:  512,
	}
}

// MicrocompactThreshold returns the estimated-token count at which the
// micro-compact tier should fire: just below the point where the full
// tier's safety valve would fire — min(0.9×valve, valve−2K), ZCode's
// shape. Window <= 0 returns 0 (the tier stays quiet; same discipline as
// the triggers that refuse to fire on an unknown window).
func MicrocompactThreshold(window int) int {
	if window <= 0 {
		return 0
	}
	t := int(float64(window) * reverseFraction)
	if t < reverseMin {
		t = reverseMin
	}
	valve := window - t
	thr := int(float64(valve) * 0.9)
	if buffered := valve - 2000; buffered < thr {
		thr = buffered
	}
	if thr < 0 {
		thr = 0
	}
	return thr
}

// MicrocompactResult reports what the tier did.
type MicrocompactResult struct {
	// Applied is true when at least one result was tombstoned.
	Applied bool
	// Messages is the projected context with tombstones applied (a copy —
	// the input slice is never mutated).
	Messages []llm.Message
	// ClearedToolCallIDs are the call IDs whose results were cleared. The
	// engine stales the read cache for them so the read-before-edit guard
	// re-triggers on a cleared read (the message still exists in the tree;
	// its content no longer rides in the model's context).
	ClearedToolCallIDs []string
	// SavedTokens is the estimated tokens reclaimed.
	SavedTokens int
}

// MaybeMicroCompact applies the tier to a projected model context. It
// returns Applied=false when the tier is disabled, the context is below
// the threshold, there are no candidates, or the savings would fall under
// the minimum. Already-tombstoned results are never re-counted.
func MaybeMicroCompact(msgs []llm.Message, cfg MicrocompactConfig) MicrocompactResult {
	res := MicrocompactResult{Messages: msgs}
	if !cfg.Enabled || cfg.ThresholdTokens <= 0 {
		return res
	}
	keep := cfg.KeepRecent
	if keep <= 0 {
		keep = 5
	}
	minSave := cfg.MinSavingsTokens
	if minSave <= 0 {
		minSave = 256
	}
	minResult := cfg.MinResultTokens
	if minResult <= 0 {
		minResult = 512
	}

	// Tool-result message indices, oldest first.
	var toolIdx []int
	for i, m := range msgs {
		if m.Role == llm.RoleTool {
			toolIdx = append(toolIdx, i)
		}
	}
	if len(toolIdx) <= keep {
		return res // no candidates beyond the recent window
	}
	estimated := 0
	for _, m := range msgs {
		estimated += estimateMessageTokens(m)
	}
	if estimated < cfg.ThresholdTokens {
		return res // below the pressure threshold
	}

	out := make([]llm.Message, len(msgs))
	copy(out, msgs)
	cleared := 0
	var ids []string
	for _, i := range toolIdx[:len(toolIdx)-keep] {
		m := &out[i]
		if m.Content == MicrocompactClearedTombstone {
			continue // already cleared in an earlier pass
		}
		size := estimateMessageTokens(*m)
		if size < minResult {
			continue // not worth a tombstone
		}
		m.Content = MicrocompactClearedTombstone
		if m.ToolCallID != "" {
			ids = append(ids, m.ToolCallID)
		}
		cleared += size
	}
	if cleared < minSave {
		return res // below_min_savings
	}
	res.Applied = true
	res.Messages = out
	res.ClearedToolCallIDs = ids
	res.SavedTokens = cleared
	return res
}
