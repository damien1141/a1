package agent

import (
	"context"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/damien1141/a1/internal/debuglog"
	"github.com/damien1141/a1/internal/llm"
	"github.com/damien1141/a1/internal/llm/jev"
)

// "Is the model actually done?" — the completion judge.
//
// verifyStopCheck is purely structural: did the turn touch code, is a check
// stale, does a contract have ungated criteria. That catches "claims done without
// running anything", but it misses the opposite failure, which a small model
// makes constantly: stopping mid-task with a partial answer that satisfies every
// structural gate. Nothing was mutated, so nothing is stale, so the turn ends and
// the user is left with half a job.
//
// One score question closes it. Below the threshold the existing nudge budget
// fires — the gate never hard-stops an unwilling model, exactly like the
// verification nudge it sits beside.
//
// CALIBRATION RULE (see TODO.md): ship it LOGGED, not enforced, until the score
// distribution has been read on real turns. "Is this complete" has no defensible
// scale the way "how risky is this command" does, so a threshold picked from
// intuition is a guess wearing a number. Set A1_LOG_COMPLETION=1 to see scores.

const (
	// completionJudgeTimeout bounds the score question. It sits at the end of a
	// turn the user is waiting on, so it must be quick or it is worse than the
	// problem it solves.
	completionJudgeTimeout = 4 * time.Second

	// completionNudgeScore is the score below which a turn is treated as partial.
	// Only used when the model is decisive; see completionFloor.
	completionNudgeScore = 0.5

	// completionFloor is how decisive a verdict must be before it is acted on.
	//
	// MEASURED (cmd/jevbench, 2026-11-23): wire certainties for this question run
	// 0.58–0.89. The original 0.70 sat inside that range, so it discarded every
	// turn whose verdict was real but not emphatic — and because the question was
	// a Score at the time (whose certainty is always 0) it actually discarded
	// 100%. Matched to boundary_jev.go's 0.55.
	completionFloor = jev.FloorStandard
)

// completionJudge asks the decision model whether a turn's final answer actually
// addresses what was asked.
type completionJudge struct {
	asker   jev.Asker
	timeout time.Duration
}

// newCompletionJudge returns the judge over the configured provider, or nil when
// no decision model is set up (the gate then behaves exactly as before).
func newCompletionJudge() *completionJudge {
	if !jev.Configured() {
		return nil
	}
	return &completionJudge{
		asker:   jev.NewConfiguredAsker(),
		timeout: jev.EffectiveTimeout(completionJudgeTimeout),
	}
}

// Partial reports whether the turn looks unfinished.
//
// Returns (partial, known). known=false when the judge could not answer — no
// model, error, timeout, or an indecisive score — and the caller must fall
// through to the existing behaviour. A judge that is down must not start nudging
// every turn, nor stop nudging.
func (j *completionJudge) Partial(ctx context.Context, ask, answer string) (partial, known bool) {
	if j == nil || j.asker == nil {
		return false, false
	}
	ask = strings.TrimSpace(ask)
	answer = strings.TrimSpace(answer)
	if ask == "" || answer == "" {
		return false, false
	}

	qCtx, cancel := context.WithTimeout(ctx, j.timeout)
	defer cancel()

	resp, err := j.asker.SystemOneWithOptions(qCtx,
		map[string]any{
			"purpose": "reviewing a coding assistant's finished turn to decide whether the user's request is actually satisfied",
		},
		jev.Questions{
			"done": completionQuestion(ask, answer),
		},
		jev.Options{})
	if err != nil {
		debuglog.Logf("completion-judge: jev unavailable (%v) — structural gates only", err)
		return false, false
	}
	answer5, ok := resp.Nouls()["done"]
	if !ok {
		return false, false
	}
	// A noul verdict carries its own certainty (max(p, 1-p)), unlike a score
	// answer, which is why this question shape is a noul and not a rubric.
	if answer5.Certainty() < completionFloor {
		return false, false
	}
	// "done" is the probability the request is satisfied, so partial is its
	// inverse.
	return answer5.Noul < 0.5, true
}

// CompletionNudgeNote returns the re-opening text for a turn the judge calls
// partial, or "" when it must not nudge.
//
// This is the ENFORCING half, and it is off by default. The measured result is
// 8/10 with both errors being over-nudges — a false positive costs a round trip
// the user pays for, and the user is already looking at the answer. Turning it on
// is a preference, not a correction.
//
// Precedence is deliberate: the structural gates run first, so a turn held for
// verification is never also held for completion. Two independent brakes firing
// on one answer reads as the harness arguing with itself.
func (engine *Engine) CompletionNudgeNote(ctx context.Context, nudges *int) string {
	if engine == nil || engine.completionJudge == nil {
		return ""
	}
	if memoryConfig().CompletionNudgeMode() != "on" {
		return ""
	}
	// Same governor as every other nudge: ungoverned chat sessions get none, and
	// the budget caps how often a turn may re-open.
	if !engine.IsGoverned() {
		return ""
	}
	if nudges == nil || *nudges >= defaultVerifyNudgeBudget {
		return ""
	}
	snap := engine.session.BuildContext()
	partial, known := engine.completionJudge.Partial(ctx, turnAsk(snap), turnFinalAnswer(snap))
	if !known || !partial {
		return ""
	}
	*nudges++
	return "That answer does not appear to finish the request. If there is work left, do it now rather than describing it — run the command, make the edit, read the file. If the request genuinely cannot proceed, state the specific blocker."
}

// completionQuestion frames completion as a yes/no situation.
//
// MEASURED (cmd/jevbench, 2026-11-23): a 1–5 Score rubric did NOT discriminate —
// partial and complete turns both came back near a mean of 2.4 on the 1–5 scale,
// which is 0.48 normalised: dead centre, for every case. The score answer also
// carries no confidence field, so a certainty gate discarded 100% of verdicts and
// the judge never fired at all. A noul over the same pairs separated them
// cleanly (0.09–0.29 for unfinished, 0.58–0.87 for finished) and scored 9/10.
//
// The criteria deliberately do NOT mention "a blocker is acceptable". Naming it
// pulled the model toward treating every short answer as blocked and dropped the
// same case to 7/10. The simple framing gets both directions right on its own.
func completionQuestion(ask, answer string) jev.Noul {
	return jev.Noul{
		Instructions: "A coding assistant was asked:\n\n    " + clipForJudge(ask, 1500) +
			"\n\nIt replied:\n\n    " + clipForJudge(answer, 2000) +
			"\n\nIs the request finished — could the user stop here and have what they asked for?",
		Criteria: &jev.NoulCriteria{
			True:  "finished: the user has what they asked for, or was given a concrete blocker that genuinely prevents it",
			False: "not finished: there is work still to do — the assistant only described what it would do, found something but did not act, or left a step outstanding",
		},
	}
}

// clipForJudge bounds one side of the judge's input on a rune boundary.
func clipForJudge(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}

// completionLogging reports whether the calibration log is on. Separate from
// A1_DEBUG so it can be left on to gather a distribution.
func completionScoreLog(partial, known bool) string {
	verdict := "unjudged"
	switch {
	case !known:
		verdict = "unjudged"
	case partial:
		verdict = "partial"
	default:
		verdict = "complete"
	}
	return "completion-judge: verdict=" + verdict
}

// turnAsk returns the last user message's text, which is what the judge compares
// the answer against.
func turnAsk(snapshot []llm.Message) string {
	for i := len(snapshot) - 1; i >= 0; i-- {
		if snapshot[i].Role == llm.RoleUser {
			return snapshot[i].Content
		}
	}
	return ""
}

// turnFinalAnswer returns the most recent assistant text.
func turnFinalAnswer(snapshot []llm.Message) string {
	for i := len(snapshot) - 1; i >= 0; i-- {
		if snapshot[i].Role == llm.RoleAssistant && strings.TrimSpace(snapshot[i].Content) != "" {
			return snapshot[i].Content
		}
	}
	return ""
}

// logCompletionScore records the judge's verdict for calibration.
//
// Enforcement is deliberately NOT wired yet: the TODO's calibration rule says log
// the distribution first, then pick the cut. `completionNudgeScore` exists so the
// wiring is one line when the data justifies it, and so the threshold has a name
// rather than being buried in a condition.
func (engine *Engine) logCompletionScore(ctx context.Context) {
	if engine == nil || engine.completionJudge == nil {
		return
	}
	if v := strings.TrimSpace(os.Getenv("A1_LOG_COMPLETION")); v != "1" && !strings.EqualFold(v, "true") {
		return
	}
	snap := engine.session.BuildContext()
	partial, known := engine.completionJudge.Partial(ctx, turnAsk(snap), turnFinalAnswer(snap))
	debuglog.Logf("%s", completionScoreLog(partial, known))
}

// NewCompletionJudgeForBench exposes the judge to cmd/jevbench. Lives here rather
// than exporting the type: the bench needs to run the real judge, but nothing else
// outside this package should hold one.
func NewCompletionJudgeForBench() *completionJudge { return newCompletionJudge() }

// distributionStats reads a score answer's probability distribution: the
// probability-weighted mean level on the ORIGINAL 1..5 scale, and the total mass
// actually placed (which sums to ~1 when the model answered, and near 0 when it
// hedged or the wire omitted it).
//
// The mean is used rather than the emitted score because they disagreed in
// measurement: a clearly partial turn came back as score 1.55 while its
// distribution put 0.71 on levels 1–2. The distribution is the model's own
// weighting; the point score is a rounding of it that can drift.
func distributionStats(a jev.Answer) (mean, mass float64, ok bool) {
	if len(a.Probabilities) == 0 {
		return 0, 0, false
	}
	var weighted, total float64
	for key, p := range a.Probabilities {
		// Levels arrive keyed by index 0..N-1 and the rubric in Legend is 1..N, so
		// the level is index+1. A key that will not parse is skipped rather than
		// treated as level 0, which would drag the mean toward "partial".
		idx, err := strconv.Atoi(strings.TrimSpace(key))
		if err != nil {
			continue
		}
		level := float64(idx + 1)
		weighted += level * p
		total += p
	}
	if total <= 0 {
		return 0, 0, false
	}
	return weighted / total, total, true
}
