package diagtool

import (
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/damien1141/a1/internal/tools/tooldef"
)

// Symbol lookup: "where is this declared, and what is its signature?"
//
// This is the part of the LSP story that does not need a language server. A
// definition is a declaration in an AST; a hover is that declaration's signature
// plus its doc comment. Both are answerable with go/parser from the stdlib, which
// means no versioned binary to install and keep in step with the Go toolchain.
//
// What it deliberately does NOT do: resolve imports. A bare name is matched
// against every declaration in the searched tree, so `Forget` finds
// (*Store).Forget without knowing which package the caller imported. That is the
// right trade for a coding agent — the model asks "where is Forget defined", not
// "resolve line 12 column 8 against a type-checked program" — and the tool says so
// in its output rather than implying precision it does not have.

// symHit is one declaration found by a symbol lookup.
type symHit struct {
	Kind string // func, method, type, var, const
	Recv string // receiver for methods, e.g. "*Store"
	File string
	Line int
	Sig  string // the declaration's source signature line(s)
	Doc  string // leading doc comment, trimmed
}

// skipDirs are never descended into: they hold generated, vendored or fixture code
// whose declarations would bury the answer.
var skipDirs = map[string]bool{
	"vendor": true, "testdata": true, ".git": true, "node_modules": true,
	".venv": true, "venv": true, "__pycache__": true, "dist": true, "build": true,
}

// findSymbols locates declarations named name under root.
//
// recursive walks the tree; otherwise only root's own .go files are read.
func findSymbols(root, name string, recursive bool) ([]symHit, error) {
	var hits []symHit
	add := func(h symHit) { hits = append(hits, h) }

	walkFile := func(path string) {
		src, err := os.ReadFile(path)
		if err != nil {
			return
		}
		fset := token.NewFileSet()
		af, err := parser.ParseFile(fset, path, src, parser.ParseComments)
		if err != nil {
			// A file that does not parse cannot hold a usable declaration; skip it
			// rather than failing the whole lookup on an unrelated broken file.
			return
		}
		for _, d := range af.Decls {
			switch n := d.(type) {
			case *ast.FuncDecl:
				if n.Name.Name != name {
					continue
				}
				kind := "func"
				recv := ""
				if n.Recv != nil && len(n.Recv.List) > 0 {
					kind = "method"
					recv = recvString(n.Recv.List[0].Type)
				}
				add(symHit{
					Kind: kind, Recv: recv,
					File: relPath(root, path), Line: fset.Position(n.Pos()).Line,
					Sig: declSource(fset, n.Pos(), n, src), Doc: docText(n.Doc),
				})
			case *ast.GenDecl:
				for _, s := range n.Specs {
					switch sp := s.(type) {
					case *ast.TypeSpec:
						if sp.Name.Name != name {
							continue
						}
						add(symHit{
							Kind: "type", File: relPath(root, path),
							Line: fset.Position(sp.Pos()).Line,
							Sig:  declSource(fset, sp.Pos(), sp, src), Doc: docText(firstDoc(n.Doc, sp.Doc, sp.Comment)),
						})
					case *ast.ValueSpec:
						for _, id := range sp.Names {
							if id.Name != name {
								continue
							}
							kind := "var"
							if n.Tok == token.CONST {
								kind = "const"
							}
							add(symHit{
								Kind: kind, File: relPath(root, path),
								Line: fset.Position(id.Pos()).Line,
								Sig:  declSource(fset, sp.Pos(), sp, src), Doc: docText(firstDoc(n.Doc, sp.Doc, sp.Comment)),
							})
						}
					}
				}
			}
		}
	}

	if !recursive {
		entries, err := os.ReadDir(root)
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") {
				continue
			}
			walkFile(filepath.Join(root, e.Name()))
		}
	} else {
		_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				if path != root && skipDirs[d.Name()] {
					return filepath.SkipDir
				}
				return nil
			}
			if strings.HasSuffix(path, ".go") {
				walkFile(path)
			}
			return nil
		})
	}

	// Stable order: by file, then line, so a repeated lookup prints the same way.
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].File != hits[j].File {
			return hits[i].File < hits[j].File
		}
		return hits[i].Line < hits[j].Line
	})
	return hits, nil
}

// recvString renders a receiver type expression: *Store, Store, etc.
func recvString(e ast.Expr) string {
	switch t := e.(type) {
	case *ast.StarExpr:
		return "*" + recvString(t.X)
	case *ast.Ident:
		return t.Name
	case *ast.IndexExpr:
		return recvString(t.X)
	case *ast.IndexListExpr:
		return recvString(t.X)
	}
	return "?"
}

// declSource returns the declaration's own source text, bounded to its signature
// for a func (the body is not useful in a hover) and to the spec otherwise.
func declSource(fset *token.FileSet, pos token.Pos, node ast.Node, src []byte) string {
	start := fset.Position(pos).Offset
	endPos := node.End()
	if fd, ok := node.(*ast.FuncDecl); ok && fd.Body != nil {
		endPos = fd.Body.Lbrace // stop before the body
	}
	end := fset.Position(endPos).Offset
	if start < 0 || end > len(src) || start >= end {
		return ""
	}
	s := string(src[start:end])
	// Collapse internal newlines so a multi-line signature stays one readable line.
	s = strings.Join(strings.Fields(s), " ")
	return strings.TrimSuffix(strings.TrimSpace(s), "{")
}

// docText renders a comment group as plain text without the // markers.
func docText(cg *ast.CommentGroup) string {
	if cg == nil {
		return ""
	}
	lines := make([]string, 0, len(cg.List))
	for _, c := range cg.List {
		t := strings.TrimPrefix(c.Text, "//")
		t = strings.TrimPrefix(t, "/*")
		t = strings.TrimSuffix(t, "*/")
		lines = append(lines, strings.TrimSpace(t))
	}
	return strings.TrimSpace(strings.Join(lines, " "))
}

// firstDoc returns the first non-nil comment group.
func firstDoc(groups ...*ast.CommentGroup) *ast.CommentGroup {
	for _, g := range groups {
		if g != nil {
			return g
		}
	}
	return nil
}

// relPath makes a hit's file cwd-relative for display.
func relPath(root, path string) string {
	if r, err := filepath.Rel(root, path); err == nil && !strings.HasPrefix(r, "..") {
		return r
	}
	return path
}

// runSymbolMode renders a definition or hover lookup.
func runSymbolMode(root, pkg, mode, name string, limit int) (tooldef.Result, error) {
	if name == "" {
		return tooldef.Result{}, fmt.Errorf(
			"diagnostics %s requires `symbol` — the declared name to look up (e.g. Forget)", mode,
		)
	}

	dir := root
	recursive := true
	if pkg != "" && pkg != "./..." {
		// A concrete package path narrows the search; ./... means the whole tree.
		abs, err := tooldef.ResolveToCwd(tooldef.WithCwd(context.Background(), root), pkg)
		if err != nil {
			return tooldef.Result{}, err
		}
		dir = abs
		recursive = false
	}

	hits, err := findSymbols(dir, name, recursive)
	if err != nil {
		return tooldef.Result{}, fmt.Errorf("diagnostics %s: %w", mode, err)
	}
	if len(hits) == 0 {
		body := fmt.Sprintf("diagnostics %s: no declaration named %q under %s.\n"+
			"This matches DECLARED NAMES only — it does not resolve imports, so a method "+
			"reached through an interface or an embedded type will not appear here.",
			mode, name, pkg)
		return tooldef.Result{Content: body, Detail: "diagnostics: no symbol", Output: body}, nil
	}

	var sb strings.Builder
	if mode == "definition" {
		fmt.Fprintf(&sb, "%d declaration(s) named %q:\n\n", len(hits), name)
		for i, h := range hits {
			if i >= limit {
				fmt.Fprintf(&sb, "  … %d more (raise `limit`)\n", len(hits)-limit)
				break
			}
			label := h.Kind
			if h.Recv != "" {
				label = h.Kind + " on " + h.Recv
			}
			fmt.Fprintf(&sb, "  %s  %s:%d\n", label, h.File, h.Line)
		}
	} else {
		// hover: the first hit's signature + doc. More than one is a name collision
		// worth showing, because they are different symbols.
		h := hits[0]
		fmt.Fprintf(&sb, "%s\n  %s:%d\n", h.Sig, h.File, h.Line)
		if h.Doc != "" {
			fmt.Fprintf(&sb, "\n%s\n", h.Doc)
		}
		if len(hits) > 1 {
			fmt.Fprintf(&sb, "\n(%d other declaration(s) share this name: ", len(hits)-1)
			for i, o := range hits[1:] {
				if i > 0 {
					sb.WriteString(", ")
				}
				fmt.Fprintf(&sb, "%s:%d", o.File, o.Line)
			}
			sb.WriteString(")\n")
		}
	}

	body := sb.String()
	detail := fmt.Sprintf("diagnostics %s: %s", mode, name)
	return tooldef.Result{Content: body, Detail: detail, Output: body}, nil
}
