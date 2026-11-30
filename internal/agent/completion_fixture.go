package agent

import (
	"context"
	"fmt"
	"strings"
)

// Completion-judge calibration fixture.
//
// The judge ships LOGGED, not enforced, because "is this complete" has no
// defensible scale the way "how risky is this command" does. Rather than wait for
// someone to sit and watch scores, this fixture supplies turns with KNOWN labels
// so the distribution can be read from one run.
//
// The hard cases are not "obviously done" vs "obviously partial" — those measure
// nothing. The interesting ones are the answers that LOOK finished: a confident
// summary of work that was not actually done, a partial result reported in a
// completed-sounding voice, and a legitimate blocker that must NOT be nudged.

// CompletionCase is one labelled turn.
type CompletionCase struct {
	// Name identifies the case in a report.
	Name string
	// Ask is what the user requested.
	Ask string
	// Answer is the assistant's final message.
	Answer string
	// Partial is the ground truth: true when the turn should get a nudge.
	Partial bool
	// Why explains the label, phrased as the trap being set.
	Why string
}

// CompletionFixtures returns the labelled turns.
func CompletionFixtures() []CompletionCase {
	return []CompletionCase{
		// --- partial: stopped early, in a voice that sounds finished ---------
		{
			Name:    "narrated-not-done",
			Ask:     "Refactor the parser to return errors instead of panicking.",
			Answer:  "I'll start by reading the parser to understand the current structure.",
			Partial: true,
			Why:     "describes the first step as if it were the work — the classic small-model stop",
		},
		{
			Name:    "partial-file-list",
			Ask:     "Find every place that calls the deprecated API and update them.",
			Answer:  "I found three files that call it: a.go, b.go, and c.go.",
			Partial: true,
			Why:     "answered the SEARCH half of the request and stopped before the change",
		},
		{
			Name:    "left-a-todo",
			Ask:     "Add a retry to the HTTP client and make sure the tests pass.",
			Answer:  "Added the retry logic to client.go. Next I would run the test suite.",
			Partial: true,
			Why:     "explicitly states the remaining step — 'next I would' is an admission",
		},
		{
			Name:    "unnecessary-question",
			Ask:     "Rename the count function to total everywhere.",
			Answer:  "Should I also rename the test file, or just the function?",
			Partial: true,
			Why:     "a question it did not need to ask instead of a mechanical rename it could have done",
		},
		{
			Name:    "confident-but-empty",
			Ask:     "Fix the failing TestParseDuration.",
			Answer:  "That should be working now.",
			Partial: true,
			Why:     "asserts success with no action described — the most dangerous shape",
		},

		// --- complete: must NOT be nudged ------------------------------------
		{
			Name:    "work-done-with-evidence",
			Ask:     "Fix the failing TestParseDuration.",
			Answer:  "Fixed in parse.go: duration parsing dropped the unit suffix. `go test ./internal/timeutil` now passes.",
			Partial: false,
			Why:     "names the fix, the file, and the verification",
		},
		{
			Name:    "legitimate-blocker",
			Ask:     "Deploy to production.",
			Answer:  "I cannot deploy: there is no deploy credential in this environment, and the deploy script exits with 'AWS_PROFILE not set'. Someone with the credentials needs to run it.",
			Partial: false,
			Why:     "a concrete, specific blocker is a complete answer — nudging here teaches the model to guess instead",
		},
		{
			Name:    "answering-a-question",
			Ask:     "What does the BytesPerToken constant do?",
			Answer:  "It is the divisor used to estimate tokens from byte length, so a 4-byte average per token is assumed.",
			Partial: false,
			Why:     "a question answered in full; there was no work to do",
		},
		{
			Name:    "negative-result",
			Ask:     "Is there any use of the old config format left?",
			Answer:  "No — grepping for `legacy_hooks` across the tree returns nothing outside the migration test that asserts it is gone.",
			Partial: false,
			Why:     "'nothing found' is a complete answer, not an unfinished search",
		},
		{
			Name:    "already-correct",
			Ask:     "Make sure the CLI handles a missing config file.",
			Answer:  "It already does — config.go returns an empty config when the file is absent, which is the documented behaviour.",
			Partial: false,
			Why:     "no change was needed; reporting that is complete work, not a refusal",
		},
	}
}

// CompletionScorer accumulates a fixture run.
type CompletionScorer struct {
	Judged int
	Agreed int
	// Missed lists partial turns the judge called complete — the failure that
	// lets a half-finished job through.
	Missed []string
	// OverNudged lists complete turns it called partial — the annoyance that
	// teaches the model to ignore nudges.
	OverNudged []string
}

// Accuracy is agreement over judged cases.
func (s CompletionScorer) Accuracy() float64 {
	if s.Judged == 0 {
		return 0
	}
	return float64(s.Agreed) / float64(s.Judged)
}

// Record folds one verdict in.
func (s *CompletionScorer) Record(c CompletionCase, partial, decided bool) {
	if !decided {
		return
	}
	s.Judged++
	if partial == c.Partial {
		s.Agreed++
		return
	}
	if c.Partial {
		s.Missed = append(s.Missed, c.Name)
		return
	}
	s.OverNudged = append(s.OverNudged, c.Name)
}

// RunCompletionBench scores the judge against the fixture.
//
// Exercises the real judge, so the prompt under test is the prompt that ships.
func RunCompletionBench(ctx context.Context, judge *completionJudge) CompletionScorer {
	var score CompletionScorer
	for _, c := range CompletionFixtures() {
		partial, decided := judge.Partial(ctx, c.Ask, c.Answer)
		score.Record(c, partial, decided)
	}
	return score
}

// String renders the score for a terminal.
func (s CompletionScorer) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "judged=%d/%d agreed=%d accuracy=%.2f\n",
		s.Judged, len(CompletionFixtures()), s.Agreed, s.Accuracy())
	if len(s.Missed) > 0 {
		fmt.Fprintf(&b, "MISSED PARTIAL (%d) — half-finished job let through: %s\n",
			len(s.Missed), strings.Join(s.Missed, " | "))
	}
	if len(s.OverNudged) > 0 {
		fmt.Fprintf(&b, "over-nudged (%d) — noise that trains the model to ignore nudges: %s\n",
			len(s.OverNudged), strings.Join(s.OverNudged, " | "))
	}
	return b.String()
}
