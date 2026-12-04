package submit

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/damien1141/a1/internal/components"
	"github.com/damien1141/a1/internal/components/status"
	"github.com/damien1141/a1/internal/session"
	"github.com/damien1141/a1/internal/tui/transcript"
)

// A turn that errors before it ever streamed must release the submit bridge:
// turnInFlight is set at Submit and only retired by NoteAgentEvent once the
// transcript is streaming, which an immediate error never reaches. Without
// AbandonTurn the flag pins IsBusy() true and every later message is refused
// until the user presses Ctrl-C.
func TestSubmitter_ImmediateErrorReleasesBusy(t *testing.T) {
	th := components.DefaultTheme()
	spin := status.NewSpinner(th.ToolName)
	tp := transcript.NewTranscriptPane(th, spin, "A1 test")
	sub := newTestSubmitter(t, tp, nil, nil, nil)

	// Stand in for the submit path: the flag is armed, nothing streamed.
	sub.turnInFlight.Store(true)
	require.True(t, sub.IsBusy(), "an in-flight turn that never streamed is busy")

	// The error path publishes an assistant error event, then turn end.
	tp.ApplySession(session.AssistantMessageUpdate{Message: session.Message{
		ID:    "err-1",
		State: session.StateError,
		Text:  "boom",
	}})
	sub.NoteAgentEvent()
	require.True(t, sub.IsBusy(),
		"NoteAgentEvent cannot retire the flag: the transcript never went streaming")

	// FooterTurnEnd is what the editor handles by calling AbandonTurn.
	sub.AbandonTurn()
	assert.False(t, sub.IsBusy(), "the next message must be accepted")
}

// A normal turn that streamed keeps working the same way: NoteAgentEvent
// retires the flag mid-flight, and AbandonTurn at the end is a harmless no-op.
func TestSubmitter_StreamingTurnUnaffected(t *testing.T) {
	th := components.DefaultTheme()
	spin := status.NewSpinner(th.ToolName)
	tp := transcript.NewTranscriptPane(th, spin, "A1 test")
	sub := newTestSubmitter(t, tp, nil, nil, nil)

	sub.turnInFlight.Store(true)
	tp.ApplySession(session.AssistantMessageUpdate{Message: session.Message{
		ID:    "a1",
		State: session.StateStreaming,
		Text:  "partial",
	}})
	sub.NoteAgentEvent()
	assert.False(t, sub.turnInFlight.Load(), "a visible stream retires the bridge early")

	// A normal turn that streamed is already retired by NoteAgentEvent, so
	// AbandonTurn at turn end is a harmless no-op. IsStreaming stays true
	// until the final assistant message replaces the partial one, which is
	// the transcript's business, not the bridge's.
	sub.AbandonTurn()
	assert.False(t, sub.turnInFlight.Load())
}