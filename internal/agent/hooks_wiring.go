package agent

import (
	"context"
	"encoding/json"

	"github.com/damien1141/a1/internal/hooks"
	"github.com/damien1141/a1/internal/llm"
)

// User hook wiring (Crush port). The executor fires PreToolUse before the
// extension pipeline and PostToolUse/PostToolUseFailure after it; hook
// config comes from a Source (typically ~/.a1/hooks.yaml, hot-reloaded
// per event). A nil source or missing file means no hooks — every fire
// is a no-op, and a nil Runner is valid by design.

// SetHookSource installs the user-hook config source. The runner is
// built lazily on first fire so it captures the executor's cwd (SetMeta
// runs before any tool call).
func (e *Executor) SetHookSource(src hooks.Source) {
	e.hookSource = src
}

func (e *Executor) hooksActive() bool {
	return e.hookSource != nil
}

func (e *Executor) getHookRunner() *hooks.Runner {
	e.hookOnce.Do(func() {
		e.hookRunner = hooks.NewRunner(e.hookSource, e.cwd, e.cwd)
	})
	return e.hookRunner
}

// preToolHooks runs PreToolUse for a call. Returns the rewritten
// arguments (empty = unchanged), a deny reason, or a halt reason. Halt
// beats deny: a hook that requested both stops the whole turn.
//
// PreToolUse's additionalContext is not injected in v1 (the tool result
// has no natural slot before execution); PostToolUse context is.
func (e *Executor) preToolHooks(ctx context.Context, call llm.ToolCall, args json.RawMessage) (rewritten, denyReason, haltReason string) {
	agg := e.getHookRunner().Run(ctx, hooks.Event{
		Name:      hooks.EventPreToolUse,
		SessionID: e.sessionID,
		Tool: &hooks.ToolCall{
			Name:  call.Function.Name,
			ID:    call.ID,
			Input: string(args),
		},
	})
	if agg.Blocked() {
		if agg.Halt {
			return "", "", agg.Reason
		}
		return "", agg.Reason, ""
	}
	return agg.UpdatedInput, "", ""
}

// postToolHooks runs PostToolUse (success) or PostToolUseFailure (error)
// with the observation the extensions produced. Returns possibly-rewritten
// content, extra context to append, and a halt request with reason.
func (e *Executor) postToolHooks(ctx context.Context, call llm.ToolCall, content, errText string, isErr bool) (string, string, bool, string) {
	ev := hooks.Event{
		SessionID: e.sessionID,
		Tool:      &hooks.ToolCall{Name: call.Function.Name, ID: call.ID},
	}
	if isErr {
		ev.Name = hooks.EventPostToolUseFailure
		ev.Error = errText
	} else {
		ev.Name = hooks.EventPostToolUse
		c := content
		ev.ToolResponse = &c
	}
	agg := e.getHookRunner().Run(ctx, ev)
	out := content
	if agg.UpdatedOutput != "" {
		out = agg.UpdatedOutput
	}
	var stop bool
	var reason string
	if agg.Blocked() {
		// The tool already ran; a deny here means "stop the turn now".
		stop = true
		reason = agg.Reason
	}
	return out, agg.Context, stop, reason
}
