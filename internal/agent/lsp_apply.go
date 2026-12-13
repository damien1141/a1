package agent

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"time"

	"github.com/damien1141/a1/internal/tools/lsptool"
)

// postEditDiagnostics is Crush's apply.go, a1-shaped: after a
// file-mutating tool succeeds, sync the language server with the new
// content and append whatever diagnostics it publishes to the tool
// result. The model sees compile errors in the same round the edit
// landed instead of discovering them at the next build.
//
// Silent by design: no server for the file type, server down, no
// diagnostics — all return "". Diagnostics never fail the tool call.
func (e *Executor) postEditDiagnostics(ctx context.Context, toolName string, args json.RawMessage) string {
	if e.lspManager == nil {
		return "" // fail-safe: never rely on the caller's guard
	}
	paths := editedPaths(toolName, args)
	if len(paths) == 0 {
		return ""
	}
	if len(paths) > 5 {
		paths = paths[:5] // a huge multi_edit shouldn't dominate the round
	}
	diagCtx, cancel := context.WithTimeout(ctx, 10*time.Second) // total budget
	defer cancel()

	var notes []string
	seen := map[string]bool{}
	for _, p := range paths {
		if !filepath.IsAbs(p) {
			p = filepath.Join(e.cwd, p)
		}
		if seen[p] {
			continue
		}
		seen[p] = true
		client, err := e.lspManager.ClientForFile(diagCtx, p)
		if err != nil || client == nil {
			continue // non-Go file or server unavailable: silent
		}
		diags := client.AwaitDiagnostics(diagCtx, p)
		if len(diags) == 0 {
			continue
		}
		notes = append(notes, lsptool.FormatDiagnostics(p, diags))
	}
	if len(notes) == 0 {
		return ""
	}
	return "post-edit language-server diagnostics:\n\n" + strings.Join(notes, "\n\n")
}

// editedPaths extracts the file paths a mutating tool touched.
func editedPaths(toolName string, args json.RawMessage) []string {
	switch toolName {
	case "edit", "write":
		var in struct {
			Path string `json:"path"`
		}
		if json.Unmarshal(args, &in) == nil && in.Path != "" {
			return []string{in.Path}
		}
	case "multi_edit":
		var in struct {
			Edits []struct {
				Path string `json:"path"`
			} `json:"edits"`
		}
		if json.Unmarshal(args, &in) == nil {
			var paths []string
			for _, ed := range in.Edits {
				if ed.Path != "" {
					paths = append(paths, ed.Path)
				}
			}
			return paths
		}
	}
	return nil
}
