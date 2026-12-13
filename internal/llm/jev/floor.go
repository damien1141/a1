package jev

// Confidence floors, in one place.
//
// Every gate that acts on a decision-model answer needs a threshold, and writing
// that number at the call site is how four of them silently died: the hosted wire
// sends a noul as a bare probability with no `confidence` field, so
// Answer.Certainty() falls back to max(p, 1-p) — which lands in 0.5–0.9 for real
// answers, not near 1.0. A floor written as though confidence were 1.0-scaled
// (0.70, 0.75) therefore discarded EVERY verdict, and the feature looked like a
// careful system declining to act rather than a broken one.
//
// These constants are the measured range, not intuitions. They were derived by
// running cmd/jevbench and the site probes against a live endpoint and recording
// what the wire actually returns for clear verdicts:
//
//	site                      measured certainty    floor
//	boundary (compaction cut) 0.78 for a clean fold  FloorStandard
//	compaction omission       0.58 for "droppable"  FloorStandard
//	memory dedupe band        0.51–0.81             FloorStandard
//	turn completion           0.58–0.89             FloorStandard
//	learning admission        0.83                  FloorStandard
//	role selection            0.32 for a clear pick FloorLenient
//
// FloorStandard is the default: it admits every measured clear verdict with room
// to spare. FloorLenient exists only for role selection, whose answers come back
// markedly less confident because the question offers no criteria map — and whose
// guard against a bad answer is not the floor but the candidate-name check that
// follows it.
const (
	// FloorStandard is the minimum Certainty for acting on a verdict. Matches
	// what boundary_jev has used since before the other sites existed — it was
	// right, and the others were copied from a wrong assumption.
	FloorStandard = 0.55

	// FloorLenient admits low-confidence answers. Only for sites where the real
	// protection is a deterministic check AFTER the answer (role selection rejects
	// any model name that is not a configured candidate), so the floor only has to
	// reject a coin flip.
	FloorLenient = 0.30

	// FloorConservative requires near-unanimity. For sites where the two failure
	// directions are NOT symmetric and acting on a wrong answer is the expensive
	// one — learning admission, where a wrong skip loses a durable lesson while a
	// wrong review only costs a fork. Measured at 0.83 for a clear verdict, so
	// this admits real answers while rejecting hedged ones.
	FloorConservative = 0.70

	// FloorEscalate is the floor below which a decision-model verdict is not
	// trusted enough to act on — and the call site escalates to the session
	// LLM for the decision instead of discarding it. It sits inside the
	// measured clear-verdict band (0.51–0.89): answers the wire lands below
	// it are genuinely hedged, not merely uncalibrated, which is exactly the
	// band worth a second opinion from the model that owns the context.
	FloorEscalate = 0.60
)

// Decisive reports whether an answer meets the given floor.
//
// Use this instead of comparing Certainty() inline: the inline comparison is
// exactly the shape that broke four times, and routing through one function means
// a future floor change (or a new wire behaviour) is one edit, not six.
func (a Answer) Decisive(floor float64) bool {
	return a.Certainty() >= floor
}

// BeyondFloor reports how far past the floor an answer landed, or 0 when it did
// not clear it. For calibration logging: the distribution of margins is what tells
// you whether a floor is set correctly, and margins are not recoverable from a
// pass/fail count.
func (a Answer) BeyondFloor(floor float64) float64 {
	c := a.Certainty()
	if c < floor {
		return 0
	}
	return c - floor
}
