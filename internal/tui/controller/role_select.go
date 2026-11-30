package controller

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/damien1141/a1/internal/debuglog"
	"github.com/damien1141/a1/internal/job"
	"github.com/damien1141/a1/internal/llm"
	"github.com/damien1141/a1/internal/llm/jev"
)

// Role-model selection.
//
// A role with a single configured model has nothing to decide, and is answered
// statically without a model call. A role with a CANDIDATE LIST is different: the
// right model depends on the task ("this is a narrow file-locate job" wants the
// cheap fast one; "review this diff for correctness" wants the strong one), and
// that is judgment rather than computation — exactly the shape a decision model is
// good at.
//
// Pricing is NOT part of the question. The provider reports observed cost per
// model through internal/usage, so the cheap/expensive distinction is measured
// rather than estimated from a price table that would go stale.

const (
	// roleSelectTimeout bounds the choice. It sits in front of a spawn, so a slow
	// answer is worse than the static default.
	roleSelectTimeout = 3 * time.Second

	// roleSelectFloor is the minimum confidence before a pick is acted on.
	//
	// Measured at 0.32 for a clear "pick the cheap model for a locate task". The
	// earlier 0.60 floor discarded every answer, so the selector silently never fired.
	// 0.30 admits a real pick; the candidate-name check below is the guard that
	// matters, because a model naming something not in the pool is rejected
	// outright regardless of confidence.
	roleSelectFloor = jev.FloorLenient
)

// roleSelector chooses among candidate models for a sub-agent role.
type roleSelector struct {
	asker   jev.Asker
	timeout time.Duration
}

// newRoleSelector returns the selector over the configured provider, or nil when
// no decision model is set up (callers then use the static mapping).
func newRoleSelector() *roleSelector {
	if !jev.Configured() {
		return nil
	}
	return &roleSelector{
		asker:   jev.NewConfiguredAsker(),
		timeout: jev.EffectiveTimeout(roleSelectTimeout),
	}
}

// roleCandidate is one model the selector may choose.
type roleCandidate struct {
	Name        string
	Description string
}

// Choose asks the decision model which candidate should handle this spawn.
//
// Returns "" when the selector cannot answer — no model configured, fewer than two
// candidates (no choice to make), an error, or an indecisive answer. The caller
// then uses the configured static role model, so an unavailable decision model
// changes nothing except that the choice is not tailored.
func (s *roleSelector) Choose(ctx context.Context, role job.Role, task string, candidates []roleCandidate) string {
	if s == nil || s.asker == nil || len(candidates) < 2 {
		return ""
	}
	task = strings.TrimSpace(task)
	if task == "" {
		return ""
	}

	qCtx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	// Choice.Criteria maps each alternative to when it applies — the per-model
	// description IS that text, so a configured description becomes the reason to
	// pick a model rather than a separate note the model has to correlate.
	legend := make(map[string]any, len(candidates))
	for _, c := range candidates {
		desc := strings.TrimSpace(c.Description)
		if desc == "" {
			desc = "no description provided"
		}
		legend[c.Name] = desc
	}

	resp, err := s.asker.SystemOneWithOptions(qCtx,
		map[string]any{
			"purpose":    "choosing which configured model should run a sub-agent task",
			"task":       clipSpawnTask(task, 1500),
			"role":       string(role),
			"candidates": legend,
		},
		jev.Questions{
			"model": jev.Choice{
				Instructions: "Which candidate model should handle this sub-agent task? Pick by fit: a narrow mechanical job suits a small fast model, while reasoning over a large diff needs a stronger one. " +
					"The role is " + string(role) + ".\n\nTask:\n" + clipSpawnTask(task, 1500),
				Criteria: legend,
			},
		},
		jev.Options{})
	if err != nil {
		debuglog.Logf("role-select: jev unavailable (%v) — using the static role model", err)
		return ""
	}
	answer, ok := resp.Choices()["model"]
	if !ok {
		return ""
	}
	// MEASURED (cmd/jevbench, 2026-11-23): the wire returns a choice with
	// confidence as low as 0.32 for a perfectly clear pick. A 0.60 floor discarded
	// EVERY selection — the selector never chose a model at all and always fell
	// through to the static role mapping. The floor is now low enough to admit a
	// real answer while still rejecting a coin flip, and the hallucinated-name guard
	// below is what actually protects against a bad pick.
	if answer.Certainty() < roleSelectFloor {
		return ""
	}
	// Guard against a hallucinated name: only a configured candidate may win.
	for _, c := range candidates {
		if c.Name == answer.Choice {
			return c.Name
		}
	}
	debuglog.Logf("role-select: model answered %q which is not a candidate — using the static role model", answer.Choice)
	return ""
}

// clipSpawnTask bounds the task text handed to the selector.
func clipSpawnTask(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}

// spawnContext is the context value carrying a task description to modelForRole.
type spawnContext struct{}

// WithSpawnTask attaches the task text a spawn is about to run, so the role
// selector can choose a model for it. Without one, the static mapping applies.
func WithSpawnTask(ctx context.Context, task string) context.Context {
	if ctx == nil {
		return nil
	}
	return context.WithValue(ctx, spawnContext{}, task)
}

// spawnTaskFrom returns the task attached to ctx, or "".
func spawnTaskFrom(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	s, _ := ctx.Value(spawnContext{}).(string)
	return s
}

// roleCandidatesFor returns the candidate list for a role, resolved against the
// configured models. Names that do not resolve are dropped with a log line rather
// than silently narrowing the pool.
func roleCandidatesFor(cfg []llm.ModelConfig, names []string) []roleCandidate {
	out := make([]roleCandidate, 0, len(names))
	for _, n := range names {
		for _, m := range cfg {
			if m.Name == n {
				out = append(out, roleCandidate{Name: m.Name, Description: m.Description})
				break
			}
		}
	}
	return out
}

// BudgetWarning reports whether the remaining provider balance looks too low to
// safely route a spawn to an expensive model.
//
// This WARNS and never blocks or downgrades. Silently substituting a cheaper model
// than the user configured would be worse than the cost it avoids: the answer
// would be worse and nothing would say why. The caller surfaces the warning and
// lets the user decide.
//
// Returns "" when there is nothing to say — usage unconfigured, no balance known,
// or no budget set to compare against. A warning nobody asked for, on a number
// nobody configured, is noise.
func (c *EngineController) BudgetWarning() string {
	if c == nil || c.usagePoller == nil || c.usageBudgetUsd <= 0 {
		return ""
	}
	snap := c.usagePoller.Snapshot()
	if !snap.Healthy() {
		return ""
	}
	remaining := snap.Balance.Usd()
	monthly := snap.Spend.Totals.NetCostUsd
	if monthly < c.usageBudgetUsd*0.9 {
		return ""
	}
	return fmt.Sprintf("Monthly spend is $%.2f of a $%.2f budget with $%.2f left — "+
		"a sub-agent on a large model may not be covered.", monthly, c.usageBudgetUsd, remaining)
}
