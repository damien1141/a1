package agent

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/damien1141/a1/internal/llm"
	"github.com/damien1141/a1/internal/llm/jev"
)

// stubAsker returns a fixed noul probability, or an error.
type stubAsker struct {
	p   float64
	err error
	ok  bool
}

func (s stubAsker) SystemOneWithOptions(context.Context, any, jev.Questions, jev.Options) (jev.Response, error) {
	if s.err != nil {
		return jev.Response{}, s.err
	}
	if !s.ok {
		return jev.Response{}, nil
	}
	return jev.Response{Answers: map[string]jev.Answer{
		"durable": {Type: jev.AnswerNoul, Noul: s.p},
	}}, nil
}

func turn() []llm.Message {
	return []llm.Message{
		{Role: llm.RoleUser, Content: "always use bun instead of npm"},
		{Role: llm.RoleAssistant, Content: "Noted — I'll use bun from now on."},
	}
}

// TestLearningAdmission_ConfidentNoSkips_Positive: the whole point — a turn the
// decision model is sure teaches nothing must not spawn a review fork.
func TestLearningAdmission_ConfidentNoSkips_Positive(t *testing.T) {
	a := &learningAdvisor{asker: stubAsker{p: 0.05, ok: true}, timeout: jevLearningTimeout}
	worth, known := a.WorthReviewing(context.Background(), turn())
	assert.True(t, known, "a confident answer is KNOWN")
	assert.False(t, worth, "p=0.05 means not durable → skip the review")
}

// TestLearningAdmission_ConfidentYesProceeds_Positive: a durable turn still gets
// reviewed.
func TestLearningAdmission_ConfidentYesProceeds_Positive(t *testing.T) {
	a := &learningAdvisor{asker: stubAsker{p: 0.95, ok: true}, timeout: jevLearningTimeout}
	worth, known := a.WorthReviewing(context.Background(), turn())
	assert.True(t, known)
	assert.True(t, worth)
}

// TestLearningAdmission_UncertainProceeds_Negative: a coin-flip verdict must NOT
// skip. Skipping on low confidence risks losing a real lesson to save one fork —
// the wrong trade.
func TestLearningAdmission_UncertainProceeds_Negative(t *testing.T) {
	a := &learningAdvisor{asker: stubAsker{p: 0.5, ok: true}, timeout: jevLearningTimeout}
	worth, known := a.WorthReviewing(context.Background(), turn())
	assert.False(t, known, "p=0.5 is not a known verdict")
	assert.True(t, worth, "and an unknown verdict proceeds")
}

// TestLearningAdmission_ErrorProceeds_Negative is the load-bearing fallback: JEV
// is a filter on spending, never a dependency. A decision model that is down
// must not silently switch learning off.
func TestLearningAdmission_ErrorProceeds_Negative(t *testing.T) {
	a := &learningAdvisor{asker: stubAsker{err: errors.New("connection refused")}, timeout: jevLearningTimeout}
	worth, known := a.WorthReviewing(context.Background(), turn())
	assert.False(t, known)
	assert.True(t, worth, "a JEV error must fall through to reviewing")
}

// TestLearningAdmission_NoAdvisorProceeds_Negative: unconfigured JEV is the
// common case and must behave exactly as before this feature existed.
func TestLearningAdmission_NoAdvisorProceeds_Negative(t *testing.T) {
	var a *learningAdvisor
	worth, known := a.WorthReviewing(context.Background(), turn())
	assert.False(t, known)
	assert.True(t, worth)

	// And the engine-level gate with no advisor set.
	engine := &Engine{}
	assert.True(t, engine.learningReviewDecision(turn()))
}

// TestSummarizeTurnForAdmission_IsBounded_Negative: the advisor must be cheaper
// than the review it gates. A summary that carried the whole transcript would
// defeat the purpose.
func TestSummarizeTurnForAdmission_IsBounded_Negative(t *testing.T) {
	huge := make([]llm.Message, 0, 60)
	for i := 0; i < 60; i++ {
		huge = append(huge,
			llm.Message{Role: llm.RoleUser, Content: string(make([]rune, 5000))},
			llm.Message{Role: llm.RoleAssistant, Content: string(make([]rune, 5000))},
		)
	}
	got := summarizeTurnForAdmission(huge)
	assert.LessOrEqual(t, len([]rune(got)), 2100,
		"the admission summary is clipped well below the review it gates")
}
