package agent

import (
	"errors"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/damien1141/a1/internal/llm"
	"github.com/damien1141/a1/internal/permission"
	"github.com/damien1141/a1/internal/session"
	"github.com/damien1141/a1/internal/tools"
)

// The automatic-compaction toggle and the failure breaker: the two controls
// that decide whether scheduled compaction runs. The toggle is inverted on
// purpose (zero value = enabled), the breaker trips at the limit and clears
// on success, and a manual /compact bypasses both.

func TestAutoCompactToggleAndBreaker(t *testing.T) {
	engine := &Engine{}
	// Zero value: automatic compaction is enabled. A bare Engine or a config
	// gap never silently loses it.
	require.True(t, engine.autoCompactAllowed())

	engine.SetAutoCompactEnabled(false)
	require.False(t, engine.AutoCompactEnabled())
	require.False(t, engine.autoCompactAllowed())

	engine.SetAutoCompactEnabled(true)
	require.True(t, engine.autoCompactAllowed())

	// Breaker: two failures keep auto alive; the third trips it.
	for i := 0; i < compactBreakerLimit-1; i++ {
		engine.noteCompactionFailure(errors.New("stub"))
	}
	require.True(t, engine.autoCompactAllowed())
	engine.noteCompactionFailure(errors.New("stub"))
	require.False(t, engine.autoCompactAllowed(), "breaker trips at the limit")

	// A success clears the trip.
	engine.noteCompactionSuccess()
	require.True(t, engine.autoCompactAllowed())

	// The toggle and the breaker are independent: a disabled engine stays
	// disabled even with a clean counter.
	engine.SetAutoCompactEnabled(false)
	engine.noteCompactionSuccess()
	require.False(t, engine.autoCompactAllowed())
}

func TestParseRiskEscalateVerdict(t *testing.T) {
	v, err := parseRiskEscalateVerdict(`{"destructive": true, "irreversible": false, "reason": "overwrites a file"}`)
	require.NoError(t, err)
	require.True(t, v.Destructive)
	require.False(t, v.Irreversible)
	require.Equal(t, "overwrites a file", v.Reason)

	// Prose- and fence-wrapped answers still parse: the outermost brace span
	// is the contract.
	v, err = parseRiskEscalateVerdict("Sure!\n```json\n{\"destructive\": false, \"irreversible\": false, \"reason\": \"read-only\"}\n```")
	require.NoError(t, err)
	require.False(t, v.Destructive)

	_, err = parseRiskEscalateVerdict("no json here")
	require.Error(t, err)
	_, err = parseRiskEscalateVerdict("{not json}")
	require.Error(t, err)
}

// TestLoopOverflowWithAutoCompactOff pins the overflow behaviour with the
// toggle off: the recovery compaction is skipped, the original overflow
// surfaces with the manual path named, and no retry burns a second stream.
func TestLoopOverflowWithAutoCompactOff(t *testing.T) {
	var streamHits atomic.Int32
	server := overflowThenOKServer(&streamHits)
	defer server.Close()

	sess, err := NewSession(WithCwd(t.TempDir()))
	require.NoError(t, err)
	require.NoError(t, sess.Append(
		llm.Message{Role: llm.RoleUser, Content: compactionSeed, Usage: llm.Usage{TotalTokens: 12000}},
		llm.Message{Role: llm.RoleAssistant, Content: compactionSeed, Usage: llm.Usage{TotalTokens: 24000}},
		llm.Message{Role: llm.RoleUser, Content: compactionSeed, Usage: llm.Usage{TotalTokens: 36000}},
		llm.Message{Role: llm.RoleAssistant, Content: compactionSeed, Usage: llm.Usage{TotalTokens: 50000}},
	))

	engine, err := NewEngine(
		llm.ModelConfig{Name: "fake", BaseURL: server.URL, APIKey: "x", ContextWindow: 200_000},
		sess,
		WithGate(permission.AllowAll{}),
		WithTools([]tools.Tool{}),
	)
	require.NoError(t, err)
	engine.SetAutoCompactEnabled(false)

	var lastErr error
	var sawCompact bool
	for ev, err := range engine.Loop(t.Context(), "continue", LoopOpts{}) {
		if err != nil {
			lastErr = err
			break
		}
		if _, ok := ev.(session.CompactionStarted); ok {
			sawCompact = true
		}
	}
	require.Error(t, lastErr)
	require.Contains(t, lastErr.Error(), "automatic compaction is off",
		"the overflow must name the toggle and the manual path")
	require.False(t, sawCompact, "auto-off must not compact silently")
	require.Equal(t, int32(1), streamHits.Load(), "no retry without compaction")
}
