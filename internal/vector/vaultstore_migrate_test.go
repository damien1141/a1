package vector

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// writeVecDoc writes a file with a fixed mtime so the incremental walk sees a
// stable (mtime, size) key.
func writeVecDoc(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, rel)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	mod := time.Unix(1700000000, 0)
	require.NoError(t, os.Chtimes(path, mod, mod))
}

// A vault written before the heading column still opens: the migration adds
// the column, and a second open is the expected duplicate-column no-op.
func TestVaultStore_MigratesHeadingColumn(t *testing.T) {
	db := openVecTestDB(t)

	// The pre-heading table, exactly as an older build wrote it.
	_, err := db.Exec(`CREATE TABLE vec_chunks (
	  id          INTEGER PRIMARY KEY,
	  project     TEXT NOT NULL,
	  path        TEXT NOT NULL,
	  chunk_seq   INTEGER NOT NULL,
	  start_line  INTEGER NOT NULL,
	  end_line    INTEGER NOT NULL,
	  text        TEXT NOT NULL,
	  embedding   BLOB NOT NULL,
	  embed_model TEXT NOT NULL,
	  dim         INTEGER NOT NULL,
	  mtime       INTEGER NOT NULL,
	  size        INTEGER NOT NULL,
	  UNIQUE(project, path, chunk_seq)
	)`)
	require.NoError(t, err)

	emb := &fakeEmbedder{dim: 4}
	_, err = OpenVaultStore(VaultStoreConfig{
		DB: db, Project: "/p", Root: t.TempDir(),
		WindowSize: 50, Stride: 25, Embedder: emb, Model: "m",
	})
	require.NoError(t, err, "an old vault must open, not fail on the missing column")

	var cols int
	require.NoError(t, db.QueryRow(
		`SELECT COUNT(*) FROM pragma_table_info('vec_chunks') WHERE name = 'heading'`).Scan(&cols))
	assert.Equal(t, 1, cols, "the migration added the heading column")

	// Opening again is the no-op path.
	_, err = OpenVaultStore(VaultStoreConfig{
		DB: db, Project: "/p", Root: t.TempDir(),
		WindowSize: 50, Stride: 25, Embedder: emb, Model: "m",
	})
	require.NoError(t, err, "a second open must not fail on the duplicate column")
}

// A prose chunk's heading survives the round trip to SQLite and back, so a
// reply can cite the section rather than an opaque line range.
func TestVaultStore_HeadingSurvivesRoundTrip(t *testing.T) {
	db := openVecTestDB(t)
	root := t.TempDir()
	emb := &fakeEmbedder{dim: 4}

	vs, err := OpenVaultStore(VaultStoreConfig{
		DB: db, Project: "/p", Root: root,
		WindowSize: 50, Stride: 25, Embedder: emb, Model: "m",
	})
	require.NoError(t, err)
	writeVecDoc(t, root, "doc.md",
		"# Title\n\nFirst paragraph.\n\n## Section\n\nSecond paragraph.\n")

	_, err = vs.Reindex(context.Background(), false)
	require.NoError(t, err)

	got, err := vs.Search(context.Background(), "paragraph", 10)
	require.NoError(t, err)
	require.NotEmpty(t, got)

	heads := map[string]bool{}
	for _, c := range got {
		heads[c.Heading] = true
	}
	assert.True(t, heads["Title"], "the first paragraph keeps its heading")
	assert.True(t, heads["Title § Section"], "the second keeps the nested path")
}