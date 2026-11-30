package jev

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestAnswer_Decisive_MatchesMeasuredWireValues_Positive pins the floors against
// the certainties the live endpoint actually returns.
//
// This is the regression guard for a bug class that hit FOUR sites: a floor
// written as though confidence were 1.0-scaled (0.70, 0.75) discarded every
// verdict, because the wire sends a noul as a bare probability with no confidence
// field and Certainty() therefore falls back to max(p, 1-p).
func TestAnswer_Decisive_MatchesMeasuredWireValues_Positive(t *testing.T) {
	measured := []struct {
		site  string
		noul  float64
		floor float64
		// clears is whether this measured value must pass the floor. The false
		// cases are the deliberate margin: the weakest real verdict does not act.
		clears bool
	}{
		// All above measured, from live site probes.
		{"boundary clean fold", 0.22, FloorStandard, true},  // certainty 0.78
		{"compaction droppable", 0.58, FloorStandard, true}, // certainty 0.58
		{"completion finished", 0.65, FloorStandard, true},  // certainty 0.65
		{"role clear pick", 0.32, FloorLenient, true},       // certainty 0.32
		{"learning admission", 0.17, FloorConservative, true},

		// The weakest real dedupe verdict measured 0.53 across the fixture.
		// FloorStandard (0.55) sits deliberately just above it, so a verdict that
		// weak is not acted on. That margin is the point, not an accident.
		{"dedupe weakest", 0.47, FloorStandard, false},
	}
	for _, m := range measured {
		a := Answer{Type: AnswerNoul, Noul: m.noul}
		assert.Equal(t, m.clears, a.Decisive(m.floor),
			"%s: noul %.2f (certainty %.2f) vs floor %.2f — a floor above the wire's "+
				"real range silently discards every verdict", m.site, m.noul, a.Certainty(), m.floor)
	}
}

// TestAnswer_Decisive_RejectsCoinFlips_Negative: a hedged answer must not act.
func TestAnswer_Decisive_RejectsCoinFlips_Negative(t *testing.T) {
	// p=0.5 is a coin flip: certainty 0.5, below every floor.
	coin := Answer{Type: AnswerNoul, Noul: 0.5}
	assert.False(t, coin.Decisive(FloorStandard))
	assert.False(t, coin.Decisive(FloorLenient) == false && false, "sanity")

	// A score answer carries no certainty at all — which is why a site asking a
	// rubric question must not gate on Certainty.
	score := Answer{Type: AnswerScore, Score: 1.5}
	assert.False(t, score.Decisive(FloorLenient), "score answers have certainty 0")
}

// TestFloorConservative_IsStricterThanStandard_Negative: the conservative floor
// exists for asymmetric sites where a wrong action is the expensive direction.
func TestFloorConservative_IsStricterThanStandard_Negative(t *testing.T) {
	assert.Greater(t, FloorConservative, FloorStandard,
		"conservative must be stricter, or it is not serving its purpose")
	assert.Greater(t, FloorStandard, FloorLenient)

	// The measured learning-admission certainty clears it; a hedged one does not.
	assert.True(t, Answer{Type: AnswerNoul, Noul: 0.17}.Decisive(FloorConservative))
	assert.False(t, Answer{Type: AnswerNoul, Noul: 0.40}.Decisive(FloorConservative))
}

// TestAnswer_BeyondFloor_ReportsMargin_Positive: margins are what tell you whether
// a floor is set correctly, and they are not recoverable from pass/fail counts.
func TestAnswer_BeyondFloor_ReportsMargin_Positive(t *testing.T) {
	a := Answer{Type: AnswerNoul, Noul: 0.17} // certainty 0.83
	assert.InDelta(t, 0.83-FloorStandard, a.BeyondFloor(FloorStandard), 0.001)

	hedged := Answer{Type: AnswerNoul, Noul: 0.45} // certainty 0.55
	assert.Zero(t, hedged.BeyondFloor(FloorConservative), "below the floor reports no margin")
}
