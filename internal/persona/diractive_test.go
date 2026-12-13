package persona

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDirActiveRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir)

	// Missing record: empty, not an error.
	_, ok := s.DirActiveGet("/some/dir")
	assert.False(t, ok)

	require.NoError(t, s.DirActiveSet("/some/dir", "gf"))
	id, ok := s.DirActiveGet("/some/dir")
	require.True(t, ok)
	assert.Equal(t, "gf", id)

	// Other directories are unaffected.
	_, ok = s.DirActiveGet("/other/dir")
	assert.False(t, ok)

	// Persistence: a fresh store over the same directory reads it back.
	s2 := NewStore(dir)
	id, ok = s2.DirActiveGet("/some/dir")
	require.True(t, ok)
	assert.Equal(t, "gf", id)

	// The file sits beside the registry.
	_, err := os.Stat(filepath.Join(dir, "dir-active.json"))
	assert.NoError(t, err)
}

func TestDirActiveCorruptRecordFallsBackEmpty(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "dir-active.json"), []byte("{not json"), 0o600))
	s := NewStore(dir)
	_, ok := s.DirActiveGet("/some/dir")
	assert.False(t, ok, "a corrupt record falls back to empty rather than breaking switching")
}

func TestDirActiveOverwrite(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir)
	require.NoError(t, s.DirActiveSet("/d", "gf"))
	require.NoError(t, s.DirActiveSet("/d", "workhorse"))
	id, ok := s.DirActiveGet("/d")
	require.True(t, ok)
	assert.Equal(t, "workhorse", id, "the last switch in a directory is the one remembered")
}
