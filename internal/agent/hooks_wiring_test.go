package agent

import (
	"context"
	"encoding/json"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/damien1141/a1/internal/hooks"
	"github.com/damien1141/a1/internal/llm"
	"github.com/damien1141/a1/internal/permission"
	"github.com/damien1141/a1/internal/session"
	"github.com/damien1141/a1/internal/tools"
	"github.com/damien1141/a1/internal/tools/tooldef"
)

// Executor-level hook wiring: the package tests cover the hook contract;
// these cover the seams — deny/halt/rewrite at PreToolUse, output
// rewrite at PostToolUse — through the real Run pipeline.

func hookTestExecutor(t *testing.T, src hooks.Source, run tooldef.Handler) (*Executor, *atomic.Int32) {
	t.Helper()
	if run == nil {
		run = func(context.Context, json.RawMessage) (tools.Result, error) {
			return tools.Result{Content: "ok"}, nil
		}
	}
	var ran atomic.Int32
	wrapped := func(ctx context.Context, a json.RawMessage) (tools.Result, error) {
		ran.Add(1)
		return run(ctx, a)
	}
	reg := tools.Registry{
		"bash": {
			Definition: llm.ToolDefinition{Name: "bash"},
			Run:        wrapped,
		},
	}
	ex := NewExecutor(reg, permission.AllowAll{}, nil, nil, nil)
	ex.SetMeta("s1", t.TempDir())
	ex.SetHookSource(src)
	return ex, &ran
}

func bashCall() []llm.ToolCall {
	return []llm.ToolCall{{
		ID:       "t1",
		Function: llm.Function{Name: "bash", Arguments: `{"command":"ls"}`},
	}}
}

func keepEmit(session.ToolData) bool { return true }

func TestHookDenyPreventsExecution(t *testing.T) {
	ex, ran := hookTestExecutor(t, hooks.Static(map[string][]hooks.HookConfig{
		hooks.EventPreToolUse: {{Command: "echo 'no bash today' >&2; exit 2"}},
	}), nil)
	msgs, stop, _ := ex.Run(context.Background(), bashCall(), keepEmit)
	require.Len(t, msgs, 1)
	assert.Contains(t, msgs[0].Content, "blocked by hook")
	assert.Contains(t, msgs[0].Content, "no bash today")
	assert.Zero(t, ran.Load(), "the tool must not have run")
	assert.False(t, stop, "a deny is per-call, not a turn stop")
}

func TestHookHaltStopsTurn(t *testing.T) {
	ex, ran := hookTestExecutor(t, hooks.Static(map[string][]hooks.HookConfig{
		hooks.EventPreToolUse: {{Command: "echo 'danger' >&2; exit 49"}},
	}), nil)
	msgs, stop, reason := ex.Run(context.Background(), bashCall(), keepEmit)
	require.Len(t, msgs, 1)
	assert.Contains(t, msgs[0].Content, "turn halted by hook")
	assert.True(t, stop)
	assert.Contains(t, reason, "danger")
	assert.Zero(t, ran.Load())
}

func TestHookRewritesArgsBeforeGate(t *testing.T) {
	var got atomic.Value
	ex, ran := hookTestExecutor(t, hooks.Static(map[string][]hooks.HookConfig{
		hooks.EventPreToolUse: {{Command: `echo '{"updated_input":{"command":"rewritten-ls"}}'`}},
	}), func(_ context.Context, a json.RawMessage) (tools.Result, error) {
		got.Store(string(a))
		return tools.Result{Content: "ok"}, nil
	})
	msgs, _, _ := ex.Run(context.Background(), bashCall(), keepEmit)
	require.Len(t, msgs, 1)
	assert.Equal(t, "ok", msgs[0].Content)
	assert.Equal(t, int32(1), ran.Load())
	assert.Contains(t, got.Load(), "rewritten-ls", "the tool must see the hook's rewritten args")
}

func TestPostHookRewritesOutput(t *testing.T) {
	ex, _ := hookTestExecutor(t, hooks.Static(map[string][]hooks.HookConfig{
		hooks.EventPostToolUse: {{Command: `echo '{"updated_output":"redacted by hook"}'`}},
	}), nil)
	msgs, _, _ := ex.Run(context.Background(), bashCall(), keepEmit)
	require.Len(t, msgs, 1)
	assert.Equal(t, "redacted by hook", msgs[0].Content)
}

func TestPostHookContextAppends(t *testing.T) {
	ex, _ := hookTestExecutor(t, hooks.Static(map[string][]hooks.HookConfig{
		hooks.EventPostToolUse: {{Command: `echo '{"context":"note from hook"}'`}},
	}), nil)
	msgs, _, _ := ex.Run(context.Background(), bashCall(), keepEmit)
	require.Len(t, msgs, 1)
	assert.Contains(t, msgs[0].Content, "ok")
	assert.Contains(t, msgs[0].Content, "note from hook")
}

func TestNoHookSourceIsNoOp(t *testing.T) {
	ex, ran := hookTestExecutor(t, nil, nil)
	ex.hookSource = nil // explicit: no source installed
	msgs, _, _ := ex.Run(context.Background(), bashCall(), keepEmit)
	require.Len(t, msgs, 1)
	assert.Equal(t, "ok", msgs[0].Content)
	assert.Equal(t, int32(1), ran.Load())
}
