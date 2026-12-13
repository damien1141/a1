package agent

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/damien1141/a1/internal/llm"
	"github.com/damien1141/a1/internal/permission"
	"github.com/damien1141/a1/internal/tools"
	"github.com/damien1141/a1/internal/tools/readtool"
	"github.com/damien1141/a1/internal/tools/writetool"
)

// --- read-before-edit guard: a write-family call may not mutate an existing
// file whose current content the session has not provably seen.

func guardTestEngine(t *testing.T, dir string) *Engine {
	t.Helper()
	sess, err := NewSession(WithCwd(dir))
	require.NoError(t, err)
	eng, err := NewEngine(llm.ModelConfig{Name: "m"}, sess)
	require.NoError(t, err)
	return eng
}

const guardEditArgs = `{"mode":"edit","path":"a.txt","old_str":"alpha","new_str":"beta"}`

func TestReadGuardRefusesUnreadFile(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a.txt"), []byte("alpha\n"), 0o644))
	eng := guardTestEngine(t, dir)

	msg, refused := eng.guardReadBeforeEdit("write", json.RawMessage(guardEditArgs))
	require.True(t, refused, "an existing file the session never read must be refused")
	assert.Contains(t, msg, "never read")
	assert.Contains(t, msg, "a.txt", "the refusal names the file")
	assert.Contains(t, msg, "read tool", "the refusal teaches the fix")
}

func TestReadGuardAllowsAfterAnchor(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a.txt"), []byte("alpha\n"), 0o644))
	eng := guardTestEngine(t, dir)

	// Simulate the anchor a successful write leaves behind: the session
	// authored the current content, so no live read message is required.
	call := llm.ToolCall{ID: "call_w1", Type: "function",
		Function: llm.Function{Name: "write", Arguments: `{"path":"a.txt","content":"beta\n"}`}}
	eng.anchorAuthoredWrite(call, json.RawMessage(call.Function.Arguments))

	_, refused := eng.guardReadBeforeEdit("write", json.RawMessage(guardEditArgs))
	assert.False(t, refused, "authored content needs no live read")
}

func TestReadGuardStaleAfterExternalChange(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "a.txt")
	require.NoError(t, os.WriteFile(file, []byte("alpha\n"), 0o644))
	eng := guardTestEngine(t, dir)

	call := llm.ToolCall{ID: "call_w1", Type: "function",
		Function: llm.Function{Name: "write", Arguments: `{"path":"a.txt","content":"beta\n"}`}}
	eng.anchorAuthoredWrite(call, json.RawMessage(call.Function.Arguments))

	// External change, mtime far in the future so the change is visible even
	// on coarse-grained filesystems.
	require.NoError(t, os.WriteFile(file, []byte("omega\n"), 0o644))
	future := time.Now().Add(time.Hour)
	require.NoError(t, os.Chtimes(file, future, future))

	msg, refused := eng.guardReadBeforeEdit("write", json.RawMessage(guardEditArgs))
	require.True(t, refused, "the anchor must stale when the file changes underneath")
	assert.Contains(t, msg, "changed since")
}

func TestReadGuardCompactedAwayRead(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "a.txt")
	require.NoError(t, os.WriteFile(file, []byte("alpha\n"), 0o644))
	eng := guardTestEngine(t, dir)

	info, err := os.Stat(file)
	require.NoError(t, err)
	// A non-authored entry whose carrier message is gone from the session —
	// exactly the post-compaction state readResultLive exists to detect.
	eng.readCacheMu.Lock()
	eng.readCache = make(map[string]readCacheEntry)
	eng.readCache[file] = readCacheEntry{callID: "call_gone", mtime: info.ModTime(), authored: false}
	eng.readCacheMu.Unlock()

	msg, refused := eng.guardReadBeforeEdit("write", json.RawMessage(guardEditArgs))
	require.True(t, refused)
	assert.Contains(t, msg, "no longer in context")
}

func TestReadGuardMissingFileAllowed(t *testing.T) {
	eng := guardTestEngine(t, t.TempDir())

	_, refused := eng.guardReadBeforeEdit("write", json.RawMessage(`{"path":"new.txt","content":"x"}`))
	assert.False(t, refused, "creating a new file is always allowed")

	_, refused = eng.guardReadBeforeEdit("multi_edit", json.RawMessage(`{"edits":[{"path":"new.txt","old_str":"a","new_str":"b"}]}`))
	assert.False(t, refused)
}

func TestReadGuardMultiEditNamesAllOffenders(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"a.txt", "b.txt"} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, f), []byte("alpha\n"), 0o644))
	}
	eng := guardTestEngine(t, dir)

	args := json.RawMessage(`{"edits":[` +
		`{"path":"a.txt","old_str":"a","new_str":"b"},` +
		`{"path":"b.txt","old_str":"c","new_str":"d"}]}`)
	msg, refused := eng.guardReadBeforeEdit("multi_edit", args)
	require.True(t, refused)
	assert.Contains(t, msg, "a.txt")
	assert.Contains(t, msg, "b.txt", "every offending file is named, not just the first")
}

func TestReadGuardIgnoresNonMutationTools(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a.txt"), []byte("alpha\n"), 0o644))
	eng := guardTestEngine(t, dir)

	for _, tc := range []struct{ tool, args string }{
		{"read", `{"path":"a.txt"}`},
		{"bash", `{"command":"cat a.txt"}`},
		{"search", `{"query":"alpha"}`},
		{"write", `not json`}, // malformed args: the tool's own error is the answer
	} {
		_, refused := eng.guardReadBeforeEdit(tc.tool, json.RawMessage(tc.args))
		assert.False(t, refused, "%s must pass the guard untouched", tc.tool)
	}
}

func TestReadGuardStandaloneEditTool(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a.txt"), []byte("alpha\n"), 0o644))
	eng := guardTestEngine(t, dir)

	_, refused := eng.guardReadBeforeEdit("edit", json.RawMessage(`{"path":"a.txt","old_str":"alpha","new_str":"beta"}`))
	assert.True(t, refused, "the standalone edit tool is guarded the same way")
}

func TestReadGuardAppendMode(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a.txt"), []byte("alpha\n"), 0o644))
	eng := guardTestEngine(t, dir)

	_, refused := eng.guardReadBeforeEdit("write", json.RawMessage(`{"mode":"append","path":"a.txt","new_str":"x"}`))
	assert.True(t, refused, "append to an existing unread file must be refused")

	// Appending to a missing file is creation: allowed, like every other
	// new-file write.
	_, refused = eng.guardReadBeforeEdit("write", json.RawMessage(`{"mode":"append","path":"new.txt","new_str":"x"}`))
	assert.False(t, refused)
}

// TestReadGuardFullLoop pins the executor wiring end-to-end: a blind edit is
// refused before it runs, a read anchors the cache, and the identical edit
// then succeeds. The captured final request is the ground truth — it is
// exactly what the model sees.
func TestReadGuardFullLoop(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "notes.txt")
	require.NoError(t, os.WriteFile(file, []byte("alpha\n"), 0o644))

	var mu sync.Mutex
	var captured []readElideCapture
	var streamN atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			http.NotFound(w, r)
			return
		}
		body, _ := io.ReadAll(r.Body)
		var req struct {
			Stream bool `json:"stream"`
		}
		_ = json.Unmarshal(body, &req)
		cap := readElideCapture{Stream: req.Stream}
		_ = json.Unmarshal(body, &cap)
		mu.Lock()
		captured = append(captured, cap)
		mu.Unlock()

		if !req.Stream {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"choices": []map[string]any{{
					"message":       map[string]string{"role": "assistant", "content": `{"ops":[]}`},
					"finish_reason": "stop",
				}},
			})
			return
		}

		n := int(streamN.Add(1))
		w.Header().Set("Content-Type", "text/event-stream")
		var out string
		switch n {
		case 1: // blind edit against an unread file
			out = sseToolCallChunk("call_1", "write",
				`{"mode":"edit","path":"notes.txt","old_str":"alpha","new_str":"beta"}`)
		case 2: // read: anchors the cache with a live message
			out = sseToolCallChunk("call_2", "read", `{"path":"notes.txt"}`)
		case 3: // the identical edit, now backed by a live read
			out = sseToolCallChunk("call_3", "write",
				`{"mode":"edit","path":"notes.txt","old_str":"alpha","new_str":"beta"}`)
		default:
			out = sseTextChunk("done")
		}
		_, _ = fmt.Fprint(w, out)
		_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	sess, err := NewSession(WithCwd(dir))
	require.NoError(t, err)
	eng, err := NewEngine(
		llm.ModelConfig{Name: "fake", BaseURL: srv.URL, APIKey: "x"},
		sess,
		WithGate(permission.AllowAll{}),
		WithTools([]tools.Tool{readtool.ReadTool(), writetool.WriteTool()}),
	)
	require.NoError(t, err)
	require.NoError(t, drainLoop(t, eng, "change alpha to beta"))

	mu.Lock()
	var last readElideCapture
	for i := range captured {
		if captured[i].Stream {
			last = captured[i]
		}
	}
	mu.Unlock()
	require.NotEmpty(t, last.Messages)
	byCall := make(map[string]string)
	for _, m := range last.Messages {
		if m.ToolCallID != "" {
			byCall[m.ToolCallID] = m.Content
		}
	}

	require.Contains(t, byCall, "call_1")
	assert.Contains(t, byCall["call_1"], "edit refused", "the blind edit never runs")
	assert.Contains(t, byCall["call_1"], "never read")

	require.Contains(t, byCall, "call_3")
	assert.Contains(t, byCall["call_3"], "Updated notes.txt", "the same edit succeeds once backed by a live read")
	assert.NotContains(t, byCall["call_3"], "refused")
}
