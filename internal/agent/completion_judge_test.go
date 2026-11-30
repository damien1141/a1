package agent

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/damien1141/a1/internal/llm"
	"github.com/damien1141/a1/internal/llm/jev"
)

// noulStub answers the completion question with one probability, or an error.
//
// The judge asks a NOUL now, not a score rubric: a 1–5 Score did not discriminate
// (partial and complete turns both scored a mean of ~2.4 on the scale) and score
// answers carry no confidence, so the certainty gate discarded every verdict.
type noulStub struct {
	p          float64
	confidence float64
	err        error
}

func (s noulStub) SystemOneWithOptions(context.Context, any, jev.Questions, jev.Options) (jev.Response, error) {
	if s.err != nil {
		return jev.Response{}, s.err
	}
	return jev.Response{Answers: map[string]jev.Answer{
		"done": {
			Type:       jev.AnswerNoul,
			Noul:       s.p,
			Confidence: s.confidence,
		},
	}}, nil
}

// TestCompletionJudge_PartialScoresNudge_Positive: a decisive low score marks the
// turn unfinished — the failure mode the structural gate cannot see.
func TestCompletionJudge_PartialScoresNudge_Positive(t *testing.T) {
	j := &completionJudge{asker: noulStub{p: 0.11}, timeout: completionJudgeTimeout}
	partial, known := j.Partial(context.Background(), "refactor the parser", "I'll start by reading the file.")
	assert.True(t, known)
	assert.True(t, partial, "p(done)=0.11 is a partial stop")
}

// TestCompletionJudge_CompleteDoesNotNudge_Positive: a decisive high score leaves
// the turn alone.
func TestCompletionJudge_CompleteDoesNotNudge_Positive(t *testing.T) {
	j := &completionJudge{asker: noulStub{p: 0.87}, timeout: completionJudgeTimeout}
	partial, known := j.Partial(context.Background(), "fix the bug", "Fixed in parser.go:42; tests pass.")
	assert.True(t, known)
	assert.False(t, partial, "p(done)=0.87 is finished")
}

// TestCompletionJudge_IndecisiveIsUnknown_Negative: a coin-flip score must not
// nudge. A nudge that fires on noise teaches the model to ignore nudges.
func TestCompletionJudge_IndecisiveIsUnknown_Negative(t *testing.T) {
	j := &completionJudge{asker: noulStub{p: 0.11, confidence: 0.4}, timeout: completionJudgeTimeout}
	partial, known := j.Partial(context.Background(), "a", "b")
	assert.False(t, known, "low confidence is not a verdict")
	assert.False(t, partial)
}

// TestCompletionJudge_ErrorIsUnknown_Negative: a judge that is down must not
// change behaviour in either direction.
func TestCompletionJudge_ErrorIsUnknown_Negative(t *testing.T) {
	j := &completionJudge{asker: noulStub{err: errors.New("connection refused")}, timeout: completionJudgeTimeout}
	partial, known := j.Partial(context.Background(), "a", "b")
	assert.False(t, known)
	assert.False(t, partial)
}

// TestCompletionJudge_NoJudgeIsUnknown_Negative: unconfigured is the common case.
func TestCompletionJudge_NoJudgeIsUnknown_Negative(t *testing.T) {
	var j *completionJudge
	partial, known := j.Partial(context.Background(), "a", "b")
	assert.False(t, known)
	assert.False(t, partial)
}

// TestCompletionJudge_EmptyInputIsUnknown_Negative: with no ask or no answer there
// is nothing to judge, and judging nothing must not produce a verdict.
func TestCompletionJudge_EmptyInputIsUnknown_Negative(t *testing.T) {
	j := &completionJudge{asker: noulStub{p: 0.11}, timeout: completionJudgeTimeout}
	_, known := j.Partial(context.Background(), "", "answer")
	assert.False(t, known)
	_, known = j.Partial(context.Background(), "ask", "   ")
	assert.False(t, known)
}

// TestTurnAskAndAnswer_Differential: the judge compares the LAST user ask with the
// most recent assistant text, which is what "did this turn finish" means.
func TestTurnAskAndAnswer_Differential(t *testing.T) {
	snap := []llm.Message{
		{Role: llm.RoleUser, Content: "first ask"},
		{Role: llm.RoleAssistant, Content: "first answer"},
		{Role: llm.RoleUser, Content: "second ask"},
		{Role: llm.RoleAssistant, Content: "second answer"},
	}
	assert.Equal(t, "second ask", turnAsk(snap))
	assert.Equal(t, "second answer", turnFinalAnswer(snap))

	assert.Empty(t, turnAsk([]llm.Message{{Role: llm.RoleAssistant, Content: "x"}}))
	assert.Empty(t, turnFinalAnswer([]llm.Message{{Role: llm.RoleAssistant, Content: "  "}}))
}

// TestCompletionScoreLog_RendersVerdict_Negative: the calibration log must
// distinguish "judged complete" from "could not judge", or the distribution it
// gathers is meaningless.
func TestCompletionScoreLog_RendersVerdict_Negative(t *testing.T) {
	assert.Contains(t, completionScoreLog(true, true), "partial")
	assert.Contains(t, completionScoreLog(false, true), "complete")
	assert.Contains(t, completionScoreLog(false, false), "unjudged")
}

// TestCompletionJudge_ScoreAnswersHaveNoCertainty_Negative pins the bug that made
// the judge silently never fire: Answer.Certainty() returns 0 for a score answer
// (it only knows noul and a server-supplied confidence), so a certainty gate
// discarded 100% of score verdicts. The judge asks a noul now — this test fails if
// that regresses.
func TestCompletionJudge_ScoreAnswersHaveNoCertainty_Negative(t *testing.T) {
	scoreAnswer := jev.Answer{Type: jev.AnswerScore, Score: 1.55}
	assert.Zero(t, scoreAnswer.Certainty(),
		"a score answer carries no certainty — which is why the judge must not gate on it")

	noulAnswer := jev.Answer{Type: jev.AnswerNoul, Noul: 0.11}
	assert.InDelta(t, 0.89, noulAnswer.Certainty(), 0.001,
		"a noul carries its own certainty as max(p, 1-p)")
}

// TestDistributionStats_WeightsByLevel_Differential: the mean is probability-
// weighted on the ORIGINAL 1..5 scale, so a distribution concentrated on levels 1–2
// reads as partial even when the point score drifts.
func TestDistributionStats_WeightsByLevel_Differential(t *testing.T) {
	a := jev.Answer{
		Type: jev.AnswerScore,
		Probabilities: map[string]float64{
			"0": 0.29, // level 1
			"1": 0.26, // level 2
			"2": 0.19, // level 3
			"3": 0.15, // level 4
			"4": 0.12, // level 5
		},
	}
	mean, mass, ok := distributionStats(a)
	assert.True(t, ok)
	assert.InDelta(t, 1.01, mass, 0.001, "the distribution sums to ~1")
	assert.InDelta(t, 2.554, mean, 0.01, "weighted toward the low levels")

	// No distribution: nothing to measure.
	_, _, ok = distributionStats(jev.Answer{Type: jev.AnswerScore, Score: 3})
	assert.False(t, ok)
}

// TestCompletionJudge_ActsOnWireCertainty_Positive is the regression pin for the
// floor-vs-wire bug.
//
// Measured wire certainties for this question ran 0.58–0.89 for a finished turn
// and 0.60–0.91 for an unfinished one. A floor of 0.70 (the original, applied to a
// Score answer whose certainty is always 0) discarded everything; even a fixed
// noul would lose the low end. 0.60 must act.
func TestCompletionJudge_ActsOnWireCertainty_Positive(t *testing.T) {
	// 0.40 is unfinished (certainty 0.60) and must still be judged.
	j := &completionJudge{asker: noulStub{p: 0.40}, timeout: completionJudgeTimeout}
	partial, known := j.Partial(context.Background(), "fix the failing test", "I'll start by reading the file.")
	assert.True(t, known, "a 0.60-certainty verdict is usable")
	assert.True(t, partial)

	// And a finished turn at the low end of the measured range.
	j = &completionJudge{asker: noulStub{p: 0.65}, timeout: completionJudgeTimeout}
	partial, known = j.Partial(context.Background(), "find the bug", "Found it in parse.go:42 and fixed it.")
	assert.True(t, known)
	assert.False(t, partial, "p(done)=0.65 is finished")
}
