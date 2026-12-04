package vector

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newIndexer builds an Indexer over a temp JSON store and the given embedder.
func newIndexer(t *testing.T, emb *OllamaEmbedder) *Indexer {
	t.Helper()
	dir := t.TempDir()
	store, err := OpenStore(dir + "/idx.json")
	require.NoError(t, err)
	t.Cleanup(func() { store.Close() })
	return NewIndexer(IndexerConfig{
		Embedder: emb, Store: store, Root: dir, WindowSize: 50, Stride: 25,
	})
}

// fakeOllama answers /api/embed with a vector derived from the request text, so
// the indexer's real OllamaEmbedder path is exercised without a network.
func fakeOllama(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Model  string   `json:"model"`
			Input  []string `json:"input"`
			Prompt string   `json:"prompt"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		text := req.Prompt
		if len(req.Input) > 0 {
			text = req.Input[0]
		}
		v := []float32{1, 0}
		if text != "" {
			v = []float32{float32(text[0]) / 255, float32(len(text)%7) / 7}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"embeddings": [][]float32{v}})
	}))
	t.Cleanup(srv.Close)
	return srv
}

// A chunk whose text carries the query as a whole identifier part outranks one
// that carries it only as a substring, once the boost has run.
func TestBoostByIdentifier_PrefersWholePart(t *testing.T) {
	chunks := []Chunk{
		{Path: "a.go", Text: "set timeouts here", Score: 0.9},
		{Path: "b.go", Text: "set timeoutSeconds here", Score: 0.9},
	}
	BoostByIdentifier(chunks, "timeout")
	assert.Equal(t, "b.go", chunks[0].Path,
		"the whole-part match must come first at equal cosine")
	assert.Greater(t, chunks[0].Score, chunks[1].Score)
}

// The boost never buries a much stronger semantic match: the multiplier is
// bounded at 2, so a 0.9 stays above a 0.3.
func TestBoostByIdentifier_DoesNotOverturnStrongMatch(t *testing.T) {
	chunks := []Chunk{
		{Path: "weak.go", Text: "timeoutSeconds", Score: 0.3},
		{Path: "strong.go", Text: "unrelated", Score: 0.9},
	}
	BoostByIdentifier(chunks, "timeout")
	assert.Equal(t, "strong.go", chunks[0].Path)
}

// A blank query is a no-op, and a single chunk needs no sort.
func TestBoostByIdentifier_NoOps(t *testing.T) {
	chunks := []Chunk{{Path: "a.go", Score: 0.5}, {Path: "b.go", Score: 0.4}}
	BoostByIdentifier(chunks, "   ")
	assert.Equal(t, 0.5, chunks[0].Score)

	one := []Chunk{{Path: "a.go", Score: 0.5}}
	BoostByIdentifier(one, "timeout")
	assert.Equal(t, 0.5, one[0].Score)
}

// The indexer's Query path still returns scored chunks — the score is what the
// tool's low-confidence mark reads.
func TestIndexerQueryReturnsScores(t *testing.T) {
	srv := fakeOllama(t)
	emb, err := NewOllamaEmbedder(srv.URL, "m")
	require.NoError(t, err)
	idx := newIndexer(t, emb)

	_, err = idx.Reindex(context.Background())
	require.NoError(t, err)

	got, err := idx.Query(context.Background(), "timeout", 5)
	require.NoError(t, err)
	for _, c := range got {
		assert.Greater(t, c.Score, 0.0, "every chunk carries the cosine it earned")
	}
}