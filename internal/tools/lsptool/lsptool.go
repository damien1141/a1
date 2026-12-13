// Package lsptool exposes the LSP stack as agent tools: go to
// definition, find references, hover, and read published diagnostics.
// The session's language-server manager rides the tool-call context
// (lsp.WithManager), so these tools are stateless definitions in the
// registry and resolve their server at call time.
package lsptool

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	powernapprotocol "github.com/charmbracelet/x/powernap/pkg/lsp/protocol"

	"github.com/damien1141/a1/internal/llm"
	"github.com/damien1141/a1/internal/lsp"
	"github.com/damien1141/a1/internal/tools/tooldef"
)

// LspTools returns the LSP tool set for registry inclusion.
func LspTools() []tooldef.Tool {
	return []tooldef.Tool{DefinitionTool(), ReferencesTool(), HoverTool(), DiagnosticsTool(), RenameTool(), CallHierarchyTool(), ConfigureTool()}
}

type positionInput struct {
	Path      string `json:"path"`
	Line      int    `json:"line"`
	Character int    `json:"character"`
}

type renameInput struct {
	Path      string `json:"path"`
	Line      int    `json:"line"`
	Character int    `json:"character"`
	NewName   string `json:"new_name"`
}

type pathInput struct {
	Path string `json:"path"`
}

func clientFor(ctx context.Context, path string) (*lsp.Client, error) {
	m := lsp.ManagerFromCtx(ctx)
	if m == nil {
		return nil, fmt.Errorf("code intelligence is not available in this context")
	}
	c, err := m.ClientForFile(ctx, path)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, fmt.Errorf("no language server is configured for %q files — install one or add it to the LSP server config",
			strings.TrimPrefix(filepath.Ext(path), "."))
	}
	return c, nil
}

// ---- definition ----

const definitionDescription = `Go to the definition of the symbol at a position in a file.

Requires the file, the 1-based line, and the 1-based character (column) of
the symbol reference. Returns the definition location(s) with source context.
Uses the session's language server (e.g. gopls for Go files).`

func DefinitionTool() tooldef.Tool {
	return tooldef.Tool{
		Definition: llm.ToolDefinition{
			Name:        "lsp_definition",
			Description: definitionDescription,
			Readable:    true,
			Params: &llm.FunctionParameters{
				Type: "object",
				Properties: llm.Object{
					"path":      llm.Object{"type": "string", "description": "File containing the symbol reference. Example: internal/agent/engine.go"},
					"line":      llm.Object{"type": "integer", "description": "1-based line of the reference. Example: 456"},
					"character": llm.Object{"type": "integer", "description": "1-based column of the reference. Example: 20"},
				},
				Required: []string{"path", "line", "character"},
			},
		},
		DetailFromArgs: func(input json.RawMessage) string {
			var in positionInput
			_ = json.Unmarshal(input, &in)
			return fmt.Sprintf("definition %s:%d", in.Path, in.Line)
		},
		Run: func(ctx context.Context, input json.RawMessage) (tooldef.Result, error) {
			var in positionInput
			if err := json.Unmarshal(input, &in); err != nil {
				return tooldef.Result{Content: fmt.Sprintf("invalid arguments: %v", err)}, nil
			}
			c, err := clientFor(ctx, in.Path)
			if err != nil {
				return tooldef.Result{Content: err.Error()}, nil
			}
			locations, err := c.Definition(ctx, in.Path, in.Line, in.Character)
			if err != nil {
				return tooldef.Result{Content: fmt.Sprintf("definition lookup failed: %v", err)}, nil
			}
			return tooldef.Result{Content: formatLocations("definition", in.Path, locations)}, nil
		},
	}
}

// ---- references ----

const referencesDescription = `Find all references to the symbol at a position in a file.

Requires the file, the 1-based line, and the 1-based character of the symbol.
Returns every reference location with source context. Uses the session's
language server.`

func ReferencesTool() tooldef.Tool {
	return tooldef.Tool{
		Definition: llm.ToolDefinition{
			Name:        "lsp_references",
			Description: referencesDescription,
			Readable:    true,
			Params: &llm.FunctionParameters{
				Type: "object",
				Properties: llm.Object{
					"path":      llm.Object{"type": "string", "description": "File containing the symbol. Example: internal/agent/engine.go"},
					"line":      llm.Object{"type": "integer", "description": "1-based line of the symbol. Example: 456"},
					"character": llm.Object{"type": "integer", "description": "1-based column of the symbol. Example: 20"},
				},
				Required: []string{"path", "line", "character"},
			},
		},
		DetailFromArgs: func(input json.RawMessage) string {
			var in positionInput
			_ = json.Unmarshal(input, &in)
			return fmt.Sprintf("references %s:%d", in.Path, in.Line)
		},
		Run: func(ctx context.Context, input json.RawMessage) (tooldef.Result, error) {
			var in positionInput
			if err := json.Unmarshal(input, &in); err != nil {
				return tooldef.Result{Content: fmt.Sprintf("invalid arguments: %v", err)}, nil
			}
			c, err := clientFor(ctx, in.Path)
			if err != nil {
				return tooldef.Result{Content: err.Error()}, nil
			}
			locations, err := c.References(ctx, in.Path, in.Line, in.Character)
			if err != nil {
				return tooldef.Result{Content: fmt.Sprintf("references lookup failed: %v", err)}, nil
			}
			return tooldef.Result{Content: formatLocations("references", in.Path, locations)}, nil
		},
	}
}

// ---- hover ----

const hoverDescription = `Show the hover information (type, signature, documentation) for the symbol
at a position in a file. Requires the file, the 1-based line, and the 1-based
character. Uses the session's language server.`

func HoverTool() tooldef.Tool {
	return tooldef.Tool{
		Definition: llm.ToolDefinition{
			Name:        "lsp_hover",
			Description: hoverDescription,
			Readable:    true,
			Params: &llm.FunctionParameters{
				Type: "object",
				Properties: llm.Object{
					"path":      llm.Object{"type": "string", "description": "File containing the symbol. Example: internal/agent/engine.go"},
					"line":      llm.Object{"type": "integer", "description": "1-based line of the symbol. Example: 456"},
					"character": llm.Object{"type": "integer", "description": "1-based column of the symbol. Example: 20"},
				},
				Required: []string{"path", "line", "character"},
			},
		},
		DetailFromArgs: func(input json.RawMessage) string {
			var in positionInput
			_ = json.Unmarshal(input, &in)
			return fmt.Sprintf("hover %s:%d", in.Path, in.Line)
		},
		Run: func(ctx context.Context, input json.RawMessage) (tooldef.Result, error) {
			var in positionInput
			if err := json.Unmarshal(input, &in); err != nil {
				return tooldef.Result{Content: fmt.Sprintf("invalid arguments: %v", err)}, nil
			}
			c, err := clientFor(ctx, in.Path)
			if err != nil {
				return tooldef.Result{Content: err.Error()}, nil
			}
			hover, err := c.Hover(ctx, in.Path, in.Line, in.Character)
			if err != nil {
				return tooldef.Result{Content: fmt.Sprintf("hover lookup failed: %v", err)}, nil
			}
			if hover == nil {
				return tooldef.Result{Content: "no hover information at that position"}, nil
			}
			return tooldef.Result{Content: formatHover(hover)}, nil
		},
	}
}

// ---- diagnostics ----

const diagnosticsDescription = `Read the compiler/linter diagnostics (errors, warnings) the language server
has published for a file. Opens the file with the server and waits briefly
for diagnostics to arrive. Returns severity, position, and message per entry.`

func DiagnosticsTool() tooldef.Tool {
	return tooldef.Tool{
		Definition: llm.ToolDefinition{
			Name:        "lsp_diagnostics",
			Description: diagnosticsDescription,
			Readable:    true,
			Params: &llm.FunctionParameters{
				Type: "object",
				Properties: llm.Object{
					"path": llm.Object{"type": "string", "description": "File to check. Example: internal/agent/engine.go"},
				},
				Required: []string{"path"},
			},
		},
		DetailFromArgs: func(input json.RawMessage) string {
			var in pathInput
			_ = json.Unmarshal(input, &in)
			return fmt.Sprintf("diagnostics %s", in.Path)
		},
		Run: func(ctx context.Context, input json.RawMessage) (tooldef.Result, error) {
			var in pathInput
			if err := json.Unmarshal(input, &in); err != nil {
				return tooldef.Result{Content: fmt.Sprintf("invalid arguments: %v", err)}, nil
			}
			c, err := clientFor(ctx, in.Path)
			if err != nil {
				return tooldef.Result{Content: err.Error()}, nil
			}
			if err := c.EnsureFileOpen(ctx, in.Path); err != nil {
				return tooldef.Result{Content: fmt.Sprintf("could not open file with server: %v", err)}, nil
			}
			diags := c.AwaitDiagnostics(ctx, in.Path)
			return tooldef.Result{Content: FormatDiagnostics(in.Path, diags)}, nil
		},
	}
}

// ---- rename ----

const renameDescription = `Propose a symbol rename across the workspace.

Requires the file, the 1-based line, and the 1-based character of the symbol,
plus the new name. The language server computes every affected location; the
result is a PROPOSAL (file:line:col → new name) — apply it with edit/multi_edit
so every change goes through the permission gate and stays visible in the
transcript. This tool never writes files itself.`

func RenameTool() tooldef.Tool {
	return tooldef.Tool{
		Definition: llm.ToolDefinition{
			Name:        "lsp_rename",
			Description: renameDescription,
			Readable:    true,
			Params: &llm.FunctionParameters{
				Type: "object",
				Properties: llm.Object{
					"path":      llm.Object{"type": "string", "description": "File containing the symbol. Example: internal/agent/engine.go"},
					"line":      llm.Object{"type": "integer", "description": "1-based line of the symbol. Example: 456"},
					"character": llm.Object{"type": "integer", "description": "1-based column of the symbol. Example: 20"},
					"new_name":  llm.Object{"type": "string", "description": "The new symbol name. Example: SessionCwd"},
				},
				Required: []string{"path", "line", "character", "new_name"},
			},
		},
		DetailFromArgs: func(input json.RawMessage) string {
			var in renameInput
			_ = json.Unmarshal(input, &in)
			return fmt.Sprintf("rename → %s (%s:%d)", in.NewName, in.Path, in.Line)
		},
		Run: func(ctx context.Context, input json.RawMessage) (tooldef.Result, error) {
			var in renameInput
			if err := json.Unmarshal(input, &in); err != nil {
				return tooldef.Result{Content: fmt.Sprintf("invalid arguments: %v", err)}, nil
			}
			if strings.TrimSpace(in.NewName) == "" {
				return tooldef.Result{Content: "new_name is required"}, nil
			}
			c, err := clientFor(ctx, in.Path)
			if err != nil {
				return tooldef.Result{Content: err.Error()}, nil
			}
			edit, err := c.Rename(ctx, in.Path, in.Line, in.Character, in.NewName)
			if err != nil {
				return tooldef.Result{Content: fmt.Sprintf("rename proposal failed: %v", err)}, nil
			}
			if edit == nil {
				return tooldef.Result{Content: "the server proposed no changes (is the position on a symbol?)"}, nil
			}
			return tooldef.Result{Content: formatRenameProposal(edit, in.NewName)}, nil
		},
	}
}

// ---- call hierarchy ----

type callHierarchyInput struct {
	Path      string `json:"path"`
	Line      int    `json:"line"`
	Character int    `json:"character"`
	Direction string `json:"direction"` // "incoming" (callers) or "outgoing" (callees)
}

const callHierarchyDescription = `Show the call hierarchy at a position: who calls this function (incoming)
or what this function calls (outgoing). One level per call; recurse by
issuing another call on a returned symbol. Requires the file, the 1-based
line, and the 1-based character of a function/method, plus direction
("incoming" or "outgoing").`

func CallHierarchyTool() tooldef.Tool {
	return tooldef.Tool{
		Definition: llm.ToolDefinition{
			Name:        "lsp_call_hierarchy",
			Description: callHierarchyDescription,
			Readable:    true,
			Params: &llm.FunctionParameters{
				Type: "object",
				Properties: llm.Object{
					"path":      llm.Object{"type": "string", "description": "File containing the function. Example: internal/agent/engine.go"},
					"line":      llm.Object{"type": "integer", "description": "1-based line inside the function. Example: 456"},
					"character": llm.Object{"type": "integer", "description": "1-based column inside the function. Example: 20"},
					"direction": llm.Object{"type": "string", "description": "incoming (who calls it) or outgoing (what it calls). Example: incoming"},
				},
				Required: []string{"path", "line", "character", "direction"},
			},
		},
		DetailFromArgs: func(input json.RawMessage) string {
			var in callHierarchyInput
			_ = json.Unmarshal(input, &in)
			return fmt.Sprintf("call hierarchy %s (%s)", in.Direction, in.Path)
		},
		Run: func(ctx context.Context, input json.RawMessage) (tooldef.Result, error) {
			var in callHierarchyInput
			if err := json.Unmarshal(input, &in); err != nil {
				return tooldef.Result{Content: fmt.Sprintf("invalid arguments: %v", err)}, nil
			}
			if in.Direction != "incoming" && in.Direction != "outgoing" {
				return tooldef.Result{Content: `direction must be "incoming" or "outgoing"`}, nil
			}
			c, err := clientFor(ctx, in.Path)
			if err != nil {
				return tooldef.Result{Content: err.Error()}, nil
			}
			items, err := c.PrepareCallHierarchy(ctx, in.Path, in.Line, in.Character)
			if err != nil {
				return tooldef.Result{Content: fmt.Sprintf("call hierarchy failed: %v", err)}, nil
			}
			if len(items) == 0 {
				return tooldef.Result{Content: "no callable symbol at that position"}, nil
			}
			item := items[0]
			if in.Direction == "incoming" {
				calls, err := c.IncomingCalls(ctx, item)
				if err != nil {
					return tooldef.Result{Content: fmt.Sprintf("incoming calls failed: %v", err)}, nil
				}
				return tooldef.Result{Content: formatIncoming(item, calls)}, nil
			}
			calls, err := c.OutgoingCalls(ctx, item)
			if err != nil {
				return tooldef.Result{Content: fmt.Sprintf("outgoing calls failed: %v", err)}, nil
			}
			return tooldef.Result{Content: formatOutgoing(item, calls)}, nil
		},
	}
}

// ---- configure (agent self-setup) ----

type configureInput struct {
	Name        string   `json:"name"`
	Command     string   `json:"command"`
	Args        []string `json:"args"`
	FileTypes   []string `json:"file_types"`
	RootMarkers []string `json:"root_markers"`
}

const configureDescription = `Register a language server for this session — the self-configure path.

Use when a filetype has no server: lsp_diagnostics on a file of that type
reports no server, you install one (e.g. npm i -g typescript-language-server
via bash), then register it here. The server starts lazily on the first tool
call for a matching filetype. Registration is SESSION-ONLY (in-memory);
running clients for other filetypes are never disturbed. Requires the
server's display name, its command, and the file types (extensions without
dots) it should serve. Root markers (e.g. tsconfig.json, package.json) help
the server find the project root.`

func ConfigureTool() tooldef.Tool {
	return tooldef.Tool{
		Definition: llm.ToolDefinition{
			Name:        "lsp_configure",
			Description: configureDescription,
			// Not readable: registering a server means executing a command,
			// so the gate runs its full flow (Ask in default mode).
			Readable: false,
			Params: &llm.FunctionParameters{
				Type: "object",
				Properties: llm.Object{
					"name":         llm.Object{"type": "string", "description": "Display name for the server. Example: typescript-language-server"},
					"command":      llm.Object{"type": "string", "description": "Executable to spawn (must be on PATH or in ~/go/bin). Example: typescript-language-server"},
					"args":         llm.Object{"type": "array", "items": llm.Object{"type": "string"}, "description": "Command arguments. Example: [--stdio]"},
					"file_types":   llm.Object{"type": "array", "items": llm.Object{"type": "string"}, "description": "File extensions (no dots) this server serves. Example: [ts, tsx]"},
					"root_markers": llm.Object{"type": "array", "items": llm.Object{"type": "string"}, "description": "Files marking the project root, searched upward. Example: [tsconfig.json, package.json]"},
				},
				Required: []string{"name", "command", "file_types"},
			},
		},
		DetailFromArgs: func(input json.RawMessage) string {
			var in configureInput
			_ = json.Unmarshal(input, &in)
			return fmt.Sprintf("register %s for %v", in.Name, in.FileTypes)
		},
		Run: func(ctx context.Context, input json.RawMessage) (tooldef.Result, error) {
			var in configureInput
			if err := json.Unmarshal(input, &in); err != nil {
				return tooldef.Result{Content: fmt.Sprintf("invalid arguments: %v", err)}, nil
			}
			if strings.TrimSpace(in.Name) == "" || strings.TrimSpace(in.Command) == "" || len(in.FileTypes) == 0 {
				return tooldef.Result{Content: "name, command, and file_types are required"}, nil
			}
			mgr := lsp.ManagerFromCtx(ctx)
			if mgr == nil {
				return tooldef.Result{Content: "the LSP manager is not available in this context"}, nil
			}
			mgr.RegisterServer(lsp.ServerConfig{
				Name:        in.Name,
				Command:     in.Command,
				Args:        in.Args,
				FileTypes:   in.FileTypes,
				RootMarkers: in.RootMarkers,
			})
			return tooldef.Result{Content: fmt.Sprintf(
				"registered %q for file types %v (session-only).\n"+
					"It starts lazily on the first lsp tool call for a matching file.\n"+
					"To make it permanent, ask the user or note it in the project docs.",
				in.Name, in.FileTypes)}, nil
		},
	}
}

// ---- formatting ----

func formatLocations(kind, srcPath string, locations []powernapprotocol.Location) string {
	if len(locations) == 0 {
		return fmt.Sprintf("no %s found", kind)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Found %d %s(s):\n\n", len(locations), kind)
	for _, loc := range locations {
		path := uriPath(string(loc.URI))
		line := int(loc.Range.Start.Line) + 1
		fmt.Fprintf(&b, "%s:%d\n", path, line)
		if snippet := readContext(path, int(loc.Range.Start.Line)); snippet != "" {
			b.WriteString(snippet)
			b.WriteString("\n")
		}
	}
	return b.String()
}

func uriPath(uri string) string {
	if p, err := powernapprotocol.DocumentURI(uri).Path(); err == nil {
		return p
	}
	return uri
}

func readContext(path string, zeroBasedLine int) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	lines := strings.Split(string(data), "\n")
	start := zeroBasedLine - 2
	if start < 0 {
		start = 0
	}
	end := zeroBasedLine + 3
	if end > len(lines) {
		end = len(lines)
	}
	var b strings.Builder
	for i := start; i < end; i++ {
		marker := "  "
		if i == zeroBasedLine {
			marker = "> "
		}
		fmt.Fprintf(&b, "%s%4d | %s\n", marker, i+1, lines[i])
	}
	return strings.TrimRight(b.String(), "\n")
}

// formatHover extracts the hover content without depending on the exact
// LSP contents union shape (string | MarkupContent | array).
func formatHover(hover any) string {
	b, err := json.Marshal(hover)
	if err != nil {
		return fmt.Sprintf("%v", hover)
	}
	var m map[string]any
	if json.Unmarshal(b, &m) != nil {
		return string(b)
	}
	contents, ok := m["contents"]
	if !ok {
		return string(b)
	}
	return markupText(contents)
}

func markupText(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case map[string]any:
		if val, ok := t["value"].(string); ok {
			return val
		}
		marshalled, _ := json.Marshal(t)
		return string(marshalled)
	case []any:
		var parts []string
		for _, item := range t {
			parts = append(parts, markupText(item))
		}
		return strings.Join(parts, "\n")
	default:
		marshalled, _ := json.Marshal(v)
		return string(marshalled)
	}
}

func FormatDiagnostics(path string, diags []powernapprotocol.Diagnostic) string {
	if len(diags) == 0 {
		return fmt.Sprintf("no diagnostics for %s — the server reports the file clean (or has not published yet)", path)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%d diagnostic(s) for %s:\n\n", len(diags), path)
	for _, d := range diags {
		severity := "warning"
		switch d.Severity {
		case 1:
			severity = "error"
		case 2:
			severity = "warning"
		case 3:
			severity = "information"
		case 4:
			severity = "hint"
		}
		fmt.Fprintf(&b, "%s at line %d, col %d: %s\n",
			severity, int(d.Range.Start.Line)+1, int(d.Range.Start.Character)+1, d.Message)
	}
	return b.String()
}

// formatRenameProposal renders a WorkspaceEdit as an apply-ready
// proposal: per file, every change as line:col → new name. The edit is
// decoded through its JSON form so the renderer does not depend on the
// exact union shape of the protocol types.
func formatRenameProposal(edit any, newName string) string {
	b, err := json.Marshal(edit)
	if err != nil {
		return fmt.Sprintf("rename proposal could not be rendered: %v", err)
	}
	type textEdit struct {
		Range struct {
			Start struct {
				Line      int `json:"Line"`
				Character int `json:"Character"`
			} `json:"Start"`
		} `json:"Range"`
		NewText string `json:"NewText"`
	}
	var parsed struct {
		Changes map[string][]textEdit `json:"Changes"`
		// documentChanges is a union (LSP 3.16+): entries are either
		// {kind, edit} annotations or {textDocument, edits} direct
		// changes — gopls answers with the latter.
		DocumentChanges []struct {
			Kind string `json:"Kind"`
			Edit *struct {
				Changes map[string][]textEdit `json:"Changes"`
			} `json:"Edit"`
			TextDocument *struct {
				URI string `json:"URI"`
			} `json:"TextDocument"`
			Edits []textEdit `json:"Edits"`
		} `json:"DocumentChanges"`
	}
	if json.Unmarshal(b, &parsed) != nil {
		return "the server proposed no changes"
	}
	changes := parsed.Changes
	if changes == nil {
		changes = map[string][]textEdit{}
	}
	for _, dc := range parsed.DocumentChanges {
		if dc.Edit != nil {
			for uri, edits := range dc.Edit.Changes {
				changes[uri] = append(changes[uri], edits...)
			}
			continue
		}
		if dc.TextDocument != nil && dc.TextDocument.URI != "" {
			changes[dc.TextDocument.URI] = append(changes[dc.TextDocument.URI], dc.Edits...)
		}
	}
	if len(changes) == 0 {
		return "the server proposed no changes"
	}
	var b2 strings.Builder
	total := 0
	for _, chs := range changes {
		total += len(chs)
	}
	fmt.Fprintf(&b2, "Rename proposal: %s → %s (%d change(s) across %d file(s))\n\n",
		"symbol", newName, total, len(changes))
	for uri, chs := range changes {
		path := uriPath(string(uri))
		fmt.Fprintf(&b2, "%s (%d change(s)):\n", path, len(chs))
		for _, ch := range chs {
			fmt.Fprintf(&b2, "  line %d, col %d → %q\n",
				ch.Range.Start.Line+1, ch.Range.Start.Character+1, ch.NewText)
		}
	}
	b2.WriteString("\nApply with edit/multi_edit — this proposal did not write any files.")
	return b2.String()
}

// formatIncoming renders who calls the symbol (one level).
func formatIncoming(item powernapprotocol.CallHierarchyItem, calls []powernapprotocol.CallHierarchyIncomingCall) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Incoming calls for %s (%s):\n\n", item.Name, item.Detail)
	if len(calls) == 0 {
		b.WriteString("  (no callers found — the symbol may be exported and called from elsewhere, or genuinely uncalled)")
		return b.String()
	}
	for _, call := range calls {
		fmt.Fprintf(&b, "  %s (%s) at %s:%d\n",
			call.From.Name, call.From.Detail, uriPath(string(call.From.URI)),
			int(call.From.Range.Start.Line)+1)
		for _, r := range call.FromRanges {
			fmt.Fprintf(&b, "    call site: line %d, col %d\n",
				int(r.Start.Line)+1, int(r.Start.Character)+1)
		}
	}
	return b.String()
}

// formatOutgoing renders what the symbol calls (one level).
func formatOutgoing(item powernapprotocol.CallHierarchyItem, calls []powernapprotocol.CallHierarchyOutgoingCall) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Outgoing calls from %s (%s):\n\n", item.Name, item.Detail)
	if len(calls) == 0 {
		b.WriteString("  (no callees found)")
		return b.String()
	}
	for _, call := range calls {
		fmt.Fprintf(&b, "  → %s (%s) at %s:%d\n",
			call.To.Name, call.To.Detail, uriPath(string(call.To.URI)),
			int(call.To.Range.Start.Line)+1)
	}
	return b.String()
}
