package agent

import (
	"context"
	"strings"
	"time"

	"github.com/damien1141/a1/internal/debuglog"
	"github.com/damien1141/a1/internal/llm"
	"github.com/damien1141/a1/internal/llm/jev"
)

// JEV learning admission: the decision model as a filter on SPENDING.
//
// The learning loop fires on a cadence, and every fire costs a forked review
// with its own transcript, tool calls, and model round trips. Most fires are
// wasted: a turn that answered a question, renamed a variable, or read two files
// teaches nothing durable, and the fork burns real tokens to discover that.
//
// One cheap decision per fire is a good trade. The rule is the standard one for
// this package: JEV is a filter on spending, NEVER a dependency. Unconfigured,
// slow, erroring, or low-confidence all fall through to the existing behaviour —
// the loop runs exactly as it did before this file existed. The only thing JEV
// can do here is SKIP a fire it is confident about.

const (
	// jevLearningTimeout bounds the admission question. Short: this sits in
	// front of background work, not a user turn.
	jevLearningTimeout = 3 * time.Second

	// jevLearningFloor is the confidence a "not worth learning" verdict needs
	// before the fire is skipped.
	//
	// Asymmetric on purpose: this gate SKIPS work, so a wrong skip loses a durable
	// lesson while a wrong review only costs a fork. FloorConservative (0.70) is
	// the high bar that asymmetry calls for — and it is measured (0.83 for a clear
	// verdict), not assumed. Do NOT lower this to FloorStandard: that makes
	// skipping easier, which is the direction the cost argument goes against.
	jevLearningFloor = jev.FloorConservative
)

// learningAdvisor asks the decision model whether this turn is worth a review.
type learningAdvisor struct {
	asker   jev.Asker
	timeout time.Duration
}

// newLearningAdvisor returns the advisor over the configured provider, or nil
// when no decision model is configured. Nil is the common case and costs
// nothing — every caller checks it once.
func newLearningAdvisor() *learningAdvisor {
	if !jev.Configured() {
		return nil
	}
	return &learningAdvisor{
		asker:   jev.NewConfiguredAsker(),
		timeout: jev.EffectiveTimeout(jevLearningTimeout),
	}
}

// WorthReviewing reports whether a turn is worth a learning review.
//
// The second return is "known": false when the advisor could not answer (no
// model, error, timeout, low confidence). An unknown answer MUST be treated as
// "yes, review" — the loop's behaviour without JEV is the floor, and a decision
// model that is down must not silently switch learning off.
func (a *learningAdvisor) WorthReviewing(ctx context.Context, transcript []llm.Message) (worth, known bool) {
	if a == nil || a.asker == nil || len(transcript) == 0 {
		return true, false
	}
	qCtx, cancel := context.WithTimeout(ctx, a.timeout)
	defer cancel()

	state := map[string]any{
		"purpose": "deciding whether a finished coding-assistant turn is worth a background review that could save a durable memory or author a reusable skill",
		"turn":    summarizeTurnForAdmission(transcript),
	}
	questions := jev.Questions{
		"durable": jev.Noul{
			Instructions: "Does this turn contain something worth remembering beyond this conversation — a preference, a project fact, a decision with its reason, or a procedure likely to recur? A one-off answer, a rename, or a simple file read does not qualify.",
			Criteria: &jev.NoulCriteria{
				True:  "contains a durable preference, fact, decision, or recurring procedure",
				False: "a one-off answer, trivial edit, or routine file inspection with nothing generalizable",
			},
		},
	}
	resp, err := a.asker.SystemOneWithOptions(qCtx, state, questions, jev.Options{})
	if err != nil {
		debuglog.Logf("learning-admission: jev unavailable (%v) — running the review as before", err)
		return true, false
	}
	answers := resp.Nouls()
	answer, ok := answers["durable"]
	if !ok {
		return true, false
	}
	certainty := answer.Certainty()
	if certainty < jevLearningFloor {
		// Not confident enough to skip. Skipping on a coin flip risks losing a
		// real lesson to save one fork.
		return true, false
	}
	// Answer.Noul is the probability that the answer is TRUE. Certainty (checked
	// above) is max(p, 1-p) — it measures how decisive the model is, not which
	// way, so the direction comes from the probability itself.
	return answer.Noul >= 0.5, true
}

// summarizeTurnForAdmission renders a compact view of the turn for the decision
// model: the user's asks and a truncated sketch of what the assistant did. The
// advisor must never receive the whole transcript — that would defeat its
// purpose, since the point is to be cheaper than the review it gates.
func summarizeTurnForAdmission(transcript []llm.Message) string {
	const maxChars = 2000
	var b strings.Builder
	for _, m := range transcript {
		switch m.Role {
		case llm.RoleUser:
			b.WriteString("USER: ")
			b.WriteString(clipForAdmission(m.Content, 400))
			b.WriteString("\n")
		case llm.RoleAssistant:
			if len(m.ToolCalls) > 0 {
				names := make([]string, 0, len(m.ToolCalls))
				for _, tc := range m.ToolCalls {
					names = append(names, tc.Function.Name)
				}
				b.WriteString("TOOLS: ")
				b.WriteString(strings.Join(names, ", "))
				b.WriteString("\n")
			}
			if text := strings.TrimSpace(m.Content); text != "" {
				b.WriteString("ASSISTANT: ")
				b.WriteString(clipForAdmission(text, 300))
				b.WriteString("\n")
			}
		}
		if b.Len() > maxChars {
			break
		}
	}
	return clipForAdmission(b.String(), maxChars)
}

// clipForAdmission truncates on a rune boundary.
func clipForAdmission(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}

// learningReviewDecision is the admission gate used by fireLearningReview: it
// reports whether to proceed, logging the reason when it skips.
func (engine *Engine) learningReviewDecision(snapshot []llm.Message) bool {
	if engine.learningAdv == nil {
		return true
	}
	worth, known := engine.learningAdv.WorthReviewing(context.Background(), snapshot)
	if !known {
		return true
	}
	if !worth {
		debuglog.Logf("learning-review: jev says this turn is not worth reviewing — skipping (%d messages)", len(snapshot))
		return false
	}
	return true
}
