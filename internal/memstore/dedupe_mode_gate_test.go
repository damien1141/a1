package memstore

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/damien1141/a1/internal/project"
)

// setDedupeBand overrides the live config for one test and restores it after.
// Config() hands back the live pointer, so the previous value is saved and put
// back rather than a copy being substituted — nothing else in the suite can see
// the change.
func setDedupeBand(t *testing.T, mode string) {
	t.Helper()
	installed, err := project.Discover("")
	require.NoError(t, err)
	require.NoError(t, installed.LoadConfig())
	project.SetDefaultProject(installed)
	t.Cleanup(func() { project.SetDefaultProject(nil) })

	cfg := installed.Config()
	prev := cfg.Memory
	cfg.Memory.DedupeBand = mode
	t.Cleanup(func() { cfg.Memory = prev })
}

// openStore builds a store with the real (deterministic) embedder.
func openStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "m.db"), FakeEmbedder{DimCount: 64}, DefaultParams())
	require.NoError(t, err)
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// TestInsert_BandOffStillMergesAboveThreshold_Negative: "off" disables the MODEL,
// not the existing behaviour. The lexical ≥0.90 merge must still happen, or the
// setting would silently change how memories are stored.
func TestInsert_BandOffStillMergesAboveThreshold_Negative(t *testing.T) {
	setDedupeBand(t, "off")

	s := openStore(t)
	ctx := context.Background()

	// The SAME content twice is cosine 1.0 — well above the 0.90 edge.
	first, _, err := s.Insert(ctx, NewTrace{Content: "The build uses bun.", Scope: "u", Kind: "pref"})
	require.NoError(t, err)
	second, merged, err := s.Insert(ctx, NewTrace{Content: "The build uses bun.", Scope: "u", Kind: "pref"})
	require.NoError(t, err)

	assert.True(t, merged, "off must not disable the lexical merge")
	assert.Equal(t, first, second, "the same memory id, not a new row")
}

// TestInsert_BandOffStoresDistinctish_Negative: with the band off, two statements
// that are similar but not ≥0.90 stay separate — no model is consulted to change
// that either way.
func TestInsert_BandOffStoresDistinctish_Negative(t *testing.T) {
	setDedupeBand(t, "off")

	s := openStore(t)
	ctx := context.Background()

	a, _, err := s.Insert(ctx, NewTrace{Content: "The user prefers tabs for indentation.", Scope: "u", Kind: "pref"})
	require.NoError(t, err)
	b, merged, err := s.Insert(ctx, NewTrace{Content: "The user prefers dark mode in editors.", Scope: "u", Kind: "pref"})
	require.NoError(t, err)

	assert.False(t, merged, "different facts stay separate")
	assert.NotEqual(t, a, b)
}
