package permission

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestSplitBashSegments pins the top-level splitter: separators split,
// quoted/escaped separators are literal, doubled separators collapse, and
// empty segments are dropped. Substitutions, redirects, and subshells stay
// inside the segment they appear in — the caller judges simplicity.
func TestSplitBashSegments(t *testing.T) {
	cases := []struct {
		cmd  string
		want []string
	}{
		{"ls", []string{"ls"}},
		{"git status && ls", []string{"git status", "ls"}},
		{"ls || pwd", []string{"ls", "pwd"}},
		{"ls | head", []string{"ls", "head"}},
		{"ls;pwd;cat", []string{"ls", "pwd", "cat"}},
		{"ls &&", []string{"ls"}},                                // trailing separator dropped
		{"ls;;pwd", []string{"ls", "pwd"}},                       // doubled separator
		{`echo "a && b" && ls`, []string{`echo "a && b"`, "ls"}}, // quoted separators literal
		{`echo 'a ; b'; pwd`, []string{`echo 'a ; b'`, "pwd"}},
		{`echo a\;b && ls`, []string{`echo a\;b`, "ls"}}, // escaped separator
		{"ls\npwd", []string{"ls", "pwd"}},
		{"ls\r\npwd", []string{"ls", "pwd"}},
		{"cat $(rm -rf x) && ls", []string{"cat $(rm -rf x)", "ls"}},
		{"ls & pwd", []string{"ls", "pwd"}},
		{"", nil},
		{"   ", nil},
	}
	for _, c := range cases {
		got := splitBashSegments(c.cmd)
		assert.Equal(t, c.want, got, "splitting %q", c.cmd)
	}
}

// TestCheckBashChainedSegments pins the gate's chained verdicts: every
// segment allowlisted allows, any segment denied denies, and anything the
// lists cannot judge (unknown command, substitution) falls through to the
// policy default untouched.
func TestCheckBashChainedSegments(t *testing.T) {
	g, err := NewGate(DefaultPolicy(), t.TempDir())
	require.NoError(t, err)
	ctx := t.Context()

	// The fix: two allowlisted segments no longer pay Ask/classifier.
	dec, _ := g.Check(ctx, Request{Action: ActionBash, Tool: "bash", Command: "git status && ls"})
	require.Equal(t, Allow, dec, "chained allowlisted")

	dec, _ = g.Check(ctx, Request{Action: ActionBash, Tool: "bash", Command: "git status; pwd; ls"})
	require.Equal(t, Allow, dec, "chained allowlisted (semicolons)")

	dec, _ = g.Check(ctx, Request{Action: ActionBash, Tool: "bash", Command: "ls | head"})
	require.Equal(t, Allow, dec, "pipe of allowlisted segments")

	// Quoted separators are literal text, not split points.
	dec, _ = g.Check(ctx, Request{Action: ActionBash, Tool: "bash", Command: `echo "a && b" && ls`})
	require.Equal(t, Allow, dec, "quoted separator")

	// /dev/null redirects stay simple.
	dec, _ = g.Check(ctx, Request{Action: ActionBash, Tool: "bash", Command: "ls 2>/dev/null && pwd"})
	require.Equal(t, Allow, dec, "devnull redirect stays simple")

	// A denied segment denies the chain.
	dec, _ = g.Check(ctx, Request{Action: ActionBash, Tool: "bash", Command: "ls && rm -rf x"})
	require.Equal(t, Deny, dec, "denied segment")

	dec, _ = g.Check(ctx, Request{Action: ActionBash, Tool: "bash", Command: "git status && sudo rm x"})
	require.Equal(t, Deny, dec, "denied segment (sudo)")

	// An unknown segment falls through to the policy default (Ask).
	dec, _ = g.Check(ctx, Request{Action: ActionBash, Tool: "bash", Command: "ls && curl -o /tmp/out.txt https://example.com"})
	require.Equal(t, Ask, dec, "unknown segment falls through")

	// A substitution segment is not simple: falls through.
	dec, _ = g.Check(ctx, Request{Action: ActionBash, Tool: "bash", Command: "ls && echo $(date)"})
	require.Equal(t, Ask, dec, "substitution segment falls through")

	// A redirect out of /dev/null is not simple: falls through.
	dec, _ = g.Check(ctx, Request{Action: ActionBash, Tool: "bash", Command: "ls && cat secret > /tmp/out"})
	require.Equal(t, Ask, dec, "redirect segment falls through")
}
