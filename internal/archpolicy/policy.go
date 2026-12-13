// Package archpolicy enforces module boundaries declared in
// architecture-policy.yaml: which packages may depend on which, plus a
// baseline that freezes existing debt so the gate only fails on NEW
// violations.
//
// Ported in shape from ZCode's scripts/architecture/ (policy.mjs +
// resolver.mjs + violations.mjs + the baseline system + --changed). The a1
// version works over the Go import graph via `go list` and enforces two
// violation kinds:
//
//   - requires: a package in module A imports a package in module B, and B
//     is not in A's requires list.
//   - cycle:    two modules depend on each other (directly or transitively).
//
// Packages outside every declared module root are unmanaged: they are not
// checked (ZCode's unmanaged-new-file detection needs file-level tracking and
// is a follow-up). The policy file lives at the repo root; the baseline
// (default architecture-baseline.json) is a list of stable fingerprints.
package archpolicy

import (
	"fmt"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

// Module is one declared boundary: a set of import-path roots and the list
// of other module IDs its packages may depend on.
type Module struct {
	ID       string   `yaml:"id"`
	Roots    []string `yaml:"roots"`    // import-path prefixes; a bare root matches the package and its subtree
	Requires []string `yaml:"requires"` // module IDs this module may depend on
}

// Policy is the whole module map.
type Policy struct {
	Modules []Module `yaml:"modules"`
}

// LoadPolicy reads and validates a policy file. IDs must be unique, and
// every requires entry must name a declared module — a typo'd boundary is a
// policy bug, not a silent no-op.
func LoadPolicy(path string) (*Policy, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("archpolicy: read policy: %w", err)
	}
	var p Policy
	if err := yaml.Unmarshal(data, &p); err != nil {
		return nil, fmt.Errorf("archpolicy: parse policy: %w", err)
	}
	seen := map[string]bool{}
	for _, m := range p.Modules {
		if m.ID == "" {
			return nil, fmt.Errorf("archpolicy: module with empty id")
		}
		if seen[m.ID] {
			return nil, fmt.Errorf("archpolicy: duplicate module id %q", m.ID)
		}
		seen[m.ID] = true
		if len(m.Roots) == 0 {
			return nil, fmt.Errorf("archpolicy: module %q has no roots", m.ID)
		}
		// Normalize repo-relative roots to full import paths so the policy
		// file can stay readable ("internal/agent") while attribution works
		// against go list output ("github.com/damien1141/a1/internal/agent").
		for i, r := range m.Roots {
			m.Roots[i] = normalizeRoot(r)
		}
	}
	for _, m := range p.Modules {
		for _, r := range m.Requires {
			if !seen[r] {
				return nil, fmt.Errorf("archpolicy: module %q requires undeclared module %q", m.ID, r)
			}
		}
	}
	return &p, nil
}

// ModuleByID looks a module up by id.
func (p *Policy) ModuleByID(id string) (Module, bool) {
	for _, m := range p.Modules {
		if m.ID == id {
			return m, true
		}
	}
	return Module{}, false
}

// normalizeRoot turns a repo-relative root ("internal/agent") into the full
// import path ("github.com/damien1141/a1/internal/agent"). A root whose
// first segment contains a dot is already a full path (github.com/...) and
// is kept as-is.
func normalizeRoot(r string) string {
	r = strings.TrimSuffix(r, "/...")
	if r == "" {
		return r
	}
	first, _, _ := strings.Cut(r, "/")
	if strings.Contains(first, ".") {
		return r // already a full import path
	}
	return ModulePrefix + r
}

// ModuleOf attributes an import path to a module: the longest matching root
// wins. Roots are import-path prefixes; a trailing "/..." is accepted and
// trimmed (a bare root already matches the subtree, since Go import paths
// are hierarchical: internal/util matches internal/util/x too).
func (p *Policy) ModuleOf(importPath string) (Module, bool) {
	best := Module{}
	bestLen := -1
	for _, m := range p.Modules {
		for _, r := range m.Roots {
			r = strings.TrimSuffix(r, "/...")
			if importPath == r || strings.HasPrefix(importPath, r+"/") {
				if len(r) > bestLen {
					best, bestLen = m, len(r)
				}
				break
			}
		}
	}
	return best, bestLen >= 0
}
