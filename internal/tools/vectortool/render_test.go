package vectortool

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/damien1141/a1/internal/vector"
)

// A prose chunk's heading path is rendered as a § line, so the model can cite
// the section rather than an opaque line range.
func TestRenderVectorResults_ShowsHeading(t *testing.T) {
	chunks := []vector.Chunk{
		{Path: "doc.md", StartLine: 3, EndLine: 4, Text: "Body.", Heading: "Title § Section"},
		{Path: "main.go", StartLine: 1, EndLine: 2, Text: "package main"},
	}
	got := renderVectorResults(context.Background(), chunks)
	assert.Contains(t, got, "@file doc.md\n// § Title § Section\n// lines 3-4\nBody.")
	assert.NotContains(t, got, "// § \n", "no empty heading line for code")
	assert.Contains(t, got, "@file main.go\n// lines 1-2\npackage main")
	assert.True(t, strings.HasSuffix(got, "\n\n"))
}