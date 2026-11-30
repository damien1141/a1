package writetool

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/damien1141/a1/internal/llm"
	"github.com/damien1141/a1/internal/tools/tooldef"
	"github.com/damien1141/a1/internal/util"
)

var editDescription = `Replace text in a file. Two ways to say where:

1. By exact text — 'old_str' (must match byte for byte and be unique) plus 'new_str'.
2. By line range — 'start_line' and 'end_line' (1-based, inclusive) plus 'new_str'.
   Use this when you already know where the text is.

Options:
- 'fuzzy': true matches 'old_str' ignoring leading whitespace. Use when the
  indentation differs from what you typed; the file's own indentation is kept.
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
						"description": "Exact text to find. Must be unique in the file. Omit when using start_line/end_line.",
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
						"description": "Last line to replace (1-based, inclusive).",
					},
					"fuzzy": llm.Object{
						"type":        "boolean",
						"description": "Match old_str ignoring LEADING whitespace per line. Use when indentation differs.",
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
	Path      string `json:"path"`
	OldStr    string `json:"old_str"`
	NewStr    string `json:"new_str"`
	StartLine int    `json:"start_line,omitempty"`
	EndLine   int    `json:"end_line,omitempty"`
	Fuzzy     bool   `json:"fuzzy,omitempty"`
}

// applyEdit resolves one edit against the file's content and returns the new
// content. Pure: no I/O, so a batch can run every edit against an in-memory map
// and only touch disk once all of them resolve.
func applyEdit(fileStr string, in editInput) (string, error) {
	oldStr := util.NormalizeLF(in.OldStr)
	newStr := util.NormalizeLF(in.NewStr)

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
	if count == 0 && in.Fuzzy && !rangeMode {
		if real, ok := findIgnoringIndent(fileStr, oldStr); ok {
			oldStr = real
			count = strings.Count(fileStr, oldStr)
		}
	}
	if count == 0 {
		return "", errors.New(diagnoseEditMiss(fileStr, oldStr).render(in.Path, in.OldStr))
	}
	if count > 1 {
		return "", errors.New(ambiguityReport(fileStr, oldStr, in.Path, count))
	}
	return strings.Replace(fileStr, oldStr, newStr, 1), nil
}

func runEdit(ctx context.Context, input json.RawMessage) (tooldef.Result, error) {
	var in editInput
	if err := json.Unmarshal(input, &in); err != nil {
		return tooldef.Result{}, fmt.Errorf("failed to parse edit arguments: %w", err)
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
	path, err := tooldef.ResolveToCwd(ctx, path)
	if err != nil {
		return tooldef.Result{}, err
	}

	content, err := os.ReadFile(path)
	if err != nil {
		return tooldef.Result{}, fmt.Errorf("failed to read file %s: %w", path, err)
	}
	fileStr := util.NormalizeLF(string(content))
	oldStr := util.NormalizeLF(in.OldStr)
	newStr := util.NormalizeLF(in.NewStr)

	// Line-range mode: the model already knows where the text is, so string
	// matching is theatre. This is the escape hatch that stops bulk edits from
	// reaching for a shell heredoc.
	rangeMode := in.StartLine > 0 || in.EndLine > 0
	if rangeMode {
		end := in.EndLine
		if end == 0 {
			end = in.StartLine
		}
		oldStr, err = replacementRange(fileStr, in.StartLine, end)
		if err != nil {
			return tooldef.Result{}, fmt.Errorf("edit %s: %w", path, err)
		}
		if oldStr == "" {
			return tooldef.Result{}, fmt.Errorf("edit %s: lines %d-%d are empty", path, in.StartLine, end)
		}
	} else if oldStr == "" {
		return tooldef.Result{}, errors.New("edit requires old_str, or start_line/end_line")
	}

	count := strings.Count(fileStr, oldStr)
	if count == 0 && in.Fuzzy && !rangeMode {
		// Whitespace-tolerant fallback: match ignoring leading indentation, then
		// replace the EXACT file text that matched (never the model's spacing, or
		// the edit would rewrite indentation as a side effect).
		if real, ok := findIgnoringIndent(fileStr, oldStr); ok {
			oldStr = real
			count = strings.Count(fileStr, oldStr)
		}
	}
	if count == 0 {
		return tooldef.Result{}, errors.New(diagnoseEditMiss(fileStr, oldStr).render(path, in.OldStr))
	}
	if count > 1 {
		return tooldef.Result{}, errors.New(ambiguityReport(fileStr, oldStr, path, count))
	}

	newContent := strings.Replace(fileStr, oldStr, newStr, 1)

	if err := os.WriteFile(path, []byte(newContent), 0o644); err != nil {
		return tooldef.Result{}, fmt.Errorf("failed to write file %s: %w", path, err)
	}

	display := tooldef.RelToCwd(ctx, path)
	body := fmt.Sprintf("Updated %s.\n\n%s", display,
		util.GenerateFileDiff(path, fileStr, newContent, 3))

	return tooldef.Result{
		Content: body,
		Detail:  fmt.Sprintf("edited %s", display),
		Output:  body,
	}, nil
}
