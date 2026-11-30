package memstore

import (
	"context"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/damien1141/a1/internal/llm/jev"
	"github.com/damien1141/a1/internal/project"
)

// Cosine-merge band resolution.
//
// Insert merges a new memory into an existing one above a 0.90 cosine
// similarity. That threshold is a LEXICAL proxy, and it fails in both
// directions: "prefers tabs" and "hates spaces" embed close enough to merge as
// duplicates when they are the same fact worded differently, while "uses Neovim"
// and "uses Neovim with a custom Lua config" sit farther apart than they should —
// the second is strictly more information and gets stored separately.
//
// The fix is NOT to move the threshold: 0.75–0.90 is where paraphrases live, and
// a lexical number cannot resolve meaning either way. A decision model can, for
// one call and zero output tokens.
//
// CALIBRATION RULE (see TODO.md): the band is LOGGED, not enforced, until the
// score distribution has been read on real traffic. A threshold picked without
// data is a guess wearing a number. Set A1_LOG_DEDUPE_BAND=1 to see the band.

const (
	// dedupeBandLow and dedupeBandHigh bracket the ambiguous similarity range.
	// Below dedupeBandLow two memories are clearly distinct; above
	// dedupeBandHigh the lexical merge has always been right.
	dedupeBandLow  = 0.75
	dedupeBandHigh = 0.90

	// dedupeBandFloor is the minimum certainty a verdict needs before it is acted
	// on. Calibrated against the live endpoint: a noul arrives as a bare
	// probability, so this is a floor on max(p, 1-p) — "how decided is it".
	dedupeBandFloor = jev.FloorStandard

	// dedupeBandTimeout bounds one band question.
	dedupeBandTimeout = 3 * time.Second
)

// inDedupeBand reports whether a similarity score is ambiguous enough to be worth
// asking about.
func inDedupeBand(cos float64) bool {
	return cos >= dedupeBandLow && cos < dedupeBandHigh
}

// dedupeBandLogging reports whether the calibration log is on. Deliberately a
// separate env var from A1_DEBUG: the band log is meant to be left on for a
// while to gather a distribution, including in runs that are not otherwise
// noisy.
func dedupeBandLogging() bool {
	v := strings.TrimSpace(os.Getenv("A1_LOG_DEDUPE_BAND"))
	return v == "1" || strings.EqualFold(v, "true")
}

// bandAsker is the seam, so the resolution is testable without a live model.
type bandAsker interface {
	SystemOneWithOptions(context.Context, any, jev.Questions, jev.Options) (jev.Response, error)
}

// resolveDedupeBand decides whether a candidate memory should merge into the
// existing one, for similarities inside the ambiguous band.
//
// Returns (merge, known). known=false means the decision model could not answer —
// unconfigured, error, timeout, or an indecisive verdict — and the caller must
// fall back to the existing threshold behaviour. A memory system that silently
// changed its merge policy because a model was down would corrupt the store.
func resolveDedupeBand(
	ctx context.Context,
	asker bandAsker,
	existing, candidate string,
) (merge, known bool) {
	if asker == nil || strings.TrimSpace(existing) == "" || strings.TrimSpace(candidate) == "" {
		return false, false
	}
	qCtx, cancel := context.WithTimeout(ctx, dedupeBandTimeout)
	defer cancel()

	// QUESTION SHAPE — measured, not guessed. Probing this endpoint
	// (cmd/jevbench) showed that a direct "do these state the same fact?" scores
	// near-zero for EVERY pair, identical text included: the model treats a bare
	// question about two strings as a weak signal and answers ~0.01 regardless.
	//
	// What works is a SITUATION with the model's own framing — "it already stored
	// X, it is about to store Y, is Y a duplicate" — which moved probabilities into
	// a usable 0.2–0.8 range and lifted fixture accuracy from 0.50 (the
	// always-keep-apart baseline) to 0.70.
	//
	// Asked in BOTH orderings and averaged, because order alone moved one pair from
	// 0.410 to 0.737.
	first, err := asker.SystemOneWithOptions(qCtx,
		map[string]any{"purpose": "judging whether two stored notes about a user are the same fact"},
		jev.Questions{"duplicate": dedupeQuestion(existing, candidate)},
		jev.Options{})
	if err != nil {
		return false, false
	}
	second, err := asker.SystemOneWithOptions(qCtx,
		map[string]any{"purpose": "judging whether two stored notes about a user are the same fact"},
		jev.Questions{"duplicate": dedupeQuestion(candidate, existing)},
		jev.Options{})
	if err != nil {
		return false, false
	}
	answerOf := func(r jev.Response) (jev.Answer, bool) {
		a, ok := r.Nouls()["duplicate"]
		return a, ok
	}
	a1, ok1 := answerOf(first)
	a2, ok2 := answerOf(second)
	if !ok1 || !ok2 {
		return false, false
	}
	// Certainty gates on the more decisive of the two — the ordering that the model
	// read clearly is the one whose confidence means something.
	certainty := math.Max(a1.Certainty(), a2.Certainty())
	if certainty < dedupeBandFloor {
		return false, false
	}
	return (a1.Noul+a2.Noul)/2 >= 0.5, true
}

// dedupeQuestion phrases the duplicate test as a situation rather than a bare
// comparison. See the caller for why the shape matters.
func dedupeQuestion(one, two string) jev.Noul {
	return jev.Noul{
		Instructions: "An assistant stores notes about its user. It already stored:\n\n    " + one +
			"\n\nIt is about to store:\n\n    " + two +
			"\n\nIs the second note a DUPLICATE of the first — the same fact, such that storing it too would be redundant and the two could be merged into one note without losing anything?",
		Criteria: &jev.NoulCriteria{
			True:  "duplicate: both notes convey the same fact. One is a rewording, a shorter or longer version of the same statement, or the same fact plus a reason. Merging them loses nothing.",
			False: "not a duplicate: the second note conveys a DIFFERENT fact — a different project, tool, setting or scope, or an additional detail the first note does not contain. Merging would lose information.",
		},
	}
}

// bandNote renders the calibration log line for one band observation.
func bandNote(cos float64, merge, known bool) string {
	verdict := "unjudged"
	switch {
	case !known:
		verdict = "unjudged"
	case merge:
		verdict = "merge"
	default:
		verdict = "distinct"
	}
	return "dedupe-band: cos=" + trimFloat(cos) + " verdict=" + verdict
}

// trimFloat renders a similarity to three decimals.
func trimFloat(f float64) string {
	return strconv.FormatFloat(f, 'f', 3, 64)
}

// bandAskerFromEnv returns the configured decision model, or nil when none is
// set up. Resolved per call so a config edit takes effect without a restart —
// the same discipline as every other JEV call site.
func bandAskerFromEnv() bandAsker {
	if !jev.Configured() {
		return nil
	}
	return jev.NewConfiguredAsker()
}

// DedupeBandMode resolves what the model is allowed to do about an ambiguous
// match. Read from config per call so a change takes effect without a restart.
//
//   - "log" (default) — ask and record, decide nothing. The fixture measures a real
//     false positive on near-identical strings, and a wrong merge is irreversible.
//   - "merge" — the model may decide. Opt in.
//   - "off" — do not ask at all.
//
// There is deliberately no mode where the model may SPLIT a pair the threshold
// would have merged: that is the direction the fixture does not support, and its
// failure (a duplicate) is cheaper than the call.
func dedupeBandMode() string {
	proj := project.GetDefaultProject()
	if proj == nil || proj.Config() == nil {
		// No config: LOG, matching the configured default. This fallback said
		// "merge" and quietly overrode the safe default in headless and test
		// contexts — the exact place where nobody would notice a destroyed fact.
		return "log"
	}
	return proj.Config().Memory.DedupeBandMode()
}
