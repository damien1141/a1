package memstore

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite" // the vault driver
)

// TestForget_WorksWithForeignKeysOn_Positive is the regression pin for a 500 the
// UI reported as "forget memory" failing.
//
// A persona store runs on the VAULT's handle, which sets foreign_keys=1, and
// rehearsals.memory_id carries REFERENCES memories(id). Forget deleted the parent
// row first, so every delete violated the constraint. The order is the fix.
func TestForget_WorksWithForeignKeysOn_Positive(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vault.db")
	db, err := sql.Open("sqlite",
		"file:"+path+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)")
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	s, err := OpenIn(db, "persona1", FakeEmbedder{DimCount: 8}, DefaultParams())
	require.NoError(t, err)
	t.Cleanup(func() { _ = s.Close() })

	ctx := context.Background()
	id, _, err := s.Insert(ctx, NewTrace{Content: "the user prefers tabs", Kind: "fact", Scope: "u"})
	require.NoError(t, err)

	// Insert writes a rehearsal row, which is what the FK protects.
	require.NoError(t, s.Forget(id), "forget must delete children before the parent")

	// And the row is actually gone, not merely unconstrained.
	traces, err := s.List(50)
	require.NoError(t, err)
	for _, tr := range traces {
		assert.NotEqual(t, id, tr.ID, "the forgotten memory must not still be listed")
	}
}

// TestForget_NoOrphansLeftBehind_Negative: forgetting must not leave child rows
// pointing at a missing memory — the constraint would then be violating itself.
func TestForget_NoOrphansLeftBehind_Negative(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vault.db")
	db, err := sql.Open("sqlite",
		"file:"+path+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)")
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	s, err := OpenIn(db, "persona2", FakeEmbedder{DimCount: 8}, DefaultParams())
	require.NoError(t, err)
	t.Cleanup(func() { _ = s.Close() })

	id, _, err := s.Insert(context.Background(), NewTrace{Content: "forget this one", Kind: "fact", Scope: "u"})
	require.NoError(t, err)
	require.NoError(t, s.Forget(id))

	var n int
	require.NoError(t, db.QueryRow(
		`SELECT COUNT(*) FROM mem_persona2_rehearsals WHERE memory_id=?`, id,
	).Scan(&n))
	assert.Zero(t, n, "no orphaned rehearsal rows")
}
