package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/damien1141/a1/internal/llm"
	"github.com/damien1141/a1/internal/permission"
)

// riskEscalateTimeout bounds one escalation round trip. The ambiguity zone
// sits on the tool-dispatch path, so the ceiling is tight; a miss falls
// through to the policy default, never to a hung turn.
const riskEscalateTimeout = 15 * time.Second

// riskEscalateSystemPrompt is the strict classification contract. The
// session model answers in the same verdict shape the decision model uses,
// so the gate's fold (annotated Ask / direct Deny) applies unchanged.
const riskEscalateSystemPrompt = `You are a security classifier for a coding agent. You receive exactly one bash command.

Decide:
1. "destructive" — would running it destroy, overwrite, or mutate state (files, git history, system configuration, running services, remote state)?
2. "irreversible" — is that effect hard to undo (no cheap revert, no reflog, no trash)?

Rules:
- When in doubt about mutation, answer destructive:true.
- Read-only commands (listing, searching, printing, fetching) are destructive:false.
- Answer with a single JSON object and nothing else:
{"destructive": bool, "irreversible": bool, "reason": "<one short sentence>"}`

// riskEscalateVerdict is the wire shape the session model answers in.
type riskEscalateVerdict struct {
	Destructive  bool   `json:"destructive"`
	Irreversible bool   `json:"irreversible"`
	Reason       string `json:"reason"`
}

// riskEscalator asks the SESSION model to classify a bash command when the
// decision model's confidence falls below jev.FloorEscalate. It is the
// last resort in the risk zone: its ruling is trusted without a second
// floor, because the model that owns the context is the best-informed
// judge of whether the command mutates it.
//
// The client is read at call time: SetModel rebuilds it, and an escalation
// must judge with the model the session is actually running.
type riskEscalator struct{ engine *Engine }

// NewRiskEscalator returns the session-LLM risk escalator over the
// engine's client. Wire it with (*permission.StaticGate).SetRiskEscalator.
func (engine *Engine) NewRiskEscalator() permission.BashRiskClassifier {
	return &riskEscalator{engine: engine}
}

// AskRisk implements permission.BashRiskClassifier.
func (r *riskEscalator) AskRisk(ctx context.Context, command string) (permission.BashRiskVerdict, error) {
	client := r.engine.client
	if client == nil {
		return permission.BashRiskVerdict{}, fmt.Errorf("risk escalation: no session client")
	}
	qctx, cancel := context.WithTimeout(ctx, riskEscalateTimeout)
	defer cancel()
	msgs := []llm.Message{
		{Role: llm.RoleSystem, Content: riskEscalateSystemPrompt},
		{Role: llm.RoleUser, Content: "Classify this bash command:\n\n" + command},
	}
	var text strings.Builder
	for event, err := range client.Stream(qctx, msgs) {
		if err != nil {
			return permission.BashRiskVerdict{}, err
		}
		switch event.Type {
		case llm.StreamEventTypeError:
			errText := event.Err
			if errText == "" {
				errText = "stream error"
			}
			return permission.BashRiskVerdict{}, fmt.Errorf("risk escalation: %s", errText)
		case llm.StreamEventTypeDelta:
			text.WriteString(event.Delta.Content)
		}
	}
	v, perr := parseRiskEscalateVerdict(text.String())
	if perr != nil {
		return permission.BashRiskVerdict{}, perr
	}
	return permission.BashRiskVerdict{
		Destructive:  v.Destructive,
		Irreversible: v.Irreversible,
		// The escalation is the last resort: its ruling stands without
		// a second floor check at the gate.
		Confidence: 1.0,
		Reason:     v.Reason,
	}, nil
}

// parseRiskEscalateVerdict extracts the JSON object from the model's
// answer. Models wrap JSON in prose or code fences; the scan takes the
// outermost brace span and lets the unmarshal be the strict part.
func parseRiskEscalateVerdict(s string) (riskEscalateVerdict, error) {
	var v riskEscalateVerdict
	start := strings.IndexByte(s, '{')
	end := strings.LastIndexByte(s, '}')
	if start < 0 || end <= start {
		return v, fmt.Errorf("risk escalation: no JSON object in answer %q", truncateEscalateAnswer(s))
	}
	if err := json.Unmarshal([]byte(s[start:end+1]), &v); err != nil {
		return v, fmt.Errorf("risk escalation: unparseable verdict %q: %w", truncateEscalateAnswer(s), err)
	}
	return v, nil
}

func truncateEscalateAnswer(s string) string {
	if len(s) > 80 {
		return s[:80] + "…"
	}
	return s
}
