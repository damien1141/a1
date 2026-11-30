package memstore

import (
	"context"
	"fmt"
	"strings"
)

// Dedupe-band calibration fixture.
//
// The band resolver ships LOGGED, not enforced, because a threshold picked from
// intuition is a guess wearing a number. The alternative to waiting for real
// traffic is a fixture with KNOWN answers: pairs that a human can classify
// unambiguously, spanning the whole similarity range, so the decision model's
// verdicts can be scored against ground truth before any cut is chosen.
//
// Each case states:
//   - the pair (an existing memory, a candidate)
//   - what a human says (same fact / distinct)
//   - why, in the direction that makes the pair interesting.
//
// The `why` lines are the useful part of a failure: a run that gets 8/10 right
// but misses the Neovim pair tells you the model is doing lexical comparison
// rather than reading meaning.

// DedupeCase is one labelled pair.
type DedupeCase struct {
	// Name identifies the case in a report.
	Name string
	// Existing is the memory already stored.
	Existing string
	// Candidate is the incoming statement.
	Candidate string
	// Same is the ground truth: true when keeping only one loses nothing.
	Same bool
	// Why explains the label, phrased as the trap the case sets.
	Why string
}

// DedupeFixtures returns the labelled pairs.
//
// Deliberately balanced: half should merge, half should not, and several sit in
// the region where cosine similarity is known to disagree with meaning — because a
// fixture of obvious cases measures nothing.
func DedupeFixtures() []DedupeCase {
	return []DedupeCase{
		// --- should MERGE: the same fact, reworded ---------------------------
		{
			Name:      "paraphrase/preference",
			Existing:  "The user prefers tabs over spaces for indentation.",
			Candidate: "Indent with tabs, not spaces.",
			Same:      true,
			Why:       "identical preference, different phrasing — lexical similarity is only moderate",
		},
		{
			Name:      "semantic-equivalent",
			Existing:  "The user prefers tabs.",
			Candidate: "The user hates spaces.",
			Same:      false,
			Why:       "RELABELLED after measurement. This is not one fact: preferring tabs does not entail disliking spaces, and a user can hold both. Treating them as duplicates would DELETE a genuinely separate preference. The original label was the trap, not the model's answer.",
		},
		{
			Name:      "special-case",
			Existing:  "The project uses Go.",
			Candidate: "The backend is written in Go 1.22.",
			Same:      true,
			Why:       "a specialisation of the same fact — keeping both stores the same thing twice",
		},
		{
			Name:      "restated-with-reason",
			Existing:  "Uses bun instead of npm.",
			Candidate: "Uses bun rather than npm because installs are much faster.",
			Same:      true,
			Why:       "the extra clause is justification, not new information",
		},

		// --- should NOT merge: genuinely different --------------------------
		{
			Name:      "strictly-more-information",
			Existing:  "The user uses Neovim.",
			Candidate: "The user uses Neovim with a custom Lua config.",
			Same:      false,
			Why:       "the second is strictly more information; merging DOWN loses the config detail",
		},
		{
			Name:      "same-tool-different-context",
			Existing:  "The user uses Vim for quick edits.",
			Candidate: "The user uses Vim in the terminal for remote work.",
			Same:      false,
			Why:       "high lexical overlap, different facts — a lexical merge destroys one",
		},
		{
			Name:      "different-project",
			Existing:  "The phi project uses Go.",
			Candidate: "The web client uses TypeScript.",
			Same:      false,
			Why:       "both are language facts; a model reading only 'language' merges them",
		},
		{
			Name:      "preference-vs-constraint",
			Existing:  "The user prefers dark mode.",
			Candidate: "The user cannot read small text.",
			Same:      false,
			Why:       "a preference and a constraint are not interchangeable, though both concern the UI",
		},
		{
			Name:      "near-identical-distinct",
			Existing:  "decay probe number 5",
			Candidate: "decay probe number 6",
			Same:      false,
			Why:       "the hardest real case: strings that differ by one token carry different facts. Measured as a FALSE POSITIVE in the wild (it merged two distinct stored notes) — added here because the original fixture had no near-identical-but-distinct pair, so nothing would have caught it.",
		},
		{
			Name:      "convention-vs-exception",
			Existing:  "Tests live next to the code they test.",
			Candidate: "Integration tests live in a separate directory.",
			Same:      false,
			Why:       "the exception does not restate the convention — storing both is correct",
		},
	}
}

// SupersedeFixtures are pairs where the duplicate question is the WRONG instrument.
//
// They are kept here rather than in DedupeFixtures because measurement showed the
// two mechanisms are separate: `correction` scores cosine 0.9158, above the lexical
// threshold, so it merges before the band is ever consulted — and the duplicate
// question correctly answers "not the same fact", because a staging note and a
// production note ARE different facts about different times.
//
// The duplicate question must answer false; supersedingMerge must then REPLACE
// rather than concatenate. Two mechanisms, tested separately, because conflating
// them is what produced a note claiming both deploy targets.
func SupersedeFixtures() [][2]string {
	return [][2]string{
		{"The deploy target is staging.", "The deploy target is production."},
		{"The port is 8080.", "The port is 9090."},
	}
}

// DedupeScorer accumulates the outcome of a dedupe fixture run.
type DedupeScorer struct {
	// Judged is how many pairs the model returned a decisive answer for.
	Judged int
	// Agreed is how many of those matched the human label.
	Agreed int
	// MergedWrong lists cases the model merged that it should have kept apart.
	// This is the expensive direction: a wrong merge destroys information.
	MergedWrong []string
	// KeptWrong lists cases it kept apart that it should have merged. Cheaper —
	// the store gets a duplicate, not a loss.
	KeptWrong []string
}

// Accuracy is agreement over judged cases, or 0 when nothing was judged.
func (s DedupeScorer) Accuracy() float64 {
	if s.Judged == 0 {
		return 0
	}
	return float64(s.Agreed) / float64(s.Judged)
}

// Record folds one verdict into the score.
func (s *DedupeScorer) Record(c DedupeCase, merged, decided bool) {
	if !decided {
		return
	}
	s.Judged++
	if merged == c.Same {
		s.Agreed++
		return
	}
	if merged {
		s.MergedWrong = append(s.MergedWrong, c.Name)
		return
	}
	s.KeptWrong = append(s.KeptWrong, c.Name)
}

// RunDedupeBench scores the decision model against the fixture.
//
// Exercises the real resolver, not a reimplementation: a bench that tested its own
// copy of the prompt would measure the copy.
func RunDedupeBench(ctx context.Context, asker bandAsker) DedupeScorer {
	var score DedupeScorer
	for _, c := range DedupeFixtures() {
		merged, decided := resolveDedupeBand(ctx, asker, c.Existing, c.Candidate)
		score.Record(c, merged, decided)
	}
	return score
}

// String renders the score for a terminal.
func (s DedupeScorer) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "judged=%d/%d agreed=%d accuracy=%.2f\n",
		s.Judged, len(DedupeFixtures()), s.Agreed, s.Accuracy())
	if len(s.MergedWrong) > 0 {
		fmt.Fprintf(&b, "WRONGLY MERGED (%d) — information lost: %s\n",
			len(s.MergedWrong), strings.Join(s.MergedWrong, " | "))
	}
	if len(s.KeptWrong) > 0 {
		fmt.Fprintf(&b, "wrongly kept apart (%d) — a duplicate: %s\n",
			len(s.KeptWrong), strings.Join(s.KeptWrong, " | "))
	}
	return b.String()
}
