package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"github.com/damien1141/a1/internal/approval"
	"github.com/damien1141/a1/internal/llm"
	"github.com/damien1141/a1/internal/permission"
)

// batchAsker coalesces the Ask prompts of one concurrent read-only batch
// into a single approval-cycle decision (Turnstone #2/#3): the first
// caller that needs approval prompts ONCE, listing every batch member;
// the verdict is recorded on the cycle and every later asker reuses it.
// Lock order: the executor holds askMu around askFn; batchAsker's own
// mutex nests inside and is never held while acquiring askMu.
type batchAsker struct {
	mgr   *approval.Manager
	cycle *approval.Cycle
	ask   permission.AskFunc

	mu        sync.Mutex
	prompted  bool
	summaries []string // per-member "callID: command" lines for the prompt
}

func (b *batchAsker) askFunc(ctx context.Context, req permission.Request, reason string) (permission.AskResult, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.prompted {
		// The batch decision is in: reuse it, never re-prompt. A prompt
		// that errored left the cycle undecided — fall through and retry.
		if v := b.cycle.Decision(""); v != approval.VerdictPending {
			return permission.AskResult{Approved: v == approval.VerdictAllow}, nil
		}
	}

	promptReason := b.batchPrompt(reason)
	res, err := b.ask(ctx, req, promptReason)
	if err == nil {
		if res.Approved {
			b.mgr.DecideCycle(b.cycle.ID, approval.VerdictAllow)
		} else {
			b.mgr.DecideCycle(b.cycle.ID, approval.VerdictDeny)
		}
	}
	b.prompted = true
	return res, err
}

// batchPrompt renders the one prompt that covers the whole batch: the
// gate's own reason plus every member's dispatch-time command, so the
// user approves with the batch fully visible.
func (b *batchAsker) batchPrompt(reason string) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "batch approval — a read-only batch needs permission (%s).\n", reason)
	sb.WriteString("The decision applies to every call in this batch that requires approval:\n")
	for _, s := range b.summaries {
		fmt.Fprintf(&sb, "  - %s\n", s)
	}
	return strings.TrimRight(sb.String(), "\n")
}

// SetApprovalManager enables batch-atomic approvals (Turnstone #2/#3).
// nil disables them (per-call prompts, legacy behavior).
func (e *Executor) SetApprovalManager(m *approval.Manager) {
	e.approval = m
}

// batchSummaries renders one "callID: command" line per batch member.
func batchSummaries(calls []llm.ToolCall) []string {
	out := make([]string, 0, len(calls))
	for _, c := range calls {
		out = append(out, fmt.Sprintf("%s: %s", c.ID, batchCallSummary(c)))
	}
	return out
}

// batchCallSummary extracts a command for the prompt. Bash commands come
// from their JSON arguments; anything else falls back to name + truncated
// arguments. Hook rewrites happen at run time — the prompt shows the
// dispatch-time form (documented divergence; deny always wins regardless).
func batchCallSummary(call llm.ToolCall) string {
	if strings.EqualFold(call.Function.Name, "bash") {
		var in struct {
			Command string `json:"command"`
		}
		if json.Unmarshal([]byte(call.Function.Arguments), &in) == nil &&
			strings.TrimSpace(in.Command) != "" {
			return truncateForModel(in.Command)
		}
	}
	return call.Function.Name + " " + truncateForModel(call.Function.Arguments)
}
