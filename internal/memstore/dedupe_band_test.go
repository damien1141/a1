package memstore

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/damien1141/a1/internal/llm/jev"
	"github.com/damien1141/a1/internal/project"
)

// bandStub answers every question with one noul probability, or an error.
//
// The resolver asks the SAME question twice in both orderings (order alone moved a
// pair by 0.3 in measurement), so a uniform stub is the right shape: both calls
// answer identically and the average is that value.
type bandStub struct {
	p   float64
	err error
}

func (b bandStub) SystemOneWithOptions(context.Context, any, jev.Questions, jev.Options) (jev.Response, error) {
	if b.err != nil {
		return jev.Response{}, b.err
	}
	return jev.Response{Answers: map[string]jev.Answer{
		"duplicate": {Type: jev.AnswerNoul, Noul: b.p},
	}}, nil
}

// TestInDedupeBand_Bounds_Differential pins the band edges: below is clearly
// distinct, at-or-above the high edge the lexical merge has always been right.
func TestInDedupeBand_Bounds_Differential(t *testing.T) {
	assert.False(t, inDedupeBand(0.0))
	assert.False(t, inDedupeBand(0.749))
	assert.True(t, inDedupeBand(0.75), "low edge is inside")
	assert.True(t, inDedupeBand(0.82))
	assert.True(t, inDedupeBand(0.899))
	assert.False(t, inDedupeBand(0.90), "high edge belongs to the confident merge")
	assert.False(t, inDedupeBand(0.99))
}

// TestResolveDedupeBand_Merge_Positive: a paraphrase above the confidence floor
// merges.
func TestResolveDedupeBand_Merge_Positive(t *testing.T) {
	merge, known := resolveDedupeBand(context.Background(),
		bandStub{p: 0.95},
		"prefers tabs", "hates spaces")
	assert.True(t, known)
	assert.True(t, merge)
}

// TestResolveDedupeBand_Distinct_Positive: two genuinely different facts stay
// separate even at high cosine.
func TestResolveDedupeBand_Distinct_Positive(t *testing.T) {
	merge, known := resolveDedupeBand(context.Background(),
		bandStub{p: 0.05},
		"uses Neovim", "uses Neovim with a custom Lua config")
	assert.True(t, known)
	assert.False(t, merge, "the second is strictly more information")
}

// TestResolveDedupeBand_IndecisiveIsUnknown_Negative: an indecisive verdict is not
// permission to merge two memories.
func TestResolveDedupeBand_IndecisiveIsUnknown_Negative(t *testing.T) {
	merge, known := resolveDedupeBand(context.Background(),
		bandStub{p: 0.5},
		"a", "b")
	assert.False(t, known, "p=0.5 is not a verdict")
	assert.False(t, merge)
}

// TestResolveDedupeBand_ErrorIsUnknown_Negative is the load-bearing fallback: a
// memory store must not change its merge policy because a model is down.
func TestResolveDedupeBand_ErrorIsUnknown_Negative(t *testing.T) {
	merge, known := resolveDedupeBand(context.Background(),
		bandStub{err: errors.New("connection refused")},
		"a", "b")
	assert.False(t, known)
	assert.False(t, merge)
}

// TestResolveDedupeBand_NoAskerIsUnknown_Negative: unconfigured is the common
// case and must be inert.
func TestResolveDedupeBand_NoAskerIsUnknown_Negative(t *testing.T) {
	merge, known := resolveDedupeBand(context.Background(), nil, "a", "b")
	assert.False(t, known)
	assert.False(t, merge)
}

// TestBandNote_LogsTheDistribution_Differential: the calibration log must carry
// the score, or it cannot be used to pick a threshold.
func TestBandNote_LogsTheDistribution_Differential(t *testing.T) {
	assert.Contains(t, bandNote(0.812, true, true), "0.812")
	assert.Contains(t, bandNote(0.812, true, true), "merge")
	assert.Contains(t, bandNote(0.812, false, true), "distinct")
	assert.Contains(t, bandNote(0.812, false, false), "unjudged")
}

// orderStub answers differently depending on which fact came first, proving the
// resolver asks both orderings and averages them.
type orderStub struct {
	firstAnswer float64 // probability when "alpha" leads
	calls       int
}

func (o *orderStub) SystemOneWithOptions(_ context.Context, _ any, qs jev.Questions, _ jev.Options) (jev.Response, error) {
	o.calls++
	p := o.firstAnswer
	if o.calls%2 == 0 {
		p = 1 - o.firstAnswer // reversed ordering disagrees
	}
	return jev.Response{Answers: map[string]jev.Answer{
		"duplicate": {Type: jev.AnswerNoul, Noul: p},
	}}, nil
}

// TestResolveDedupeBand_AsksBothOrderings_Positive: ordering alone moved a measured
// pair from 0.410 to 0.737, so the answer is the average of both — and the call
// count proves both were made.
func TestResolveDedupeBand_AsksBothOrderings_Positive(t *testing.T) {
	stub := &orderStub{firstAnswer: 0.9}
	merge, known := resolveDedupeBand(context.Background(), stub, "alpha", "beta")
	assert.True(t, known)
	assert.Equal(t, 2, stub.calls, "both orderings are asked")
	// 0.9 and 0.1 average to 0.5, which is the merge boundary.
	assert.True(t, merge, "the average lands at the boundary and merges")
}

// TestDedupeQuestion_IsASituationNotAQuestion_Negative pins the shape that was
// measured to work. A bare "do these state the same fact?" scored near-zero for
// every pair — identical text included — because the model treats a direct
// comparison of two quoted strings as a weak signal. This test exists so a future
// edit does not quietly revert to the shape that did not discriminate.
func TestDedupeQuestion_IsASituationNotAQuestion_Negative(t *testing.T) {
	q := dedupeQuestion("existing fact", "candidate fact")
	text, _ := q.Instructions.(string)

	assert.Contains(t, text, "already stored",
		"the situation framing is what made the scores usable")
	assert.Contains(t, text, "about to store")
	assert.Contains(t, text, "DUPLICATE",
		"the verdict word is stated in caps so it is not read as a synonym check")
	assert.NotNil(t, q.Criteria, "criteria define what true and false mean")
}

// TestDedupeBandMode_Resolves_Negative: unknown values do nothing rather than
// guess, and the default is "log", NOT "merge".
//
// It was "merge" until the near-identical-distinct fixture case measured a real
// false positive: "decay probe number 5" vs "number 6" merged, destroying a
// distinct stored fact. A wrong merge cannot be undone; a missed merge only leaves
// a duplicate. The safe default is to observe.
func TestDedupeBandMode_Resolves_Negative(t *testing.T) {
	cases := map[string]string{
		"":         "log", // observed default
		"merge":    "merge",
		"MERGE":    "merge",
		"log":      "log",
		"off":      "off",
		"  off  ":  "off",
		"nonsense": "log", // unknown: record but do not act
	}
	for in, want := range cases {
		cfg := project.MemoryConfig{DedupeBand: in}
		assert.Equal(t, want, cfg.DedupeBandMode(), "input %q", in)
	}
}

// TestResolveDedupeBand_ActsOnWireCertainty_Positive is the regression pin for the
// floor-vs-wire bug.
//
// The hosted model answers a noul as a bare probability with no confidence field,
// so Certainty() is max(p, 1-p). Measured values for a clear verdict land around
// 0.51–0.81, NOT near 1.0 — a 0.70 floor (the original) discarded most answers and
// the band silently never fired.
//
// 0.58 is a measured wire value for a moderate-but-real verdict; it must act.
func TestResolveDedupeBand_ActsOnWireCertainty_Positive(t *testing.T) {
	merge, known := resolveDedupeBand(context.Background(),
		bandStub{p: 0.58},
		"Uses bun instead of npm.", "Uses bun rather than npm because installs are faster.")
	assert.True(t, known, "a 0.58 verdict is decisive enough to act on")
	assert.True(t, merge, "and it merges, as the duplicate reading says")
}
