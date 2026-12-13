package agent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/damien1141/a1/internal/llm"
)

// The micro-compact tier's one piece of coordination with the rest of the
// engine: a tombstoned read result must re-trigger the read-before-edit
// guard (with the "cleared" shape), must not be elided on the next
// identical read, and must not disturb authored anchors.

func TestReadGuardClearedReadRefused(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a.txt"), []byte("alpha\n"), 0o644))
	eng := guardTestEngine(t, dir)
	full := filepath.Join(dir, "a.txt")
	info, err := os.Stat(full)
	require.NoError(t, err)

	eng.readCacheMu.Lock()
	eng.readCache = map[string]readCacheEntry{
		full: {callID: "call_cleared", mtime: info.ModTime(), authored: false},
	}
	eng.readCacheMu.Unlock()

	// The micro-compact tier tombstoned this read's result.
	eng.staleClearedReads([]string{"call_cleared"})

	msg, refused := eng.guardReadBeforeEdit("write", json.RawMessage(guardEditArgs))
	require.True(t, refused, "a cleared read must re-trigger the guard")
	assert.Contains(t, msg, "cleared from context by micro-compaction")
	assert.Contains(t, msg, "read tool", "the refusal teaches the fix")
}

func TestStaleClearedReadsMarksOnlyMatchingEntries(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a.txt"), []byte("alpha\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "b.txt"), []byte("beta\n"), 0o644))
	eng := guardTestEngine(t, dir)
	aFull, bFull := filepath.Join(dir, "a.txt"), filepath.Join(dir, "b.txt")
	aInfo, err := os.Stat(aFull)
	require.NoError(t, err)
	bInfo, err := os.Stat(bFull)
	require.NoError(t, err)

	eng.readCacheMu.Lock()
	eng.readCache = map[string]readCacheEntry{
		aFull: {callID: "call_a", mtime: aInfo.ModTime()},
		bFull: {callID: "call_b", mtime: bInfo.ModTime()},
	}
	eng.readCacheMu.Unlock()

	eng.staleClearedReads([]string{"call_b"})

	eng.readCacheMu.Lock()
	defer eng.readCacheMu.Unlock()
	assert.False(t, eng.readCache[aFull].cleared, "only the matching entry is marked")
	assert.True(t, eng.readCache[bFull].cleared)
}

func TestStaleClearedReadsSkipsAuthoredAnchors(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a.txt"), []byte("alpha\n"), 0o644))
	eng := guardTestEngine(t, dir)
	full := filepath.Join(dir, "a.txt")
	info, err := os.Stat(full)
	require.NoError(t, err)

	// An authored anchor (the session wrote the file): its guard acceptance
	// rests on the write, not on the read message — micro-compaction of the
	// write's tool result must not break it.
	eng.readCacheMu.Lock()
	eng.readCache = map[string]readCacheEntry{
		full: {callID: "call_write", mtime: info.ModTime(), authored: true},
	}
	eng.readCacheMu.Unlock()

	eng.staleClearedReads([]string{"call_write"})

	eng.readCacheMu.Lock()
	cleared := eng.readCache[full].cleared
	eng.readCacheMu.Unlock()
	assert.False(t, cleared, "authored anchors are never marked cleared")

	_, refused := eng.guardReadBeforeEdit("write", json.RawMessage(guardEditArgs))
	assert.False(t, refused, "the authored anchor still passes the guard")
}

func TestReadGuardClearedShapeBeatsCompactedShape(t *testing.T) {
	// A cleared entry whose message is ALSO gone from the tree (compacted
	// after clearing): the precise "cleared" shape wins over the generic
	// "compacted" one — the entry's cleared flag is the more specific fact.
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a.txt"), []byte("alpha\n"), 0o644))
	eng := guardTestEngine(t, dir)
	full := filepath.Join(dir, "a.txt")
	info, err := os.Stat(full)
	require.NoError(t, err)

	eng.readCacheMu.Lock()
	eng.readCache = map[string]readCacheEntry{
		full: {callID: "call_gone", mtime: info.ModTime(), cleared: true},
	}
	eng.readCacheMu.Unlock()

	msg, refused := eng.guardReadBeforeEdit("write", json.RawMessage(guardEditArgs))
	require.True(t, refused)
	assert.Contains(t, msg, "cleared from context by micro-compaction")
	assert.NotContains(t, msg, "compacted", "the specific shape wins")
}

func TestApplyMicroCompactQuietWithoutPressure(t *testing.T) {
	// Below the threshold (and with an unknown window), the tier must be a
	// no-op: the same slice comes back.
	dir := t.TempDir()
	eng := guardTestEngine(t, dir)
	msgs := []llm.Message{
		{Role: llm.RoleUser, Content: "hi"},
		{Role: llm.RoleTool, ToolCallID: "c1", Content: "result one"},
	}
	out := eng.applyMicroCompact(msgs)
	assert.Equal(t, msgs, out, "quiet path returns the context unchanged")
}
