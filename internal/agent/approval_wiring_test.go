package agent

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/damien1141/a1/internal/approval"
	"github.com/damien1141/a1/internal/llm"
	"github.com/damien1141/a1/internal/permission"
)

// TestBatchAskerCoalescesPrompts is the #3 core: three concurrent askers
// in one read-only batch produce ONE prompt listing every member, and the
// verdict applies to all of them.
func TestBatchAskerCoalescesPrompts(t *testing.T) {
	mgr := &approval.Manager{}
	op := mgr.NewOperation()
	cycle := mgr.Open(op, []string{"a", "b", "c"})

	var prompts atomic.Int32
	ask := func(_ context.Context, _ permission.Request, reason string) (permission.AskResult, error) {
		prompts.Add(1)
		assert.Contains(t, reason, "batch approval")
		assert.Contains(t, reason, "a: ls", "the prompt must show every member")
		assert.Contains(t, reason, "c: git diff")
		return permission.AskResult{Approved: true}, nil
	}
	ba := &batchAsker{
		mgr:       mgr,
		cycle:     cycle,
		ask:       ask,
		summaries: []string{"a: ls", "b: cat x", "c: git diff"},
	}

	ctx := context.Background()
	var wg sync.WaitGroup
	results := make([]permission.AskResult, 3)
	for i := 0; i < 3; i++ {
		wg.Go(func() {
			res, err := ba.askFunc(ctx, permission.Request{Tool: "bash", Command: "ls"}, "gate ask")
			require.NoError(t, err)
			results[i] = res
		})
	}
	wg.Wait()

	assert.Equal(t, int32(1), prompts.Load(), "one prompt covers the whole batch")
	for i, r := range results {
		assert.True(t, r.Approved, "asker %d got the cycle verdict", i)
	}
	assert.Equal(t, approval.VerdictAllow, cycle.Decision(""))
	assert.True(t, cycle.Closed())
	assert.Equal(t, 0, mgr.PendingCount(), "the decided cycle is not pending")
}

func TestBatchAskerDenyAppliesToAll(t *testing.T) {
	mgr := &approval.Manager{}
	op := mgr.NewOperation()
	cycle := mgr.Open(op, []string{"a", "b"})
	var prompts atomic.Int32
	ask := func(_ context.Context, _ permission.Request, _ string) (permission.AskResult, error) {
		prompts.Add(1)
		return permission.AskResult{Approved: false, Feedback: "nope"}, nil
	}
	ba := &batchAsker{mgr: mgr, cycle: cycle, ask: ask, summaries: []string{"a: x", "b: y"}}

	ctx := context.Background()
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Go(func() {
			res, err := ba.askFunc(ctx, permission.Request{Tool: "bash"}, "gate ask")
			require.NoError(t, err)
			assert.False(t, res.Approved)
		})
	}
	wg.Wait()
	assert.Equal(t, int32(1), prompts.Load())
	assert.Equal(t, approval.VerdictDeny, cycle.Decision(""))
}

// TestBatchSweepClosesUnaskedBatch: a batch where nobody asked leaves the
// cycle pending; the end-of-batch sweep closes it as Deny (undecided =
// unapproved), keeping PendingCount clean.
func TestBatchSweepClosesUnaskedBatch(t *testing.T) {
	mgr := &approval.Manager{}
	op := mgr.NewOperation()
	mgr.Open(op, []string{"x"})
	assert.Equal(t, 1, mgr.PendingCount())
	assert.Equal(t, 1, mgr.SweepOperation(op))
	assert.Equal(t, 0, mgr.PendingCount())
}

func TestBatchCallSummary(t *testing.T) {
	bash := llm.ToolCall{ID: "1", Function: llm.Function{Name: "bash", Arguments: `{"command":"git diff"}`}}
	assert.Equal(t, "1: git diff", batchSummaries([]llm.ToolCall{bash})[0])

	other := llm.ToolCall{ID: "2", Function: llm.Function{Name: "read", Arguments: `{"path":"x.go"}`}}
	s := batchSummaries([]llm.ToolCall{other})[0]
	assert.Contains(t, s, "2: read")

	// Malformed bash args fall back to name + arguments, never panic.
	bad := llm.ToolCall{ID: "3", Function: llm.Function{Name: "bash", Arguments: `not json`}}
	assert.Contains(t, batchSummaries([]llm.ToolCall{bad})[0], "3: bash")
}
