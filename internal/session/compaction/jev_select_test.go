package compaction

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/damien1141/a1/internal/llm"
	"github.com/damien1141/a1/internal/llm/jev"
)

// uniformAsker answers every question with one probability. (boundary_jev_test
// already has a scripted fakeAsker; this one is uniform on purpose.)
type uniformAsker struct {
	p   float64
	err error
}

func (f uniformAsker) SystemOneWithOptions(_ context.Context, _ any, qs jev.Questions, _ jev.Options) (jev.Response, error) {
	if f.err != nil {
		return jev.Response{}, f.err
	}
	answers := make(map[string]jev.Answer, len(qs))
	for name := range qs {
		answers[name] = jev.Answer{Type: jev.AnswerNoul, Noul: f.p}
	}
	return jev.Response{Answers: answers}, nil
}

func history() []llm.Message {
	return []llm.Message{
		{Role: llm.RoleUser, Content: "always use bun, never npm"},
		{Role: llm.RoleAssistant, Content: "Understood."},
		{Role: llm.RoleTool, Content: "ok  github.com/x/a  0.1s\nok  x/b  0.2s\n..."},
		{Role: llm.RoleAssistant, Content: "Tests pass."},
	}
}

// TestSelectKept_UserMessagesNeverDropped_Positive is the amnesia guard: a user
// directive must survive even when the classifier confidently says to drop
// everything. The rule is enforced before the model is consulted, so no verdict
// can override it.
func TestSelectKept_UserMessagesNeverDropped_Positive(t *testing.T) {
	msgs := history()
	c := &jevCompactor{asker: uniformAsker{p: 0.99}} // "drop everything"
	units := c.BuildUnits(msgs)

	require.True(t, units[0].pinned, "the user message is pinned before any question")
	assert.Equal(t, "user message", units[0].reason)

	drop, err := c.ClassifyOmissions(context.Background(), units)
	require.NoError(t, err)

	sel := selectKept(msgs, units, drop)
	require.NotEmpty(t, sel.kept)
	assert.Equal(t, "always use bun, never npm", sel.kept[0].Content,
		"a user directive must never be omitted, whatever the model says")
}

// TestSelectKept_PreservesOrder_Differential: kept messages keep their relative
// order. A bag of fragments would read as a different conversation.
func TestSelectKept_PreservesOrder_Differential(t *testing.T) {
	msgs := []llm.Message{
		{Role: llm.RoleUser, Content: "first"},
		{Role: llm.RoleAssistant, Content: "a"},
		{Role: llm.RoleAssistant, Content: "b"},
		{Role: llm.RoleUser, Content: "second"},
	}
	c := &jevCompactor{asker: uniformAsker{p: 0.99}}
	units := c.BuildUnits(msgs)
	drop, err := c.ClassifyOmissions(context.Background(), units)
	require.NoError(t, err)
	sel := selectKept(msgs, units, drop)

	var contents []string
	for _, m := range sel.kept {
		contents = append(contents, m.Content)
	}
	assert.Equal(t, []string{"first", "second"}, contents,
		"pinned messages survive in their original order")
}

// TestClassifyOmissions_ErrorKeepsEverything_Negative: a decision-model failure
// must never drop content. The caller falls back to summarizing.
func TestClassifyOmissions_ErrorKeepsEverything_Negative(t *testing.T) {
	msgs := history()
	c := &jevCompactor{asker: uniformAsker{err: errors.New("connection refused")}}
	units := c.BuildUnits(msgs)

	drop, err := c.ClassifyOmissions(context.Background(), units)
	assert.Error(t, err)
	assert.Nil(t, drop, "an error yields no drop set")

	sel := selectKept(msgs, units, drop)
	assert.Equal(t, len(msgs), len(sel.kept), "everything is kept")
	assert.Zero(t, sel.omitted)
}

// TestClassifyOmissions_LowConfidenceKeeps_Negative: silence is not permission to
// drop. A coin-flip verdict keeps the chunk.
func TestClassifyOmissions_LowConfidenceKeeps_Negative(t *testing.T) {
	msgs := history()
	c := &jevCompactor{asker: uniformAsker{p: 0.5}}
	units := c.BuildUnits(msgs)
	drop, err := c.ClassifyOmissions(context.Background(), units)
	require.NoError(t, err)
	assert.Empty(t, drop, "an uncertain answer drops nothing")
}

// TestBuildUnits_PinsSystemAndUser_Negative: both roles are structural — dropping
// a system message can invalidate the conversation, and dropping a user message
// is amnesia.
func TestBuildUnits_PinsSystemAndUser_Negative(t *testing.T) {
	c := &jevCompactor{}
	units := c.BuildUnits([]llm.Message{
		{Role: llm.RoleSystem, Content: "you are a coding agent"},
		{Role: llm.RoleUser, Content: "do the thing"},
		{Role: llm.RoleAssistant, Content: "done"},
	})
	require.GreaterOrEqual(t, len(units), 3)
	assert.True(t, units[0].pinned, "system is pinned")
	assert.True(t, units[1].pinned, "user is pinned")
	assert.False(t, units[2].pinned, "assistant prose is a candidate")
}

// TestJevCompactDropped_UnconfiguredReturnsNil_Negative: no decision model means
// no opinion — the caller must fall back to the LLM summary, never to dropping.
func TestJevCompactDropped_UnconfiguredReturnsNil_Negative(t *testing.T) {
	// newJevCompactor() returns nil when jev.Configured() is false, which is the
	// state in tests: no jev section, no TYPESAFE_API_KEY.
	if jev.Configured() {
		t.Skip("a decision model is configured in this environment")
	}
	assert.Nil(t, jevCompactDropped(context.Background(), history()),
		"an unconfigured decision model yields no selection")
}

// TestOmittedMarker_Negative: the marker names how much went and what to do.
func TestOmittedMarker_Negative(t *testing.T) {
	assert.Empty(t, omittedMarker(0, 10), "nothing dropped, no marker")

	m := omittedMarker(7, 20)
	assert.Contains(t, m, "7")
	assert.Contains(t, m, "20")
	assert.Contains(t, m, "re-read", "it tells the model how to recover")
}

// TestBuildUnits_CapsQuestionCount_Negative: the classifier must stay cheaper
// than the summary it replaces, so a huge history cannot become a huge request.
func TestBuildUnits_CapsQuestionCount_Negative(t *testing.T) {
	msgs := make([]llm.Message, 0, 500)
	for i := 0; i < 500; i++ {
		msgs = append(msgs, llm.Message{Role: llm.RoleAssistant, Content: "a short assistant line"})
	}
	c := &jevCompactor{}
	units := c.BuildUnits(msgs)
	assert.LessOrEqual(t, len(units), maxCompactChunks,
		"500 messages must not become 500 questions")
}

// TestClassifyOmissions_ActsOnModerateVerdicts_Positive is the regression pin for a
// floor set above what the wire actually produces.
//
// The hosted API answers a noul as a bare probability, so Certainty() is
// max(p, 1-p). A routine tool result measured noul 0.58 — a genuine "yes, this is
// droppable" — and a 0.70 floor discarded it. Compaction then kept everything it
// should have dropped and silently looked as though JEV were switched off.
func TestClassifyOmissions_ActsOnModerateVerdicts_Positive(t *testing.T) {
	msgs := []llm.Message{
		{Role: llm.RoleUser, Content: "run the tests"},
		{Role: llm.RoleTool, Content: "ok  github.com/x/a  0.1s\nok  x/b  0.2s"},
	}
	// 0.58 is the measured value for a routine result — above the floor, so the
	// tool message must be dropped.
	c := &jevCompactor{asker: uniformAsker{p: 0.58}}
	units := c.BuildUnits(msgs)

	drop, err := c.ClassifyOmissions(context.Background(), units)
	require.NoError(t, err)
	require.NotEmpty(t, drop, "a 0.58 droppable verdict must act, not be discarded")

	sel := selectKept(msgs, units, drop)
	assert.Len(t, sel.kept, 1, "the routine tool output is dropped")
	assert.Equal(t, "run the tests", sel.kept[0].Content)
}
