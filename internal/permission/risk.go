package permission

import (
	"context"
	"fmt"
	"strings"

	"github.com/damien1141/a1/internal/debuglog"
	"github.com/damien1141/a1/internal/llm/jev"
)

// Bash risk classification: the second net for the commands the regex
// lists miss.
//
// The deny list is instant, deterministic, and correct for the knowns
// (sudo, rm -rf, curl|sh). But it is a list, and a novel destructive
// command — git push --force, find / -delete, chmod -R 777 / — walks
// past it into the ambiguity zone: no list matched, containment is not
// enforcing, and the policy default (often Allow for sub-agents) is all
// that is left. That is the hole the risk classifier fills.
//
// The contract is fail-closed toward today's behavior, not toward
// permissiveness:
//
//   - The classifier runs ONLY in the ambiguity zone. Allowlisted and
//     denied commands never pay the round trip; sandbox-contained
//     commands are already answered by containment.
//   - A verdict only tightens. Destructive + irreversible + confident
//     maps to Ask in interactive mode (the human decides, with the
//     verdict as a pre-annotated prompt) and Deny everywhere else
//     (autopilot, headless-strict, readonly — where Ask would fold to
//     Deny anyway, the direct Deny keeps the real reason).
//   - Nothing maps to Allow. A "looks safe" verdict changes nothing:
//     the allowlist and containment own the clearly-safe fast path, and
//     they are deterministic and free.
//   - Low confidence is not quite a miss anymore: below jev.FloorEscalate
//     the session LLM decides first (SetRiskEscalator). Only an unset,
//     failed, or still-hedged escalation falls through to the default.
//   - Every miss — classifier unset, unconfigured, errored, timed out, or
//     inconclusive — falls through to exactly the decision today's policy
//     would have made.
//   - Yolo skips the classifier entirely: the operator said stop
//     asking, and the regex deny list still fires first.

// The escalation floor (jev.FloorEscalate) is the line below which a
// decision-model verdict is not trusted enough to act on: the session LLM
// decides instead, and only a miss leaves the policy default standing.
// The old fixed floor (0.70) discarded hedged verdicts entirely — in
// autonomous modes the fall-through was a blind Deny with no second
// opinion, and in interactive mode a needless prompt on a safe command.

// BashRiskVerdict is a risk classifier's judgment of one bash command:
// raw signals plus the confidence of the blocking judgment. The gate,
// not the classifier, applies the confidence floor and the mode mapping.
type BashRiskVerdict struct {
	// Destructive reports whether the command plausibly destroys,
	// overwrites, or mutates state (files, history, data, configuration).
	Destructive bool
	// Irreversible reports whether the effect is not cheaply undoable
	// (no reflog, no trash, no re-create).
	Irreversible bool
	// Confidence is the classifier's confidence in the verdict pair.
	Confidence float64
	// Reason is a short human-readable basis, shown in the Ask prompt.
	Reason string
}

// BashRiskClassifier judges one bash command before execution.
// Implementations ask a decision model; an error means "no opinion" —
// callers fall through to the policy default.
type BashRiskClassifier interface {
	AskRisk(ctx context.Context, command string) (BashRiskVerdict, error)
}

// checkBashRisk runs the ambiguity-zone classifier and maps a blocking
// verdict to the mode-appropriate decision. ok=false means "no opinion":
// the caller proceeds exactly as it would have without a classifier.
func (g *StaticGate) checkBashRisk(ctx context.Context, cmd string) (dec Decision, reason string, ok bool) {
	if g.riskClassifier == nil || g.Policy.Mode == ModeYolo {
		return Allow, "", false
	}
	verdict, err := g.riskClassifier.AskRisk(ctx, cmd)
	if err != nil {
		// The miss is logged, not silent: an operator who enabled the
		// guard and sees an ambiguous command pass deserves the trail —
		// same discipline as the fetch router and evidence advisor.
		debuglog.Logf("permission: risk classifier miss on %q: %v", truncate(cmd, 120), err)
		return Allow, "", false
	}
	if !verdict.Destructive || !verdict.Irreversible || verdict.Confidence < jev.FloorEscalate {
		// Below the escalation floor the decision model is not trusted
		// enough to act on — but the command is still ambiguous, so the
		// session LLM decides instead of the policy default guessing.
		// Unset, errored, or still-uncertain after escalation: a miss,
		// the default stands.
		if g.riskEscalator != nil && verdict.Confidence < jev.FloorEscalate {
			esc, eerr := g.riskEscalator.AskRisk(ctx, cmd)
			if eerr != nil {
				debuglog.Logf("permission: risk escalation miss on %q: %v", truncate(cmd, 120), eerr)
				return Allow, "", false
			}
			// The session LLM's ruling is the last resort: trust it.
			if esc.Destructive && esc.Irreversible && esc.Confidence >= jev.FloorEscalate {
				reason = fmt.Sprintf("risk session LLM: destructive and hard to reverse (confidence %.2f)", esc.Confidence)
				if r := strings.TrimSpace(esc.Reason); r != "" {
					reason += ": " + r
				}
				return g.foldRiskVerdict(reason)
			}
			return Allow, "", false
		}
		return Allow, "", false
	}
	reason = fmt.Sprintf("risk model: destructive and hard to reverse (confidence %.2f)", verdict.Confidence)
	if r := strings.TrimSpace(verdict.Reason); r != "" {
		reason += ": " + r
	}
	return g.foldRiskVerdict(reason)
}

// foldRiskVerdict maps a blocking risk verdict to the mode-appropriate
// decision: an annotated Ask when a human is available, a direct Deny in
// autonomous modes (Ask would fold to Deny anyway; the direct Deny keeps
// the real reason in the audit trail).
func (g *StaticGate) foldRiskVerdict(reason string) (Decision, string, bool) {
	mode := g.Policy.Mode
	if mode == "" {
		mode = ModeInteractive
	}
	if mode == ModeInteractive {
		// The human is available: annotate the prompt instead of deciding
		// for them. Same interruption as today's unannotated Ask, with the
		// verdict doing the triage.
		return Ask, reason + " — requires approval", true
	}
	return Deny, reason, true
}

// SetRiskEscalator installs the session-LLM escalation classifier for the
// bash risk zone: it decides commands the decision model judged too
// hedged to act on. Nil keeps the miss-and-default path.
func (g *StaticGate) SetRiskEscalator(clf BashRiskClassifier) {
	if g == nil {
		return
	}
	g.riskEscalator = clf
}
