package archpolicy

import (
	"fmt"
	"sort"
	"strings"
)

// Violation is one boundary breach, aggregated at module level.
type Violation struct {
	// Kind is "requires" or "cycle".
	Kind string `json:"kind"`
	// FromModule is the module whose packages made the dependency (cycle:
	// the first module in the reported rotation).
	FromModule string `json:"from"`
	// ToModule is the module depended upon (cycle: the second).
	ToModule string `json:"to"`
	// Packages are sample package pairs involved (capped, for the report).
	Packages []string `json:"packages,omitempty"`
	// Fingerprint is the stable identity the baseline gates on: kind and
	// module pair (cycles: the canonical rotation). It deliberately excludes
	// package-level detail and line numbers so unrelated edits under the same
	// module pair don't churn the baseline.
	Fingerprint string `json:"fingerprint"`
}

// String renders a violation for the report.
func (v Violation) String() string {
	if v.Kind == "cycle" {
		return fmt.Sprintf("cycle: %s <-> %s (%s)", v.FromModule, v.ToModule, strings.Join(v.Packages, "; "))
	}
	return fmt.Sprintf("%s depends on %s (not in requires) — %s", v.FromModule, v.ToModule, strings.Join(v.Packages, "; "))
}

// edgeKey is a module-level dependency edge.
type edgeKey struct{ from, to string }

// FindViolations walks the import graph and reports boundary breaches.
//
// changedPkgs, when non-nil, restricts the requires scan to edges whose
// importing package is in the set (the --changed mode: only new breaches in
// touched packages fail the gate). Cycle detection always runs over the full
// graph — a cycle is a graph property, not a diff property.
func FindViolations(g ImportGraph, p *Policy, changedPkgs map[string]bool) []Violation {
	// Module-level edges: (from, to) -> sample package pairs. edgeSet holds
	// every edge regardless of --changed (cycles are graph properties, not
	// diff properties); edges is the requires-scan view, filtered by --changed.
	edges := map[edgeKey][]string{}
	edgeSet := map[edgeKey]bool{}
	for pkg, imports := range g {
		inChanged := changedPkgs == nil || changedPkgs[pkg]
		fm, ok := p.ModuleOf(pkg)
		if !ok {
			continue
		}
		for _, imp := range imports {
			if !strings.HasPrefix(imp, ModulePrefix) {
				continue
			}
			tm, ok := p.ModuleOf(imp)
			if !ok || tm.ID == fm.ID {
				continue
			}
			k := edgeKey{fm.ID, tm.ID}
			edgeSet[k] = true
			if inChanged {
				edges[k] = append(edges[k], pkg+" -> "+imp)
			}
		}
	}

	var vs []Violation
	for k, pkgs := range edges {
		fm, ok := p.ModuleByID(k.from)
		if !ok {
			continue
		}
		allowed := false
		for _, r := range fm.Requires {
			if r == k.to {
				allowed = true
				break
			}
		}
		if allowed {
			continue
		}
		vs = append(vs, Violation{
			Kind:        "requires",
			FromModule:  k.from,
			ToModule:    k.to,
			Packages:    capSamples(pkgs, 5),
			Fingerprint: fmt.Sprintf("requires|%s|%s", k.from, k.to),
		})
	}

	// Cycles run over the FULL edge set (independent of --changed): a cycle
	// introduced in one package still involves every module in it.
	for _, cyc := range findModuleCycles(edgeSet) {
		vs = append(vs, Violation{
			Kind:        "cycle",
			FromModule:  cyc[0],
			ToModule:    cyc[1],
			Packages:    nil,
			Fingerprint: "cycle|" + strings.Join(cyc, "<-") + "<-" + cyc[0],
		})
	}

	sort.Slice(vs, func(i, j int) bool { return vs[i].Fingerprint < vs[j].Fingerprint })
	return vs
}

// findModuleCycles returns every elementary cycle in the module graph, each
// reported once in canonical rotation (starting at the lexicographically
// smallest module). Self-edges (A->A) are not cycles — they are intra-module
// dependencies and were already excluded when edges were built.
func findModuleCycles(edges map[edgeKey]bool) [][]string {
	// adjacency
	adj := map[string][]string{}
	nodes := map[string]bool{}
	for k := range edges {
		adj[k.from] = append(adj[k.from], k.to)
		nodes[k.from] = true
		nodes[k.to] = true
	}
	var cycles [][]string
	seen := map[string]bool{} // canonical fingerprint -> already reported
	var path []string
	onPath := map[string]bool{}

	var dfs func(node string)
	dfs = func(node string) {
		path = append(path, node)
		onPath[node] = true
		// sort neighbors for deterministic traversal
		nbrs := append([]string(nil), adj[node]...)
		sort.Strings(nbrs)
		for _, n := range nbrs {
			if idx := indexOf(path, n); idx >= 0 {
				// cycle: path[idx:] is the cycle, rotate to canonical
				cyc := append([]string(nil), path[idx:]...)
				canon := canonicalRotation(cyc)
				fp := strings.Join(canon, "<-")
				if !seen[fp] {
					seen[fp] = true
					cycles = append(cycles, canon)
				}
				continue
			}
			dfs(n)
		}
		onPath[node] = false
		path = path[:len(path)-1]
	}
	for _, n := range sortedKeys(nodes) {
		dfs(n)
	}
	return cycles
}

func canonicalRotation(cyc []string) []string {
	minIdx := 0
	for i := range cyc {
		if cyc[i] < cyc[minIdx] {
			minIdx = i
		}
	}
	out := make([]string, 0, len(cyc))
	for i := range cyc {
		out = append(out, cyc[(minIdx+i)%len(cyc)])
	}
	return out
}

func indexOf(s []string, v string) int {
	for i, x := range s {
		if x == v {
			return i
		}
	}
	return -1
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func capSamples(s []string, n int) []string {
	if len(s) <= n {
		return s
	}
	out := append([]string(nil), s[:n]...)
	out = append(out, fmt.Sprintf("… and %d more", len(s)-n))
	return out
}
