package writetool

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/damien1141/a1/internal/llm"
	"github.com/damien1141/a1/internal/tools/tooldef"
	"github.com/damien1141/a1/internal/util"
)

// MultiEditTool applies several edits across several files as ONE atomic step.
//
// Why this exists rather than "just call edit three times": the executor runs a
// turn's tool calls sequentially and each edit writes immediately, so a refactor
// that touches five files leaves the workspace half-rewritten when file four
// fails to match. That is a corrupt state the model then has to reason about —
// and the failure is usually a stale old_str, which is predictable and
// avoidable.
//
// So: every edit resolves against in-memory content first, and disk is touched
// only when ALL of them succeeded. A failure names the offending edit by index
// and writes nothing.
//
// Reuses applyEdit from edit.go, so matching, fuzzy fallback, line ranges and
// the miss diagnostics are identical to single-file editing — a batch that
// behaved differently would be a second implementation to keep in sync.

var multiEditDescription = `Apply several edits across several files in one step.

EVERY edit is validated first; if any one fails, NOTHING is written. Use this
for refactors that must land together — a rename touching five call sites, or a
signature change plus its callers. Three separate ` + "`edit`" + ` calls would leave
the tree half-changed if the third does not match.

Each edit takes the same fields as ` + "`edit`" + ` (path, old_str, new_str, with
start_line/end_line and fuzzy as alternatives to old_str). Edits are applied in
the order given, and later edits in the same file see earlier ones.

Returns a per-file diff. On failure, the error names which edit failed and why,
and the workspace is untouched.`

const (
	// multiEditMaxEdits bounds one call. Beyond this the model is better off
	// splitting the work: a single 50-edit batch is hard to reason about when it
	// fails, and the whole point is that failures are actionable.
	multiEditMaxEdits = 30
)

// MultiEditTool returns the atomic multi-file editor.
func MultiEditTool() tooldef.Tool {
	return tooldef.Tool{
		Definition: llm.ToolDefinition{
			Name:        "multi_edit",
			Description: multiEditDescription,
			Params: &llm.FunctionParameters{
				Type: "object",
				Properties: llm.Object{
					"edits": llm.Object{
						"type": "array",
						"description": fmt.Sprintf(
							"Edits to apply atomically, in order (max %d). Each: {path, old_str, new_str} "+
								"or {path, start_line, end_line, new_str}.", multiEditMaxEdits,
						),
						"items": llm.Object{
							"type": "object",
							"properties": llm.Object{
								"path":       llm.Object{"type": "string", "description": "File path."},
								"old_str":    llm.Object{"type": "string", "description": "Exact text to replace (omit for a line range)."},
								"new_str":    llm.Object{"type": "string", "description": "Replacement text; empty deletes."},
								"start_line": llm.Object{"type": "integer", "description": "1-based inclusive first line to replace."},
								"end_line":   llm.Object{"type": "integer", "description": "1-based inclusive last line to replace."},
								"fuzzy":      llm.Object{"type": "boolean", "description": "Match ignoring leading whitespace."},
							},
							"required": []string{"path"},
						},
					},
				},
				Required: []string{"edits"},
			},
		},
		DetailFromArgs: func(input json.RawMessage) string {
			var in multiEditInput
			_ = json.Unmarshal(input, &in)
			if len(in.Edits) == 0 {
				return "multi_edit"
			}
			files := map[string]bool{}
			for _, e := range in.Edits {
				files[strings.TrimSpace(e.Path)] = true
			}
			return fmt.Sprintf("multi_edit %d edits across %d files", len(in.Edits), len(files))
		},
		Run: runMultiEdit,
	}
}

type multiEditInput struct {
	Edits []editInput `json:"edits"`
}

func runMultiEdit(ctx context.Context, input json.RawMessage) (tooldef.Result, error) {
	var in multiEditInput
	if err := json.Unmarshal(input, &in); err != nil {
		return tooldef.Result{}, fmt.Errorf("failed to parse multi_edit arguments: %w", err)
	}
	if len(in.Edits) == 0 {
		return tooldef.Result{}, errors.New("multi_edit requires at least one edit")
	}
	if len(in.Edits) > multiEditMaxEdits {
		return tooldef.Result{}, fmt.Errorf(
			"multi_edit takes at most %d edits per call (got %d) — split the work so a failure is diagnosable",
			multiEditMaxEdits, len(in.Edits),
		)
	}

	// Phase 1: resolve every edit in memory. Nothing is written yet.
	//
	// pending maps absolute path -> current content, so successive edits to the
	// same file compose in order rather than each starting from the on-disk copy.
	pending := make(map[string]string, len(in.Edits))
	original := make(map[string]string, len(in.Edits))
	display := make(map[string]string, len(in.Edits))
	var order []string

	for i := range in.Edits {
		e := in.Edits[i]
		rel := strings.TrimSpace(e.Path)
		if rel == "" {
			return tooldef.Result{}, fmt.Errorf("edit %d: path is required", i+1)
		}
		abs, err := tooldef.ResolveToCwd(ctx, rel)
		if err != nil {
			return tooldef.Result{}, fmt.Errorf("edit %d (%s): %w", i+1, rel, err)
		}
		if _, seen := pending[abs]; !seen {
			content, err := os.ReadFile(abs)
			if err != nil {
				return tooldef.Result{}, fmt.Errorf("edit %d (%s): %w", i+1, rel, err)
			}
			text := util.NormalizeLF(string(content))
			pending[abs] = text
			original[abs] = text
			display[abs] = tooldef.RelToCwd(ctx, abs)
			order = append(order, abs)
		}
		// applyEdit renders diagnostics against in.Path, so give it the resolved
		// path — the message should name something the caller can open.
		e.Path = abs
		next, err := applyEdit(pending[abs], e)
		if err != nil {
			return tooldef.Result{}, fmt.Errorf(
				"edit %d of %d (%s) failed, so NOTHING was written: %w", i+1, len(in.Edits), rel, err,
			)
		}
		pending[abs] = next
	}

	// Phase 2: write. Every edit resolved, so this is the commit point.
	//
	// A write failure here cannot roll back the files already written — the
	// alternative is holding every file's content in memory and restoring on
	// error, which for a 30-file refactor risks a worse inconsistency if the
	// restore itself fails. Instead the error names which file broke and that
	// earlier writes stand, so the model can finish the job deliberately.
	var written []string
	for _, abs := range order {
		if pending[abs] == original[abs] {
			continue // an edit that resolved to no change
		}
		if err := os.WriteFile(abs, []byte(pending[abs]), 0o644); err != nil {
			sort.Strings(written)
			return tooldef.Result{}, fmt.Errorf(
				"wrote %s but failed on %s: %w — the earlier files are already changed, "+
					"re-run the remaining edits", strings.Join(written, ", "), display[abs], err,
			)
		}
		written = append(written, display[abs])
	}

	// Phase 3: report the diff of each changed file.
	var body strings.Builder
	changedFiles, changedEdits := 0, 0
	for _, abs := range order {
		if pending[abs] == original[abs] {
			continue
		}
		changedFiles++
		changedEdits += countEdits(in.Edits, abs)
		fmt.Fprintf(&body, "Updated %s.\n\n%s\n", display[abs],
			util.GenerateFileDiff(abs, original[abs], pending[abs], 3))
	}
	if changedFiles == 0 {
		return tooldef.Result{
			Content: "multi_edit: all edits resolved to no change — the files already read that way.",
			Detail:  "multi_edit: no change",
			Output:  "no change",
		}, nil
	}

	head := fmt.Sprintf("Applied %d edit(s) across %d file(s).\n\n", changedEdits, changedFiles)
	content := head + strings.TrimRight(body.String(), "\n")
	return tooldef.Result{
		Content: content,
		Detail:  fmt.Sprintf("multi_edit: %d files", changedFiles),
		Output:  content,
	}, nil
}

// countEdits reports how many edits targeted abs.
func countEdits(edits []editInput, abs string) int {
	n := 0
	for _, e := range edits {
		if e.Path == abs {
			n++
		}
	}
	return n
}
