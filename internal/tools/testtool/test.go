package testtool

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/damien1141/a1/internal/tools/tooldef"

	"github.com/damien1141/a1/internal/llm"
)

const (
	testDefaultContextLines = 3
)

var testDescription = `Parse test runner output and extract failures with file:line references.

Parses go test, pytest, and cargo test output and returns a structured summary
with failure locations so the agent can jump directly to broken tests.
Output in another format (vitest, jest, bun test, ...) is NOT parsed: it comes
back flagged as unrecognized with the raw output, so read it yourself.`

// TestTool returns the test result interpreter tool definition + handler.
func TestTool() tooldef.Tool {
	return tooldef.Tool{
		Definition: llm.ToolDefinition{
			Name:        "test",
			Description: testDescription,
			Params: &llm.FunctionParameters{
				Type: "object",
				Properties: llm.Object{
					"output": llm.Object{
						"type":        "string",
						"description": "Raw test runner output to parse.",
					},
					"context": llm.Object{
						"type": "integer",
						"description": fmt.Sprintf(
							"Lines of context around each failure. Example: 3 (default: %d)",
							testDefaultContextLines,
						),
					},
				},
				Required: []string{"output"},
			},
			Readable: true,
		},
		DetailFromArgs: func(input json.RawMessage) string {
			var in testInput
			_ = json.Unmarshal(input, &in)
			t := strings.TrimSpace(in.Output)
			if len(t) > 40 {
				t = t[:40] + "..."
			}
			return fmt.Sprintf("test %s", t)
		},
		Run: runTest,
	}
}

type testInput struct {
	Output  string `json:"output"`
	Context int    `json:"context,omitempty"`
}

type testFailure struct {
	file string
	line int
	text string
}

func runTest(ctx context.Context, input json.RawMessage) (tooldef.Result, error) {
	var in testInput
	if err := json.Unmarshal(input, &in); err != nil {
		return tooldef.Result{}, fmt.Errorf("failed to parse test arguments: %w", err)
	}

	text := strings.TrimSpace(in.Output)
	if text == "" {
		return tooldef.Result{}, errors.New("output is required: paste the test runner output")
	}

	contextLines := in.Context
	if contextLines <= 0 {
		contextLines = testDefaultContextLines
	}

	failures := parseTestFailures(text)
	if len(failures) == 0 {
		// "No failures" is only honest for a format this parser knows. An
		// unrecognized runner (vitest, jest, bun test, ...) used to get the
		// same reassurance - false comfort that the suite passed.
		if !recognizableRunner(text) {
			body := "Unrecognized test output format - only go test, pytest, and cargo test are parsed. " +
				"Raw output follows; read it yourself.\n\n" + truncateForEcho(text)
			return tooldef.Result{
				Content: body,
				Detail:  "unrecognized format",
				Output:  body,
			}, nil
		}
		return tooldef.Result{
			Content: "No test failures detected in output",
			Detail:  "0 failures",
			Output:  "No test failures detected in output",
		}, nil
	}

	var out []string
	for _, f := range failures {
		out = append(out, formatTestFailure(ctx, f, contextLines)...)
	}

	content := strings.Join(out, "\n")
	detail := fmt.Sprintf("%d failures", len(failures))
	return tooldef.Result{Content: content, Detail: detail, Output: content}, nil
}

// recognizableRunner reports whether the output carries a marker of one of
// the three supported runners. Deliberately loose: a false positive only
// means the "no failures" verdict stands as before; a false negative tells
// the model the format is unknown instead of silently passing it.
func recognizableRunner(text string) bool {
	for _, re := range []*regexp.Regexp{
		// go test: package summary lines, verbose test lines, panics.
		regexp.MustCompile(`(?m)^(ok|FAIL)\s+\S|^--- (PASS|FAIL):|^panic:`),
		// pytest: node-id status lines or the summary bar.
		regexp.MustCompile(`(?m)(PASSED|FAILED|ERROR)\s+\S+::|^[ \t]*=+ .*(passed|failed|error)`),
		// cargo test: per-test result lines or the summary.
		regexp.MustCompile(`(?m)^test \S+ \.\.\. (ok|FAILED)|^test result:`),
	} {
		if re.MatchString(text) {
			return true
		}
	}
	return false
}

const unrecognizedEchoLimit = 16384

func truncateForEcho(text string) string {
	if len(text) <= unrecognizedEchoLimit {
		return text
	}
	return text[:unrecognizedEchoLimit] + fmt.Sprintf("\n\n[... truncated - %d bytes omitted]", len(text)-unrecognizedEchoLimit)
}

func parseTestFailures(text string) []testFailure {
	var failures []testFailure

	goTestRe := regexp.MustCompile(`(?m)^===\s+FAIL:\s+(\S+)\s+\(.*\)\s*$\n(?:\s+.*\n)*?\s+([^\s:]+):(\d+):\s+(.*)$`)
	for _, m := range goTestRe.FindAllStringSubmatch(text, -1) {
		ln, _ := strconv.Atoi(m[3])
		failures = append(failures, testFailure{
			file: m[2],
			line: ln,
			text: fmt.Sprintf("FAIL: %s — %s", m[1], m[4]),
		})
	}

	goPanicRe := regexp.MustCompile(`(?m)^panic:\s*(.*?)\s*$\n\s*([^\s:]+):(\d+)\s+\+\S+`)
	for _, m := range goPanicRe.FindAllStringSubmatch(text, -1) {
		ln, _ := strconv.Atoi(m[3])
		failures = append(failures, testFailure{
			file: m[2],
			line: ln,
			text: fmt.Sprintf("panic: %s", m[1]),
		})
	}

	pytestFailRe := regexp.MustCompile(`(?m)^FAILED\s+([^\s]+)::([^\s]+)\s+-\s+(.*)$`)
	for _, m := range pytestFailRe.FindAllStringSubmatch(text, -1) {
		failures = append(failures, testFailure{
			file: m[1],
			line: 0,
			text: fmt.Sprintf("FAILED: %s::%s — %s", m[1], m[2], m[3]),
		})
	}

	pytestTracebackRe := regexp.MustCompile(`(?m)^\s+([^\s:]+):(\d+):\s+(.*)$`)
	for _, m := range pytestTracebackRe.FindAllStringSubmatch(text, -1) {
		ln, _ := strconv.Atoi(m[2])
		failures = append(failures, testFailure{
			file: m[1],
			line: ln,
			text: m[3],
		})
	}

	cargoSectionRe := regexp.MustCompile(`(?m)^----\s+(\S+)\s+stdout\s*----\s*$`)
	cargoFileRe := regexp.MustCompile(`([^\s:]+):(\d+):\s*(.*)`)
	lines := strings.Split(text, "\n")
	for i := 0; i < len(lines); i++ {
		m := cargoSectionRe.FindStringSubmatch(lines[i])
		if m == nil {
			continue
		}
		testName := m[1]
		var bodyLines []string
		for j := i + 1; j < len(lines); j++ {
			if cargoSectionRe.MatchString(lines[j]) {
				break
			}
			bodyLines = append(bodyLines, lines[j])
		}
		body := strings.Join(bodyLines, "\n")
		for _, line := range strings.Split(body, "\n") {
			if strings.Contains(line, "assertion") || strings.Contains(line, "panic") ||
				strings.Contains(line, "error") {
				if fm := cargoFileRe.FindStringSubmatch(line); fm != nil {
					ln, _ := strconv.Atoi(fm[2])
					failures = append(failures, testFailure{
						file: fm[1],
						line: ln,
						text: fmt.Sprintf("FAIL: %s — %s", testName, fm[3]),
					})
				}
			}
		}
	}

	seen := make(map[string]bool)
	var unique []testFailure
	for _, f := range failures {
		key := fmt.Sprintf("%s:%d", f.file, f.line)
		if !seen[key] {
			seen[key] = true
			unique = append(unique, f)
		}
	}

	return unique
}

func formatTestFailure(ctx context.Context, f testFailure, contextLines int) []string {
	var out []string

	out = append(out, fmt.Sprintf("// %s", f.text))

	abs := f.file
	if !filepath.IsAbs(abs) {
		abs, _ = resolvePath(ctx, abs)
	}

	rel := tooldef.RelToCwd(ctx, abs)

	lines, err := readFileLines(abs)
	if err != nil {
		out = append(out, fmt.Sprintf("%s:%d#?? | (unable to read file: %v)", rel, f.line, err))
		return out
	}

	start := max(1, f.line-contextLines)
	end := min(len(lines), f.line+contextLines)
	if start > len(lines) {
		start = len(lines)
	}
	if start > end {
		start = end
	}

	out = append(out, "@file "+rel)

	for ln := start; ln <= end; ln++ {
		lineText := lines[ln-1]
		lineText = strings.TrimRight(lineText, "\r")
		prefix := "  "
		if ln == f.line {
			prefix = ">>"
		}
		out = append(out, fmt.Sprintf("%s:%s%4d|%s", rel, prefix, ln, lineText))
	}

	return out
}

func resolvePath(ctx context.Context, p string) (string, error) {
	if filepath.IsAbs(p) {
		return p, nil
	}
	cwd, err := tooldef.Cwd(ctx)
	if err != nil {
		return p, err
	}
	return filepath.Join(cwd, p), nil
}

func readFileLines(abs string) ([]string, error) {
	b, err := os.ReadFile(abs)
	if err != nil {
		return nil, err
	}
	text := utilNormalizeLF(string(b))
	return strings.Split(text, "\n"), nil
}

func utilNormalizeLF(s string) string {
	return strings.ReplaceAll(s, "\r\n", "\n")
}
