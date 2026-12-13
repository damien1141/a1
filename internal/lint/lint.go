// Package lint is a1's consistency linter, ported in mechanism from
// Turnstone's lint_hypothesis.py: deterministic checks, no model, no
// confabulation.
//
// Two transferable sections:
//
//   - RESIDUE REGEXES: things fixed in prior rounds must never reappear.
//     A named-pattern table over the repo's markdown; every hit is an
//     error with its line number. --check exits non-zero (pre-commit).
//   - ROLE-WINDOW SCANS: a term must not appear in the wrong role's
//     neighborhood — the window around a symbol is scanned for a
//     wrong-role regex (Turnstone's γ/ρ scan, a1-shaped).
//
// The non-portable half (LaTeX delimiter/emphasis parsing, display-only
// symbol detection) is deliberately absent: a1's docs are plain markdown.
package lint

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Residue is one "must never reappear" pattern.
type Residue struct {
	Label string
	RX    *regexp.Regexp
	// Exempt, when set, skips matches whose surrounding context
	// (±40 runes) matches — documented benign references, in the
	// spirit of Turnstone's "known benign flags" (their γ,ρ symbol
	// table row). The exemption is part of the table entry, so the
	// audit trail stays in one place.
	Exempt *regexp.Regexp
}

// DefaultResidues is a1's residue table — every entry is a mistake the
// repo actually fixed, kept so it cannot sneak back:
//
//   - ␐ (U+2410, SYMBOL FOR DATA-LINK ESCAPE) mistaken for the delete
//     character: the correct control picture is ␡ (U+2421, SYMBOL FOR
//     DELETE). The AUDIT-CRUSH body carried the wrong glyph and was
//     corrected 2026-12-13 after a unicode verification.
//   - U+2410 claimed as "SYMBOL FOR DELETE" (same family of mistake).
//   - 0x2400 + c: the byte-overflow formula for control pictures. Adding
//     the rune value to the base can overflow a byte for C0 controls;
//     the correct form is rune(c) + 0x2400 (internal/util/ansi.go).
func DefaultResidues() []Residue {
	return []Residue{
		{
			Label: "␐ (U+2410) mistaken for delete (correct: ␡ U+2421)",
			RX:    regexp.MustCompile(`\x{2410}`),
			// The AUDIT-CRUSH correction note quotes the wrong glyph on
			// purpose ("␡, not ␐") — that reference is the fix, not
			// residue.
			Exempt: regexp.MustCompile(`not .?\x{2410}|\x{2410}.?, not`),
		},
		{
			Label: "U+2410 claimed as SYMBOL FOR DELETE",
			RX:    regexp.MustCompile(`U\+2410[^.\n]{0,40}DELETE`),
		},
		{
			Label: "0x2400 + c byte-overflow formula (correct: rune(c) + 0x2400)",
			RX:    regexp.MustCompile(`0x2400\s*\+\s*c\b`),
		},
	}
}

// RoleScan flags a term appearing in the wrong role's neighborhood.
type RoleScan struct {
	Label string
	Sym   *regexp.Regexp // the term whose neighborhood is scanned
	Wrong *regexp.Regexp // wrong-role regex within the window
	// Window is the scan radius in runes around each occurrence
	// (Turnstone uses -15/+70; a1 defaults to ±70 runes).
	Window int
}

// DefaultRoleScans is a1's role table — real permission-domain role
// boundaries, not lint theater:
//
//   - JEV only tightens (gate flow: "JEV only tightens"). A mention of
//     JEV near loosen/override/weaken describes a role it never holds.
//   - The read-only classifier DETECTS read-only commands; it never
//     authorizes or approves (the gate decides). A classifier mention
//     near authoriz/approve is a wrong-role usage.
func DefaultRoleScans() []RoleScan {
	return []RoleScan{
		{
			Label:  "JEV doing loosening (JEV only tightens)",
			Sym:    regexp.MustCompile(`(?i)\bJEV\b`),
			Wrong:  regexp.MustCompile(`(?i)loosen|weaken|relax|bypass`),
			Window: 70,
		},
		{
			Label:  "classifier authorizing (it detects; the gate decides)",
			Sym:    regexp.MustCompile(`(?i)\bclassifier\b`),
			Wrong:  regexp.MustCompile(`(?i)authoriz|approv`),
			Window: 70,
		},
	}
}

// Violation is one lint finding.
type Violation struct {
	Rule string // residue label or role-scan label
	File string
	Line int
	// Context is the trimmed surrounding text (residue) or the scanned
	// window (role scan).
	Context string
}

// ScanFile applies both sections to one file's content.
func ScanFile(path string, content string, residues []Residue, scans []RoleScan) []Violation {
	var out []Violation
	lineNo := func(idx int) int {
		// byte offset -> 1-based line
		return strings.Count(content[:idx], "\n") + 1
	}
	for _, r := range residues {
		for _, m := range r.RX.FindAllStringIndex(content, -1) {
			ctx := strings.TrimSpace(content[maxI(0, m[0]-40):minI(len(content), m[1]+40)])
			ctx = strings.ReplaceAll(ctx, "\n", " ")
			if r.Exempt != nil && r.Exempt.MatchString(ctx) {
				continue // documented benign reference
			}
			out = append(out, Violation{
				Rule:    "residue: " + r.Label,
				File:    path,
				Line:    lineNo(m[0]),
				Context: ctx,
			})
		}
	}
	for _, s := range scans {
		for _, m := range s.Sym.FindAllStringIndex(content, -1) {
			start := maxI(0, m[0]-s.Window)
			end := minI(len(content), m[1]+s.Window)
			window := strings.ReplaceAll(content[start:end], "\n", " ")
			if s.Wrong.MatchString(window) {
				out = append(out, Violation{
					Rule:    "role: " + s.Label,
					File:    path,
					Line:    lineNo(m[0]),
					Context: strings.TrimSpace(window),
				})
			}
		}
	}
	return out
}

// ScanPaths applies the default tables over the given files (markdown
// only — code-level residue is the compiler's job).
func ScanPaths(paths []string) ([]Violation, error) {
	residues := DefaultResidues()
	scans := DefaultRoleScans()
	var all []Violation
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", p, err)
		}
		all = append(all, ScanFile(p, string(data), residues, scans)...)
	}
	return all, nil
}

// DefaultMarkdownPaths returns the repo's markdown audit surface:
// AUDIT-*.md, CHANGELOG.md, TODO.md, AGENTS.md, docs/*.md — the files
// where prose residue actually lives.
func DefaultMarkdownPaths(root string) []string {
	var paths []string
	add := func(name string) {
		p := filepath.Join(root, name)
		if _, err := os.Stat(p); err == nil {
			paths = append(paths, p)
		}
	}
	entries, err := os.ReadDir(root)
	if err == nil {
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() {
				continue
			}
			if strings.HasPrefix(name, "AUDIT-") && strings.HasSuffix(name, ".md") {
				add(name)
			}
		}
	}
	for _, name := range []string{"CHANGELOG.md", "TODO.md", "AGENTS.md", "README.md"} {
		add(name)
	}
	docsDir := filepath.Join(root, "docs")
	if entries, err := os.ReadDir(docsDir); err == nil {
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".md") {
				paths = append(paths, filepath.Join(docsDir, e.Name()))
			}
		}
	}
	return paths
}

func maxI(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minI(a, b int) int {
	if a < b {
		return a
	}
	return b
}
