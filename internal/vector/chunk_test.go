package vector

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A heading line is not a passage: it is the label the paragraphs under it
// carry, so it is consumed as context rather than emitted as a chunk.
func TestChunkFile_HeadingIsNotAChunk(t *testing.T) {
	text := "# Title\n\n## Section\nBody text.\n"
	chunks := ChunkFile("doc.md", text, 1, 50, 25)
	assert.Len(t, chunks, 1)
	assert.Equal(t, "Body text.", chunks[0].Text)
	assert.Equal(t, "Title § Section", chunks[0].Heading)
}

// Code is not prose: line windows stay, and no heading is invented. The
// EndLine is ChunkText's own (start + count), so the assertion is on the count
// of chunks and the absence of a heading, not on an off-by-one in the range.
func TestChunkFile_CodeKeepsLineWindows(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 10; i++ {
		b.WriteString("line\n")
	}
	chunks := ChunkFile("main.go", b.String(), 1, 5, 5)
	assert.Len(t, chunks, 2, "10 lines at window 5 stride 5")
	assert.Empty(t, chunks[0].Heading, "code carries no heading path")
	assert.Equal(t, 1, chunks[0].StartLine)
	assert.Equal(t, "line\nline\nline\nline\nline", chunks[0].Text)
}

// An over-long paragraph is still bounded by the line window, so one huge block
// of prose cannot become one unbounded chunk.
func TestChunkFile_LongParagraphFallsBackToWindows(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 20; i++ {
		b.WriteString("sentence line\n")
	}
	chunks := ChunkFile("doc.md", b.String(), 1, 5, 5)
	assert.Len(t, chunks, 4, "20 lines at window 5")
	assert.Equal(t, "sentence line\nsentence line\nsentence line\nsentence line\nsentence line",
		chunks[0].Text)
}

func TestIsProseFile(t *testing.T) {
	for _, p := range []string{"README.md", "CHANGELOG.md", "notes.txt", "a.markdown", "a.rst"} {
		assert.True(t, isProseFile(p), "%s is prose", p)
	}
	for _, p := range []string{"main.go", "a.py", "a.json", "Makefile", "a.html"} {
		assert.False(t, isProseFile(p), "%s is not prose", p)
	}
}

func TestHeadingPath(t *testing.T) {
	lines := []string{"# A", "text", "## B", "text", "### C"}
	assert.Equal(t, "A", headingPath(lines, 0))
	assert.Equal(t, "A", headingPath(lines, 1))
	assert.Equal(t, "A § B", headingPath(lines, 3))
	assert.Equal(t, "A § B § C", headingPath(lines, 4))
	assert.Empty(t, headingPath(lines, -1))
}

// A same- or higher-level heading closes the deeper ones: the trail is a path,
// not a list of every heading seen so far.
func TestHeadingPath_ClosesOnPeerHeading(t *testing.T) {
	lines := []string{"# A", "## B", "## C", "text"}
	assert.Equal(t, "A § C", headingPath(lines, 3),
		"the second ## closes the first, so B is no longer in the path")
}

func TestChunkFiles_ProseCarriesHeading(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "doc.md"),
		[]byte("# Title\n\nFirst paragraph.\n\n## Section\n\nSecond paragraph.\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(root, "main.go"),
		[]byte("package main\n\nfunc main() {}\n"), 0o644))

	results, err := ChunkFiles(context.Background(), root, 50, 25)
	require.NoError(t, err)
	require.Len(t, results, 2)

	var doc, code *ChunkedFileResult
	for i := range results {
		switch results[i].Path {
		case "doc.md":
			doc = &results[i]
		case "main.go":
			code = &results[i]
		}
	}
	require.NotNil(t, doc)
	require.NotNil(t, code)

	require.Len(t, doc.Chunks, 2)
	assert.Equal(t, "First paragraph.", doc.Chunks[0].Text)
	assert.Equal(t, "Title", doc.Chunks[0].Heading)
	assert.Equal(t, "Title § Section", doc.Chunks[1].Heading)

	assert.NotEmpty(t, code.Chunks)
	assert.Empty(t, code.Chunks[0].Heading, "code carries no heading path")
}