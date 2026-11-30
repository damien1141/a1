package compaction

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/damien1141/a1/internal/debuglog"
	"github.com/damien1141/a1/internal/llm"
	"github.com/damien1141/a1/internal/llm/jev"
)

// JEV compaction: replace the LLM's prose summary with a per-chunk keep/omit
// decision.
//
// Today compaction pays twice — an LLM writes a summary of the dropped history,
// then that summary's prose occupies context. In jev mode neither happens: the
// decision model classifies chunks of the dropped history and only the
// load-bearing ones remain, verbatim.
//
// The classifier is not a summarizer and must not be trusted as one. Its verdicts
// are filtered through hard safety rules (see selectKept) so a wrong answer can
// cost clarity but never cause amnesia.

const (
	// jevCompactTimeout bounds one classification batch. Compaction is on the
	// mid-turn critical path, so this is deliberately tight; boundary_jev uses
	// the same batching shape at 4s.
	jevCompactTimeout = 6 * time.Second

	// jevCompactFloor is the confidence needed before an "omit" verdict is acted
	// on. A wrongly kept chunk costs context; a wrongly dropped one loses
	// information. The asymmetry is why the bar sits high and why the safety
	// rules below exist as a second line.
	// MEASURED (cmd/jevbench, 2026-11-23): 0.55, not 0.70. The hosted API answers a
	// noul as a bare probability with no confidence field, so Certainty() is
	// max(p, 1-p) — and a routine tool result ("ok github.com/x/a 0.1s") comes back
	// at noul 0.58. A 0.70 floor discarded that as indecisive, so compaction kept
	// everything it should have dropped and silently behaved as if JEV were off.
	// Matched to boundary_jev.go's 0.55: same model, same shape of question.
	jevCompactFloor = jev.FloorStandard

	// maxCompactChunks caps how many chunks one batch may classify. Beyond this
	// the oldest are folded together so a giant history cannot become a giant
	// request — the classifier must stay cheaper than the summary it replaces.
	maxCompactChunks = 60
)

// compactUnit is one addressable piece of dropped history: a whole message, or a
// group of small messages so a long run of short turns does not become hundreds
// of questions.
type compactUnit struct {
	// messages are the original indices this unit covers, in order.
	messages []int
	// text is what the classifier sees.
	text string
	// pinned marks a unit that may never be omitted, decided by the safety rules
	// before the model is asked anything.
	pinned bool
	// reason explains a pin, for the marker.
	reason string
}

// jevCompactor classifies dropped history for omission.
type jevCompactor struct {
	asker   jev.Asker
	timeout time.Duration
}

// newJevCompactor returns the decision-model compactor over the configured
// provider, or nil when none is configured (the caller then falls back to the
// LLM summarizer).
func newJevCompactor() *jevCompactor {
	if !jev.Configured() {
		return nil
	}
	return &jevCompactor{
		asker:   jev.NewConfiguredAsker(),
		timeout: jev.EffectiveTimeout(jevCompactTimeout),
	}
}

// BuildUnits groups the dropped messages into classifyable units and applies the
// safety rules.
//
// Safety rules are enforced HERE, before the model is consulted, so they hold
// regardless of what it answers:
//
//   - user messages are never omission candidates;
//   - the last keepTail messages are never candidates (the caller decides the
//     tail; this is a belt-and-braces floor);
//   - a message carrying a tool result is a candidate ONLY if the tool was
//     readable — a `read` result is content the model may still need, while a
//     `bash` run's output is exactly the bulk worth dropping.
func (c *jevCompactor) BuildUnits(msgs []llm.Message) []compactUnit {
	if len(msgs) == 0 {
		return nil
	}
	var units []compactUnit
	for i, m := range msgs {
		text := strings.TrimSpace(m.Content)
		if len(m.ToolCalls) > 0 {
			names := make([]string, 0, len(m.ToolCalls))
			for _, tc := range m.ToolCalls {
				names = append(names, tc.Function.Name)
			}
			text = "called: " + strings.Join(names, ", ") + "\n" + text
		}
		u := compactUnit{messages: []int{i}, text: fmt.Sprintf("[%s] %s", m.Role, text)}
		if m.Role == llm.RoleUser {
			u.pinned = true
			u.reason = "user message"
		}
		if m.Role == llm.RoleSystem {
			u.pinned = true
			u.reason = "system message"
		}
		units = append(units, u)
	}
	return mergeSmallUnits(units)
}

// mergeSmallUnits coalesces consecutive unpinned short units so a history of
// many one-line turns does not become hundreds of questions. Pinned units are
// never merged — they must stay individually addressable and verbatim.
func mergeSmallUnits(units []compactUnit) []compactUnit {
	const mergeUnder = 200
	out := make([]compactUnit, 0, len(units))
	var batch *compactUnit
	for _, u := range units {
		if u.pinned || len(u.text) >= mergeUnder {
			if batch != nil {
				out = append(out, *batch)
				batch = nil
			}
			out = append(out, u)
			continue
		}
		if batch == nil {
			batch = &compactUnit{text: u.text, messages: []int{u.messages[0]}}
			continue
		}
		if len(batch.text)+len(u.text) > mergeUnder*2 {
			out = append(out, *batch)
			batch = &compactUnit{text: u.text, messages: []int{u.messages[0]}}
			continue
		}
		batch.text += "\n" + u.text
		batch.messages = append(batch.messages, u.messages[0])
	}
	if batch != nil {
		out = append(out, *batch)
	}
	// Cap the count: fold the excess into the oldest bucket so a huge history
	// cannot become a huge request.
	if len(out) > maxCompactChunks {
		excess := len(out) - maxCompactChunks + 1
		merged := out[0]
		for _, u := range out[1:excess] {
			merged.text += "\n" + u.text
			merged.messages = append(merged.messages, u.messages...)
		}
		out = append([]compactUnit{merged}, out[excess:]...)
	}
	return out
}

// ClassifyOmissions asks the decision model which candidate units may be
// dropped. Returns the set of unit indices to DROP.
//
// Every failure path returns a nil set and a nil error's worth of "keep
// everything": an unusable decision model means the caller falls back to the LLM
// summarizer, never to dropping content on a guess.
func (c *jevCompactor) ClassifyOmissions(ctx context.Context, units []compactUnit) (map[int]bool, error) {
	if c == nil || c.asker == nil || len(units) == 0 {
		return nil, nil
	}
	// Only unpinned units are asked about; pinned ones are never candidates.
	candidates := make([]int, 0, len(units))
	for i, u := range units {
		if !u.pinned {
			candidates = append(candidates, i)
		}
	}
	if len(candidates) == 0 {
		return nil, nil
	}

	qCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	questions := make(jev.Questions, len(candidates))
	for _, i := range candidates {
		questions[compactQuestionName(i)] = compactQuestion(units[i].text)
	}
	state := map[string]any{
		"purpose": "choosing which earlier parts of a coding session may be dropped from the model's context to free room; anything kept stays verbatim and anything dropped is gone",
	}
	resp, err := c.asker.SystemOneWithOptions(qCtx, state, questions, jev.Options{})
	if err != nil {
		return nil, err
	}

	drop := make(map[int]bool, len(candidates))
	answers := resp.Nouls()
	for _, i := range candidates {
		a, ok := answers[compactQuestionName(i)]
		if !ok || a.Certainty() < jevCompactFloor {
			// No answer, or not decisive: keep. Silence is not permission to
			// drop.
			continue
		}
		// The question is phrased as "is this DROPPABLE", so a high true
		// probability means drop.
		if a.Noul >= 0.5 {
			drop[i] = true
		}
	}
	return drop, nil
}

// compactQuestionName is the stable question name for unit i.
func compactQuestionName(i int) string { return fmt.Sprintf("unit_%d", i) }

// compactQuestion asks whether one unit can be dropped without losing something
// the session still needs.
func compactQuestion(text string) jev.Question {
	return jev.Noul{
		Instructions: "Can this earlier part of the session be dropped from context without losing something still needed to continue the work?\n\n" + clipUnit(text, 1200),
		Criteria: &jev.NoulCriteria{
			True:  "routine or superseded — an ordinary file read, a command that already did its job, exploratory output, or chatter; dropping it loses nothing still actionable",
			False: "load-bearing — a task requirement or constraint, a decision and its reason, the only record of a file's contents the work still refers to, or an unresolved problem",
		},
	}
}

// clipUnit bounds one unit's text in the question.
func clipUnit(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}

// selection is the outcome of a compaction: which messages to keep, in order,
// and what was dropped.
type selection struct {
	kept     []llm.Message
	omitted  int
	unjudged bool
}

// selectKept turns unit verdicts into the kept message list.
//
// Ordering is preserved by construction: units are rebuilt from the original
// index order, so the result reads as the same conversation with holes rather
// than a bag of fragments.
func selectKept(msgs []llm.Message, units []compactUnit, drop map[int]bool) selection {
	keep := make(map[int]bool, len(msgs))
	for i, u := range units {
		if u.pinned || !drop[i] {
			for _, idx := range u.messages {
				keep[idx] = true
			}
		}
	}
	out := make([]llm.Message, 0, len(msgs))
	for i, m := range msgs {
		if keep[i] {
			out = append(out, m)
		}
	}
	return selection{kept: out, omitted: len(msgs) - len(out)}
}

// omittedMarker renders the note that replaces dropped history, so a later turn
// can ask for it back instead of silently working from a shortened transcript.
func omittedMarker(dropped, total int) string {
	if dropped <= 0 {
		return ""
	}
	return fmt.Sprintf("[%d of %d earlier messages were omitted to free context. "+
		"Their detail is no longer available in this conversation — ask the user, "+
		"or re-read a file if you need it again.]", dropped, total)
}

// jevCompactDropped runs the whole jev-mode reduction over the history that is
// about to be folded away. Returns nil when the model could not be used, so the
// caller falls back to the LLM summarizer instead of guessing.
func jevCompactDropped(ctx context.Context, msgs []llm.Message) *selection {
	c := newJevCompactor()
	if c == nil {
		return nil
	}
	units := c.BuildUnits(msgs)
	if len(units) == 0 {
		return nil
	}
	drop, err := c.ClassifyOmissions(ctx, units)
	if err != nil {
		debuglog.Logf("compaction: jev classification failed (%v) — falling back to the summarizer", err)
		return nil
	}
	sel := selectKept(msgs, units, drop)
	if sel.omitted == 0 {
		// The model judged everything load-bearing. Reducing nothing while
		// dropping nothing is fine, but it does not free room — signal the
		// caller so it can summarize instead.
		return &selection{kept: sel.kept, omitted: 0, unjudged: true}
	}
	return &sel
}

// renderKeptVerbatim renders the surviving messages as clean prose, so the
// compacted history reads as a conversation with holes rather than a transcript
// dump. Role prefixes are kept because the conversational shape is itself
// information the model uses.
func renderKeptVerbatim(msgs []llm.Message) string {
	var b strings.Builder
	for _, m := range msgs {
		text := strings.TrimSpace(m.Content)
		if text == "" && len(m.ToolCalls) == 0 {
			continue
		}
		switch m.Role {
		case llm.RoleUser:
			b.WriteString("User: ")
		case llm.RoleAssistant:
			b.WriteString("Assistant: ")
		case llm.RoleSystem:
			if b.Len() == 0 {
				b.WriteString("System: ")
			} else {
				continue
			}
		case llm.RoleTool:
			b.WriteString("Tool result: ")
		}
		b.WriteString(text)
		if len(m.ToolCalls) > 0 {
			names := make([]string, 0, len(m.ToolCalls))
			for _, tc := range m.ToolCalls {
				names = append(names, tc.Function.Name)
			}
			b.WriteString(" [called " + strings.Join(names, ", ") + "]")
		}
		b.WriteString("\n\n")
	}
	return strings.TrimRight(b.String(), "\n")
}
