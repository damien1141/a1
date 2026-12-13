package writetool

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"strings"

	"github.com/damien1141/a1/internal/llm"
	"github.com/damien1141/a1/internal/tools/tooldef"
	"github.com/damien1141/a1/internal/util"
)

var editDescription = `Replace text in a file. Two ways to say where:

1. By exact text — 'old_str' (must match byte for byte) plus 'new_str'.
   By default old_str must be UNIQUE in the file; a failure names every
   occurrence. 'replace_all': true replaces every occurrence instead.
2. By line range — 'start_line' and 'end_line' (1-based, inclusive) plus 'new_str'.
   Use this when you already know where the text is.

Options:
- 'fuzzy': true matches 'old_str' ignoring leading and trailing whitespace per
  line. Use when the indentation differs from what you typed; the file's own
  indentation is kept.
- 'replace_all': true replaces every occurrence of old_str (default: require
  uniqueness, add surrounding lines to disambiguate).
- 'new_str' empty deletes the matched text.
- A failed match reports the closest lines with line numbers — read them and
  retry rather than switching to a shell command.

Use the 'write' tool to create a file or replace it entirely.`

// EditTool returns the str_replace tool definition + handler.
func EditTool() tooldef.Tool {
	return tooldef.Tool{
		Definition: llm.ToolDefinition{
			Name:        "edit",
			Description: editDescription,
			Params: &llm.FunctionParameters{
				Type: "object",
				Properties: llm.Object{
					"path": llm.Object{
						"type":        "string",
						"description": "File path to modify.",
					},
					"old_str": llm.Object{
						"type":        "string",
						"description": "Exact text to find. Must be unique in the file unless replace_all is true. Omit when using start_line/end_line.",
					},
					"new_str": llm.Object{
						"type":        "string",
						"description": "Text to replace 'old_str' with (or to replace the line range).",
					},
					"start_line": llm.Object{
						"type":        "integer",
						"description": "Replace this line (1-based, inclusive) through end_line instead of matching old_str.",
					},
					"end_line": llm.Object{
						"type":        "integer",
						"description": "Last line to replace (1-based, inclusive). Optional; omit to replace only the start_line itself.",
					},
					"fuzzy": llm.Object{
						"type":        "boolean",
						"description": "Match old_str ignoring LEADING AND TRAILING whitespace per line. Use when indentation differs.",
					},
					"replace_all": llm.Object{
						"type":        "boolean",
						"description": "Replace every occurrence of old_str instead of requiring it to be unique.",
					},
				},
				Required: []string{"path", "new_str"},
			},
		},
		DetailFromArgs: func(input json.RawMessage) string {
			var in editInput
			_ = json.Unmarshal(input, &in)
			return strings.TrimSpace(in.Path)
		},
		Run: runEdit,
	}
}

type editInput struct {
	Path      string               `json:"path"`
	OldStr    string               `json:"old_str"`
	NewStr    string               `json:"new_str"`
	StartLine int                  `json:"start_line,omitempty"`
	EndLine   int                  `json:"end_line,omitempty"`
	Fuzzy     tooldef.FlexibleBool `json:"fuzzy,omitempty"`
	// ReplaceAll swaps the uniqueness requirement for "every occurrence": the
	// model's most common intent behind an ambiguous old_str that is not
	// stale but genuinely repeated (a symbol used N times in one file).
	ReplaceAll tooldef.FlexibleBool `json:"replace_all,omitempty"`
	// Regex treats old_str as a Go pattern instead of literal text. new_str
	// stays literal (no $1-style expansion): the edit tool's job is precision,
	// and backreference cleverness belongs in the script tool where it can be
	// tested.
	Regex tooldef.FlexibleBool `json:"regex,omitempty"`
	// Append adds new_str to the end of the file (echo >> semantics, with the
	// guard and the diff the shell lacks). Takes only new_str.
	Append tooldef.FlexibleBool `json:"append,omitempty"`
}

// applyEdit resolves one edit against the file's content and returns the new
// content. Pure: no I/O, so a batch can run every edit against an in-memory map
// and only touch disk once all of them resolve.
func applyEdit(fileStr string, in editInput) (string, error) {
	newStr := util.NormalizeLF(in.NewStr)

	// Append: echo >> semantics with the safety the shell lacks — the result
	// is diffed, the read-before-edit guard still applies, and a separating
	// newline is inserted when the file does not end with one, so the append
	// never glues onto the last line.
	if in.Append.Value() {
		if newStr == "" {
			return "", errors.New("append requires a non-empty new_str")
		}
		out := fileStr
		if out != "" && !strings.HasSuffix(out, "\n") {
			out += "\n"
		}
		return out + newStr, nil
	}

	oldStr := util.NormalizeLF(in.OldStr)

	if in.Regex.Value() {
		if in.StartLine > 0 || in.EndLine > 0 {
			return "", errors.New(
				"regex and start_line/end_line are mutually exclusive — a pattern matches text, a range picks it by position")
		}
		return applyRegexEdit(fileStr, in, newStr)
	}

	rangeMode := in.StartLine > 0 || in.EndLine > 0
	if rangeMode {
		end := in.EndLine
		if end == 0 {
			end = in.StartLine
		}
		var err error
		oldStr, err = replacementRange(fileStr, in.StartLine, end)
		if err != nil {
			return "", err
		}
		if oldStr == "" {
			return "", fmt.Errorf("lines %d-%d are empty", in.StartLine, end)
		}
	} else if oldStr == "" {
		return "", errors.New("edit requires old_str, or start_line/end_line")
	}

	count := strings.Count(fileStr, oldStr)
	if count == 0 && in.Fuzzy.Value() && !rangeMode {
		// Whitespace-tolerant fallback: match ignoring indentation, then
		// replace the EXACT file text that matched (never the model's spacing, or
		// the edit would rewrite indentation as a side effect).
		if real, ok := findIgnoringWhitespace(fileStr, oldStr); ok {
			oldStr = real
			count = strings.Count(fileStr, oldStr)
		}
	}
	if count == 0 {
		return "", errors.New(diagnoseEditMiss(fileStr, oldStr).render(in.Path, in.OldStr, in.Fuzzy.Value()))
	}
	if count > 1 && !in.ReplaceAll.Value() {
		return "", errors.New(ambiguityReport(fileStr, oldStr, in.Path, count))
	}
	n := 1
	if in.ReplaceAll.Value() {
		n = -1
	}
	return strings.Replace(fileStr, oldStr, newStr, n), nil
}

// applyRegexEdit applies a regexp edit with the same discipline as a literal
// one: exactly one match unless replace_all, with an ambiguity report that
// names the match locations. Splicing is done manually so new_str can never
// be expanded by regexp replacement semantics.
func applyRegexEdit(fileStr string, in editInput, newStr string) (string, error) {
	pattern := util.NormalizeLF(in.OldStr)
	if pattern == "" {
		return "", errors.New("regex requires a non-empty pattern")
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return "", fmt.Errorf("regex %s is invalid: %v — if you meant literal text, escape the metacharacters (. + * ? ( ) [ ] { } | \\ ^ $) or drop regex:true",
			clipLine(in.OldStr, 80), err)
	}
	matches := re.FindAllStringIndex(fileStr, -1)
	if len(matches) == 0 {
		return "", fmt.Errorf("no match for regex %s in %s — if you meant literal text (it may contain . + * ? ( ) [ ] { } | \\ ^ $), drop regex:true or escape them",
			clipLine(in.OldStr, 80), in.Path)
	}
	if len(matches) > 1 && !in.ReplaceAll.Value() {
		return "", errors.New(regexAmbiguityReport(fileStr, in.Path, matches))
	}
	var b strings.Builder
	last := 0
	limit := len(matches)
	if !in.ReplaceAll.Value() {
		limit = 1
	}
	for _, m := range matches[:limit] {
		b.WriteString(fileStr[last:m[0]])
		b.WriteString(newStr)
		last = m[1]
	}
	b.WriteString(fileStr[last:])
	return b.String(), nil
}

// dominantLineEnding reports the line ending a file predominantly uses, so a
// surgical edit restores it after LF-normalised matching instead of silently
// converting the whole file (sed-level byte fidelity). Mixed files: the
// majority wins. Files with no CR keep "\n".
func dominantLineEnding(raw string) string {
	crlf := strings.Count(raw, "\r\n")
	loneLF := strings.Count(raw, "\n") - crlf
	loneCR := strings.Count(raw, "\r") - crlf
	switch {
	case crlf > loneLF && crlf > loneCR:
		return "\r\n"
	case loneCR > crlf && loneCR > loneLF:
		return "\r"
	}
	return "\n"
}

func runEdit(ctx context.Context, input json.RawMessage) (tooldef.Result, error) {
	var in editInput
	if err := json.Unmarshal(input, &in); err != nil {
		return tooldef.Result{}, fmt.Errorf("failed to parse edit arguments: %w", err)
	}
	// mode=append rides this handler (the write tool dispatches it here):
	// detect the envelope flag; from here on it is just in.Append.
	var envelope struct {
		Mode string `json:"mode"`
	}
	if json.Unmarshal(input, &envelope) == nil &&
		strings.EqualFold(strings.TrimSpace(envelope.Mode), "append") {
		in.Append = tooldef.FlexibleBool(true)
	}
	path := strings.TrimSpace(in.Path)
	if path == "" {
		var m map[string]any
		if err := json.Unmarshal(input, &m); err == nil {
			if p, ok := m["file_path"].(string); ok {
				path = strings.TrimSpace(p)
			}
		}
	}
	if path == "" {
		return tooldef.Result{}, errors.New("edit requires a non-empty path")
	}
	// Field validation before any I/O, so edit and multi_edit reject the same
	// malformed payloads the same way (see validateEditFields).
	if err := validateEditFields("edit", in); err != nil {
		return tooldef.Result{}, err
	}
	path, err := tooldef.ResolveToCwd(ctx, path)
	if err != nil {
		return tooldef.Result{}, err
	}

	content, readErr := os.ReadFile(path)
	existed := readErr == nil
	if readErr != nil {
		if !in.Append.Value() || !errors.Is(readErr, fs.ErrNotExist) {
			return tooldef.Result{}, fmt.Errorf("failed to read file %s: %w", path, readErr)
		}
		// append to a missing file creates it — echo >> semantics.
		content = nil
	}
	raw := string(content)
	// Surgical edits must not convert the file's line endings as a side
	// effect: match and edit on LF-normalised text, then restore the file's
	// own dominant ending before writing.
	ending := dominantLineEnding(raw)
	fileStr := util.NormalizeLF(raw)

	// applyEdit is the single matching implementation: multi_edit and
	// write(mode=edit) all route through it, so diagnostics, the fuzzy
	// fallback, and replace_all cannot drift between surfaces. in.Path is the
	// resolved path so a miss diagnostic names something openable.
	in.Path = path
	rangeMode := in.StartLine > 0 || in.EndLine > 0
	next, err := applyEdit(fileStr, in)
	if err != nil {
		if rangeMode {
			return tooldef.Result{}, fmt.Errorf("edit %s: %w", path, err)
		}
		return tooldef.Result{}, err
	}

	diffNext := next
	if ending != "\n" {
		next = strings.ReplaceAll(next, "\n", ending)
	}
	if err := os.WriteFile(path, []byte(next), 0o644); err != nil {
		return tooldef.Result{}, fmt.Errorf("failed to write file %s: %w", path, err)
	}

	display := tooldef.RelToCwd(ctx, path)
	var body string
	if existed {
		body = fmt.Sprintf("Updated %s.\n\n%s", display,
			util.GenerateFileDiff(path, fileStr, diffNext, 3))
	} else {
		body = fmt.Sprintf("Created %s by appending.\n\n%s", display, prefixedLines(diffNext, "+"))
	}

	return tooldef.Result{
		Content: body,
		Detail:  fmt.Sprintf("edited %s", display),
		Output:  body,
	}, nil
}
