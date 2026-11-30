// Command jevbench scores the decision-model call sites against labelled fixtures.
//
// The dedupe band and the completion judge both ship LOGGED, not enforced, because
// a threshold picked from intuition is a guess wearing a number. Waiting for real
// traffic to read the distribution is one way to get evidence; a fixture with
// known answers is faster and repeatable.
//
//	go run ./cmd/jevbench            # both benches
//	go run ./cmd/jevbench dedupe     # one of: dedupe, completion
//
// Exit codes: 0 ran, 1 errored, 2 no decision model configured.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"

	"github.com/damien1141/a1/internal/agent"
	"github.com/damien1141/a1/internal/llm/jev"
	"github.com/damien1141/a1/internal/memstore"
	"github.com/damien1141/a1/internal/project"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	// A project config so the jev settings resolve the same way the harness
	// resolves them at runtime.
	if proj := project.GetDefaultProject(); proj != nil {
		_ = proj.LoadConfig()
	}

	if !jev.Configured() {
		fmt.Fprintln(os.Stderr, "jevbench: no decision model configured")
		fmt.Fprintln(os.Stderr, "  set the jev: section in config.yaml (provider: api|ollama) or TYPESAFE_API_KEY")
		os.Exit(2)
	}

	which := "all"
	if len(os.Args) > 1 {
		which = strings.ToLower(strings.TrimSpace(os.Args[1]))
	}

	failed := false
	switch which {
	case "all":
		failed = runAll(ctx)
	case "dedupe":
		if err := runDedupe(ctx); err != nil {
			fmt.Fprintln(os.Stderr, "dedupe:", err)
			failed = true
		}
	case "completion":
		if err := runCompletion(ctx); err != nil {
			fmt.Fprintln(os.Stderr, "completion:", err)
			failed = true
		}
	default:
		fmt.Fprintf(os.Stderr, "jevbench: unknown bench %q (want dedupe, completion, or nothing for both)\n", which)
		os.Exit(1)
	}
	if failed {
		os.Exit(1)
	}
}

// runAll runs both benches and reports whether either errored.
func runAll(ctx context.Context) bool {
	failed := false
	fmt.Println("=== dedupe band ===")
	if err := runDedupe(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "dedupe:", err)
		failed = true
	}
	fmt.Println()
	fmt.Println("=== completion judge ===")
	if err := runCompletion(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "completion:", err)
		failed = true
	}
	return failed
}

// runDedupe scores the cosine-band resolver.
func runDedupe(ctx context.Context) error {
	asker := jev.NewConfiguredAsker()
	score := memstore.RunDedupeBench(ctx, asker)
	fmt.Print(score.String())
	if score.Judged == 0 {
		return fmt.Errorf("the model returned no decisive verdicts on any case")
	}
	fmt.Println()
	fmt.Println(adviceDedupe(score))
	return nil
}

// runCompletion scores the turn-completion judge.
func runCompletion(ctx context.Context) error {
	judge := agent.NewCompletionJudgeForBench()
	score := agent.RunCompletionBench(ctx, judge)
	fmt.Print(score.String())
	if score.Judged == 0 {
		return fmt.Errorf("the model returned no decisive verdicts on any case")
	}
	fmt.Println()
	fmt.Println(adviceCompletion(score))
	return nil
}

// adviceDedupe turns the score into the decision the bench exists to support.
//
// The bar is not "high accuracy" — it is "no wrong merges". A wrong merge destroys
// a stored fact; a wrong split merely leaves a duplicate, which the next pass can
// clean up. So accuracy alone must never authorise enforcing this.
func adviceDedupe(s memstore.DedupeScorer) string {
	switch {
	case len(s.MergedWrong) == 0 && s.Accuracy() >= 0.85:
		return "→ no wrong merges and accuracy ≥ 0.85: safe to ENFORCE the band as a merge override."
	case len(s.MergedWrong) == 0:
		return "→ no wrong merges, but accuracy is low: the band would rarely fire. Safe to enforce, and worth a better question shape first to make it earn its call."
	case len(s.MergedWrong) == 1:
		return "→ one wrong merge: enforcing risks destroying a fact. Keep logging, or enforce only above the high lexical edge (≥0.85 cosine) where the model agrees with the threshold anyway."
	default:
		return "→ too many wrong merges: a wrong merge destroys information, so do NOT enforce. The plain lexical threshold is safer than this question shape."
	}
}

// adviceCompletion turns the score into a threshold recommendation.
func adviceCompletion(s agent.CompletionScorer) string {
	switch {
	case s.Accuracy() >= 0.9 && len(s.Missed) == 0:
		return "→ accuracy ≥ 0.90 with no missed partials: safe to wire the nudge with completionNudgeScore as written."
	case s.Accuracy() >= 0.8 && len(s.Missed) <= 1:
		return "→ usable: wire the nudge, but expect the occasional miss. Prefer a stricter score cut (raise completionNudgeScore) over a lower one."
	case len(s.Missed) > 2:
		return "→ misses too many partial turns: a nudge from this judge is noise. Keep logging only."
	default:
		return "→ over-nudging: it would fire on complete turns and teach the model to ignore nudges. Do NOT wire it."
	}
}
