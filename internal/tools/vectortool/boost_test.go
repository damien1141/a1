package vectortool

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/damien1141/a1/internal/vector"
)

// seedIndexSeeded writes the legacy JSON store with embeddings, so a search
// runs against a known corpus. Chunks without an embedding are invisible to the
// JSON store's dense leg, which is why the fixtures here carry one.
func seedIndexSeeded(t *testing.T, chunks []vector.Chunk) {
	t.Helper()
	seedIndex(t, chunks)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

// The identifier-part boost is wired into the tool: at equal cosine, the chunk
// carrying the query as a whole identifier part is rendered first.
func TestRunVectorSearch_IdentifierBoostOrder(t *testing.T) {
	srv := fakeOllamaEmbedder(t, []float32{0.6, 0.8})
	installProject(t, semanticYAML(srv.URL))

	seedIndexSeeded(t, []vector.Chunk{
		{ID: 1, Path: "sub.go", StartLine: 1, EndLine: 1, Text: "timeouts everywhere",
			Embedding: []float32{0.6, 0.8}},
		{ID: 2, Path: "whole.go", StartLine: 1, EndLine: 1, Text: "timeoutSeconds",
			Embedding: []float32{0.6, 0.8}},
	})

	res, err := runVectorTool(t, map[string]any{"query": "timeout", "path": t.TempDir()})
	require.NoError(t, err)
	assert.Less(t,
		indexOf(res.Content, "@file whole.go"),
		indexOf(res.Content, "@file sub.go"),
		"the whole-identifier-part match must render first")
}

// The budget cuts the rendered reply and says it did, rather than dropping
// blocks in silence.
func TestRunVectorSearch_BudgetTruncatesWithNote(t *testing.T) {
	srv := fakeOllamaEmbedder(t, []float32{0.6, 0.8})
	installProject(t, semanticYAML(srv.URL))

	var chunks []vector.Chunk
	for i := 0; i < 20; i++ {
		chunks = append(chunks, vector.Chunk{
			ID: i + 1, Path: "f.go", StartLine: 1, EndLine: 1,
			Text:      "0123456789 0123456789 0123456789 0123456789",
			Embedding: []float32{0.6, 0.8},
		})
	}
	seedIndexSeeded(t, chunks)

	res, err := runVectorTool(t, map[string]any{
		"query": "anything", "path": t.TempDir(), "budget": 50,
	})
	require.NoError(t, err)
	assert.Contains(t, res.Content, "truncated to the token budget")
}

// A weak best score earns the low-confidence note; the results are kept.
func TestRunVectorSearch_LowConfidenceNote(t *testing.T) {
	srv := fakeOllamaEmbedder(t, []float32{0.6, 0.8})
	installProject(t, semanticYAML(srv.URL))

	seedIndexSeeded(t, []vector.Chunk{
		{ID: 1, Path: "a.go", StartLine: 1, EndLine: 1, Text: "unrelated",
			Embedding: []float32{-1, 0}},
	})

	res, err := runVectorTool(t, map[string]any{"query": "anything", "path": t.TempDir()})
	require.NoError(t, err)
	assert.Contains(t, res.Content, "Low confidence")
	assert.Contains(t, res.Content, "@file a.go", "the results are kept, not emptied")
}
// A strong best score stays quiet: no low-confidence note on a good match.
func TestRunVectorSearch_StrongMatchNoNote(t *testing.T) {
	srv := fakeOllamaEmbedder(t, []float32{0.6, 0.8})
	installProject(t, semanticYAML(srv.URL))

	seedIndexSeeded(t, []vector.Chunk{
		{ID: 1, Path: "a.go", StartLine: 1, EndLine: 1, Text: "exact",
			Embedding: []float32{0.6, 0.8}},
	})

	res, err := runVectorTool(t, map[string]any{"query": "anything", "path": t.TempDir()})
	require.NoError(t, err)
	assert.NotContains(t, res.Content, "Low confidence")
}
