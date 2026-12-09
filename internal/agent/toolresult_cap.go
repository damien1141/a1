package agent

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// Model-facing tool-result budget.
//
// Every tool result becomes model input at one point in the executor, and
// nothing bounded its size: `bash` keeps 1,000 lines / 50KB for DISPLAY and all
// of it was eligible for the next request. One `go test ./...` on a large repo
// could consume a small context in a single call — the largest unbounded cost in
// the harness, and not fixable per tool because 153 sites construct result
// content.
//
// The cap is deliberately larger than any sane tool result and far smaller than
// the display cap, so a normal result is untouched and a runaway one is bounded.
const (
	// maxToolResultChars bounds the content that enters the model's context.
	// ~2,000 tokens at the usual 4-chars-per-token, which is a generous single
	// tool result and a small fraction of a 32K window.
	maxToolResultChars = 8000

	// toolResultTailChars is how much of an over-budget result is kept. The TAIL,
	// not the head: compilers and test runners put the reason at the end, and the
	// head of a build log is provenance the model already has.
	toolResultTailChars = 6000
)

// truncateToolResultForModel bounds one tool result before it becomes a message.
//
// Returns the content to send and, when it was cut, a marker naming what was
// dropped. The marker is actionable on purpose: a small model that sees only
// "[...truncated]" re-runs the command to learn what it missed, which costs more
// than the bytes saved.
//
// Content at or under the cap is returned byte-identical — the common case must
// not be perturbed, or every tool-result assertion in the codebase moves.
//
// readable exempts a tool whose result IS the content the model asked to see.
// A `read` of a 300-line file that silently became its last 40 lines is a wrong
// answer, not a saving: the model asked for that file and would have to re-read
// it, paying twice. Output-producing tools (bash, fetch, search) are the ones
// whose tail is representative; file-content tools are not.
//
// artifactPath, when non-empty, names a file holding the FULL result (the
// caller persisted it via internal/artifacts before the cut). The marker then
// offers retrieval as the first move: the tail is a preview, not the only
// remaining copy.
func truncateToolResultForModel(toolName, content string, readable bool, artifactPath string) string {
	if readable || len(content) <= maxToolResultChars {
		return content
	}
	totalLines := strings.Count(content, "\n") + 1

	// Cut on a rune boundary, then on a line boundary, so the retained text is
	// never a half character or a half line.
	cut := len(content) - toolResultTailChars
	for cut < len(content) && !utf8.RuneStart(content[cut]) {
		cut++
	}
	if nl := strings.IndexByte(content[cut:], '\n'); nl >= 0 {
		cut += nl + 1
	}
	tail := content[cut:]
	keptLines := strings.Count(tail, "\n") + 1
	dropped := totalLines - keptLines

	retrieval := "re-run with a narrower command, or pipe through `head`/`tail`/`grep` if you need a specific part"
	if artifactPath != "" {
		retrieval = fmt.Sprintf(
			"read %s to retrieve all of it, or re-run with a narrower command / pipe through `head`/`tail`/`grep` for a specific part",
			artifactPath,
		)
	}
	marker := fmt.Sprintf(
		"[%s output truncated for context: showing the last %d of %d lines (%d dropped, %d of %d bytes kept). "+
			"The full output is still visible to the user; %s.]\n\n",
		toolName, keptLines, totalLines, dropped, len(tail), len(content), retrieval,
	)

	return marker + tail
}
