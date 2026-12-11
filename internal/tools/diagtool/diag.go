// Package diagtool type-checks the workspace and reports what is broken.
//
// Every other tool in the harness reads code as TEXT. This one asks the
// compiler. That distinction is the point: a model that edits a signature and
// misses a call site would otherwise learn about it several turns later, from a
// failing test, if at all. A type-check surfaces it in the same round trip.
//
// v1 shells out to `go vet` / `go build` rather than speaking LSP to gopls:
// both ship with Go, so there is no extra binary to install or version-match,
// and the output is already file:line shaped. An LSP backend can replace the
// command layer later without changing the tool's contract.
package diagtool

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/damien1141/a1/internal/llm"
	"github.com/damien1141/a1/internal/tools/tooldef"
)

const (
	// diagDefaultLimit caps reported problems. A workspace with a broken
	// dependency graph can produce hundreds of cascading errors, and past a
	// couple of dozen the model is reading noise rather than a next step.
	diagDefaultLimit = 40

	// diagTimeout bounds the check. `go build` on a cold cache can be slow, but
	// a tool that hangs is worse than one that reports "still compiling".
	diagTimeoutSeconds = 120
)

var diagDescription = `Check the workspace or look up a symbol.

Modes (path defaults to ./...):
- vet (default): go vet — compile errors plus suspicious constructs
- build: go build — compile errors only, faster on a large tree
- definition: where is ` + "`symbol`" + ` declared? (Go source scan — returns
  file:line for every match.)
- hover: declaration signature plus its doc comment. (Go.)

Run vet/build after editing, before claiming a change works; empty means it
type-checks.`

// DiagnosticsTool returns the type-check tool definition + handler.
func DiagnosticsTool() tooldef.Tool {
	return tooldef.Tool{
		Definition: llm.ToolDefinition{
			Name:        "diagnostics",
			Description: diagDescription,
			Params: &llm.FunctionParameters{
				Type: "object",
				Properties: llm.Object{
					"path": llm.Object{
						"type":        "string",
						"description": "Package path to check. Example: ./internal/tools (default: ./...)",
					},
					"mode": llm.Object{
						"type":        "string",
						"description": "vet (default), build, definition, or hover.",
					},
					"symbol": llm.Object{
						"type":        "string",
						"description": "Declared Go name to find (required for definition/hover). Example: Store.Forget is not needed — just Forget.",
					},
					"limit": llm.Object{
						"type": "integer",
						"description": fmt.Sprintf(
							"Maximum problems to report. Example: 20 (default: %d)",
							diagDefaultLimit,
						),
					},
				},
				Required: []string{},
			},
			Readable: true,
		},
		DetailFromArgs: func(input json.RawMessage) string {
			var in diagInput
			_ = json.Unmarshal(input, &in)
			p := strings.TrimSpace(in.Path)
			if p == "" {
				p = "./..."
			}
			return fmt.Sprintf("diagnostics %s", p)
		},
		Run: runDiagnostics,
	}
}

type diagInput struct {
	Path   string `json:"path,omitempty"`
	Mode   string `json:"mode,omitempty"`
	Symbol string `json:"symbol,omitempty"`
	Limit  int    `json:"limit,omitempty"`
}

// problem is one parsed diagnostic.
type problem struct {
	File    string `json:"file"`
	Line    int    `json:"line,omitempty"`
	Column  int    `json:"column,omitempty"`
	Message string `json:"message"`
}

func runDiagnostics(ctx context.Context, input json.RawMessage) (tooldef.Result, error) {
	var in diagInput
	if err := json.Unmarshal(input, &in); err != nil {
		return tooldef.Result{}, fmt.Errorf("failed to parse diagnostics arguments: %w", err)
	}

	pkg := strings.TrimSpace(in.Path)
	if pkg == "" {
		pkg = "./..."
	}
	limit := in.Limit
	if limit <= 0 {
		limit = diagDefaultLimit
	}
	mode := strings.ToLower(strings.TrimSpace(in.Mode))
	switch mode {
	case "build", "definition", "hover":
		// accepted as-is
	default:
		mode = "vet"
	}

	// A missing go.mod means this is not a Go workspace; say so plainly rather
	// than surfacing `go: cannot find main module` as if the code were broken.
	root, err := tooldef.Cwd(ctx)
	if err != nil {
		return tooldef.Result{}, err
	}
	if root != "" && !hasGoMod(root) {
		return tooldef.Result{
			Content: fmt.Sprintf("diagnostics: no go.mod under %s — nothing to type-check. "+
				"This tool only understands Go modules; other languages need their own checker.", root),
			Detail: "diagnostics: not a Go module",
			Output: "no go.mod",
		}, nil
	}

	// Symbol modes read declarations, not diagnostics, so they bypass the compiler
	// entirely — which is why they are not called "definition" of a RESOLVED
	// reference. See symbol.go for what they do and do not promise.
	if mode == "definition" || mode == "hover" {
		return runSymbolMode(root, pkg, mode, strings.TrimSpace(in.Symbol), limit)
	}

	output, err := runGoCheck(ctx, root, pkg, mode)
	if err != nil && strings.TrimSpace(output) == "" {
		return tooldef.Result{}, err
	}

	problems := parseProblems(output, limit)
	if len(problems) == 0 {
		body := fmt.Sprintf("diagnostics (%s) %s: clean — no compile errors, no vet findings.", mode, pkg)
		return tooldef.Result{Content: body, Detail: "diagnostics clean", Output: body}, nil
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "diagnostics (%s) %s — %d problem(s)\n\n", mode, pkg, len(problems))
	for _, p := range problems {
		if p.Line > 0 {
			fmt.Fprintf(&sb, "  %s:%d:%d  %s\n", p.File, p.Line, p.Column, p.Message)
		} else {
			fmt.Fprintf(&sb, "  %s  %s\n", p.File, p.Message)
		}
	}
	if len(problems) >= limit {
		fmt.Fprintf(&sb, "\n(stopped at %d — fix these first; the rest are often cascades of the same cause)\n", limit)
	}
	body := sb.String()
	return tooldef.Result{
		Content: body,
		Detail:  fmt.Sprintf("diagnostics: %d problem(s)", len(problems)),
		Output:  body,
	}, nil
}

// hasGoMod reports whether root (or a parent) declares a Go module.
func hasGoMod(root string) bool {
	dir := root
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return false
		}
		dir = parent
	}
}

// runGoCheck executes go vet or go build in root, returning combined output.
func runGoCheck(ctx context.Context, root, pkg, mode string) (string, error) {
	args := []string{"vet"}
	if mode == "build" {
		args = []string{"build"}
	}
	args = append(args, pkg)

	cctx, cancel := context.WithTimeout(ctx, diagTimeoutSeconds*1e9)
	defer cancel()

	cmd := exec.CommandContext(cctx, "go", args...)
	if root != "" {
		cmd.Dir = root
	}
	// vet and build both write diagnostics to stderr; combined output keeps the
	// ordering readable when both are present.
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// parseProblems turns `go vet` / `go build` output into structured problems.
//
// The formats differ and both are worth handling:
//
//	./x.go:12:5: undefined: Foo            (position-prefixed)
//	# example.com/pkg                        (package header — dropped)
//	vet: ./x.go:12:5: something            (vet prefixes the tool name)
func parseProblems(output string, limit int) []problem {
	var out []problem
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "vet: ")
		p, ok := parsePositionedLine(line)
		if !ok {
			continue
		}
		out = append(out, p)
		if len(out) >= limit {
			break
		}
	}
	return out
}

// parsePositionedLine reads one "file:line:col: message" line. Position fields are
// optional — some tools emit file:line only, and a package-level error has none.
func parsePositionedLine(line string) (problem, bool) {
	// Strip the tool prefix here as well as in parseProblems, so this parser is
	// correct standing alone rather than only when called through the chain.
	line = strings.TrimPrefix(strings.TrimSpace(line), "vet: ")

	// Split from the left, taking at most three numeric-ish fields before the
	// message, so a colon inside the message text is not mistaken for position.
	parts := strings.SplitN(line, ":", 4)
	if len(parts) < 2 {
		return problem{}, false
	}
	file := strings.TrimSpace(parts[0])
	if file == "" || strings.Contains(file, " ") {
		return problem{}, false
	}

	p := problem{File: file}
	rest := parts[1:]
	// Consume a leading line number, then optionally a column.
	if len(rest) > 0 {
		var n int
		if _, err := fmt.Sscanf(strings.TrimSpace(rest[0]), "%d", &n); err == nil {
			p.Line = n
			rest = rest[1:]
		}
	}
	if p.Line > 0 && len(rest) > 0 {
		var n int
		if _, err := fmt.Sscanf(strings.TrimSpace(rest[0]), "%d", &n); err == nil {
			p.Column = n
			rest = rest[1:]
		}
	}
	if len(rest) == 0 {
		return problem{}, false
	}
	p.Message = strings.TrimSpace(strings.Join(rest, ":"))
	if p.Message == "" {
		return problem{}, false
	}
	return p, true
}