package agent

import (
	"github.com/damien1141/a1/internal/debuglog"
	"github.com/damien1141/a1/internal/llm"
	"github.com/damien1141/a1/internal/session/compaction"
)

// applyMicroCompact is the engine-side hook for the micro-compact tier:
// when the projected context reaches the pressure threshold (just below the
// full tier's safety valve), stale tool results are tombstoned in the
// model-facing projection. The session tree is never mutated — the UI
// scrollback (FullBranch) and the transcript keep the full history, and the
// compaction summarizer still sees real content (it reads path entries, not
// the projection).
//
// The tier is projection-only, so the one piece of coordination it needs is
// the read cache: a cleared read result must re-trigger the read-before-edit
// guard (staleClearedReads) and must not be elided on the next identical
// read. Authored anchors are unaffected (they rest on the write, not the
// read message).
//
// No on/off knob yet: keep-recent, the size floor, the minimum-savings
// check, and the guard integration make misbehavior unlikely, and the full
// compaction tier is untouched underneath. Add a palette toggle if users
// ever want it off.
func (engine *Engine) applyMicroCompact(msgs []llm.Message) []llm.Message {
	if engine == nil || engine.session == nil {
		return msgs
	}
	cfg := compaction.DefaultMicrocompactConfig()
	cfg.ThresholdTokens = compaction.MicrocompactThreshold(engine.ContextWindow())
	res := compaction.MaybeMicroCompact(msgs, cfg)
	if !res.Applied {
		return msgs
	}
	engine.staleClearedReads(res.ClearedToolCallIDs)
	debuglog.Logf("compaction: micro-compact tombstoned %d stale tool results (~%d tokens reclaimed); read-before-edit guard re-anchored for cleared reads",
		len(res.ClearedToolCallIDs), res.SavedTokens)
	return res.Messages
}
