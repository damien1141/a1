package agent

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestTruncateToolResult_UnderCapUnchanged_Negative: the common case must be
// byte-identical. If a normal result were perturbed, every tool-result assertion
// in the codebase would move for no gain.
func TestTruncateToolResult_UnderCapUnchanged_Negative(t *testing.T) {
	content := "ok  \tgithub.com/x/a\t0.1s\nok  \tgithub.com/x/b\t0.2s"
	assert.Equal(t, content, truncateToolResultForModel("bash", content, false, ""))

	exact := strings.Repeat("x", maxToolResultChars)
	assert.Equal(t, exact, truncateToolResultForModel("bash", exact, false, ""),
		"exactly at the cap is still untouched")
}

// TestTruncateToolResult_OverCapIsBoundedAndNamed_Positive is the regression pin
// for the unbounded case: a 50KB build log used to enter context whole.
func TestTruncateToolResult_OverCapIsBoundedAndNamed_Positive(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 2000; i++ {
		b.WriteString("line without anything interesting\n")
	}
	b.WriteString("FAIL github.com/x/b\n")
	content := b.String()
	require.Greater(t, len(content), maxToolResultChars, "precondition: over budget")

	got := truncateToolResultForModel("bash", content, false, "")

	assert.Less(t, len(got), len(content), "the result is bounded")
	assert.Contains(t, got, "truncated for context", "the cut is disclosed")
	assert.Contains(t, got, "bash", "the marker names the tool")
	assert.Contains(t, got, "lines", "the marker counts what was dropped")

	// The TAIL is kept: the reason lives at the end of a build log.
	assert.Contains(t, got, "FAIL github.com/x/b",
		"the tail — where the failure is — must survive")
}

// TestTruncateToolResult_KeepsValidUTF8_Negative: a cut inside a multi-byte rune
// would corrupt the request. The marker is prepended and the tail is rune-safe.
func TestTruncateToolResult_KeepsValidUTF8_Negative(t *testing.T) {
	content := strings.Repeat("日本語のテキストです。", 1200) // well over the cap
	require.Greater(t, len(content), maxToolResultChars)

	got := truncateToolResultForModel("bash", content, false, "")
	assert.True(t, utf8ValidString(got), "the truncated result must stay valid UTF-8")
	assert.Contains(t, got, "日本語", "multi-byte content survives the cut")
}

// TestTruncateToolResult_MarkerIsActionable_Differential pins the marker's
// content against a hand-written oracle: it must tell the model what to do next,
// not merely that something was dropped. A model that sees only "[...]" re-runs
// the command and costs more than the bytes saved.
func TestTruncateToolResult_MarkerIsActionable_Differential(t *testing.T) {
	content := strings.Repeat("x", maxToolResultChars+1000)
	got := truncateToolResultForModel("fetch", content, false, "")

	require.Contains(t, got, "[", "the marker is bracketed so it reads as system-authored")
	assert.Contains(t, got, "fetch")
	assert.Contains(t, got, "full output", "says the full output still exists")
	assert.Contains(t, got, "head", "offers a concrete narrower command")
	assert.Contains(t, got, "tail")
	assert.Contains(t, got, "grep")
}

// TestTruncateToolResult_MarkerNamesArtifact_Differential pins the retrieval
// half of the settlement: when the caller persisted the full result, the
// marker must offer reading it back as the first move — the tail is a
// preview, not the only remaining copy.
func TestTruncateToolResult_MarkerNamesArtifact_Differential(t *testing.T) {
	content := strings.Repeat("x", maxToolResultChars+1000)
	got := truncateToolResultForModel("bash", content, false, "/home/u/.a1/artifacts/123-abcd.txt")

	assert.Contains(t, got, "/home/u/.a1/artifacts/123-abcd.txt", "the marker names the artifact")
	assert.Contains(t, got, "read", "retrieval is offered")
	assert.Contains(t, got, "truncated for context", "the marker still describes the cut")
	assert.Contains(t, got, "grep", "the narrower-command fallback stays")

	// Without an artifact the marker must NOT mention retrieval.
	plain := truncateToolResultForModel("bash", content, false, "")
	assert.NotContains(t, plain, "read ", "no artifact, no retrieval claim")
}

// utf8ValidString avoids importing unicode/utf8 in a test file that otherwise
// only needs strings.
func utf8ValidString(s string) bool {
	for _, r := range s {
		if r == '\uFFFD' {
			return false
		}
	}
	return true
}

// TestTruncateToolResult_ReadableToolExempt_Positive pins the exemption that
// makes the cap correct rather than merely bounded.
//
// A `read` result IS the content the model asked for. Truncating it to the last
// 40 lines is a wrong answer, not a saving: the model would re-read the same
// file and pay twice. Output-producing tools (bash, fetch, search) are the ones
// whose tail is representative.
func TestTruncateToolResult_ReadableToolExempt_Positive(t *testing.T) {
	big := strings.Repeat("package x\nfunc f() {}\n", 2000)
	require.Greater(t, len(big), maxToolResultChars)

	assert.Equal(t, big, truncateToolResultForModel("read", big, true, ""),
		"a readable tool's content is never cut for the model")
	assert.Less(t, len(truncateToolResultForModel("bash", big, false, "")), len(big),
		"an output-producing tool's content IS cut")
}
