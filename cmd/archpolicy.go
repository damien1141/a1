package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	cli "github.com/pulseaiclub/pli"

	"github.com/damien1141/a1/internal/archpolicy"
)

// archpolicy enforces the module boundaries declared in
// architecture-policy.yaml. Shape ported from ZCode's scripts/architecture/
// (check / adopt / context), over the Go import graph.

var (
	archpolicyCommand = cli.Command{
		Name: "archpolicy",
		Desc: "module boundary enforcement (architecture-policy.yaml)",
		Sub: []*cli.Command{
			{
				Name: "check",
				Desc: "fail on boundary breaches not covered by the baseline",
				Flags: []cli.Flag{
					cli.Bool("changed", "", "only scan packages changed since the merge base"),
					cli.String("policy", "", "policy file (default: <repo>/architecture-policy.yaml)", ""),
					cli.String("baseline", "", "baseline file (default: <repo>/architecture-baseline.json)", ""),
				},
				Run: runArchpolicyCheck,
			},
			{
				Name: "adopt",
				Desc: "freeze the current violations into the baseline",
				Flags: []cli.Flag{
					cli.String("note", "", "why these violations are accepted", ""),
					cli.String("policy", "", "policy file", ""),
					cli.String("baseline", "", "baseline file", ""),
				},
				Run: runArchpolicyAdopt,
			},
			{
				Name:    "context",
				ArgsUse: "<path>",
				Desc:    "which module owns a path, and what may depend on it",
				Run:     runArchpolicyContext,
			},
		},
	}
)

func archpolicyRoot(flags cli.Flags) (string, string, string, error) {
	root, err := findRepoRoot()
	if err != nil {
		return "", "", "", err
	}
	policyPath := flags.String("policy")
	if policyPath == "" {
		policyPath = filepath.Join(root, "architecture-policy.yaml")
	}
	baselinePath := flags.String("baseline")
	if baselinePath == "" {
		baselinePath = filepath.Join(root, "architecture-baseline.json")
	}
	return root, policyPath, baselinePath, nil
}

func findRepoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("archpolicy: no go.mod found walking up from %s", dir)
		}
		dir = parent
	}
}

func runArchpolicyCheck(args []string, flags cli.Flags) error {
	root, policyPath, baselinePath, err := archpolicyRoot(flags)
	if err != nil {
		return err
	}
	policy, err := archpolicy.LoadPolicy(policyPath)
	if err != nil {
		return err
	}
	ctx := context.Background()
	graph, err := archpolicy.BuildGraph(ctx, root)
	if err != nil {
		return err
	}

	var changed map[string]bool
	if flags.Bool("changed") {
		changed, err = changedPackages(root)
		if err != nil {
			return err
		}
		fmt.Printf("changed-package mode: %d packages\n", len(changed))
	}

	violations := archpolicy.FindViolations(graph, policy, changed)
	baseline, err := archpolicy.LoadBaseline(baselinePath)
	if err != nil {
		return err
	}
	fresh := baseline.NewViolations(violations)

	fmt.Printf("archpolicy: %d module(s), %d package(s), %d violation(s) found, %d covered by baseline, %d new\n",
		len(policy.Modules), len(graph), len(violations), len(violations)-len(fresh), len(fresh))
	if len(fresh) == 0 {
		fmt.Println("archpolicy: OK — no new boundary breaches")
		return nil
	}
	fmt.Fprintf(os.Stderr, "archpolicy: %d new boundary breach(es):\n", len(fresh))
	for _, v := range fresh {
		fmt.Fprintf(os.Stderr, "  - %s\n", v.String())
	}
	fmt.Fprintln(os.Stderr, "fix the code, or freeze accepted debt: a1 archpolicy adopt --note \"...\"")
	return fmt.Errorf("archpolicy: %d new violation(s)", len(fresh))
}

func runArchpolicyAdopt(args []string, flags cli.Flags) error {
	root, policyPath, baselinePath, err := archpolicyRoot(flags)
	if err != nil {
		return err
	}
	policy, err := archpolicy.LoadPolicy(policyPath)
	if err != nil {
		return err
	}
	graph, err := archpolicy.BuildGraph(context.Background(), root)
	if err != nil {
		return err
	}
	violations := archpolicy.FindViolations(graph, policy, nil)
	note := flags.String("note")
	if note == "" {
		note = "adopted without a note — add why these breaches are accepted"
	}
	if err := archpolicy.SaveBaseline(baselinePath, violations, note); err != nil {
		return err
	}
	fmt.Printf("archpolicy: baseline written to %s (%d violation(s) frozen)\n", baselinePath, len(violations))
	for _, v := range violations {
		fmt.Printf("  - %s\n", v.String())
	}
	return nil
}

func runArchpolicyContext(args []string, flags cli.Flags) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: a1 archpolicy context <path>")
	}
	root, policyPath, _, err := archpolicyRoot(cli.Flags{})
	if err != nil {
		return err
	}
	policy, err := archpolicy.LoadPolicy(policyPath)
	if err != nil {
		return err
	}
	target := args[0]
	if !filepath.IsAbs(target) {
		abs, err := filepath.Abs(target)
		if err != nil {
			return err
		}
		target = abs
	}
	rel, err := filepath.Rel(root, target)
	if err != nil || strings.HasPrefix(rel, "..") {
		return fmt.Errorf("archpolicy: %s is outside the repo (%s)", target, root)
	}
	if info, err := os.Stat(target); err == nil && !info.IsDir() {
		rel = filepath.Dir(rel)
	}
	importPath := archpolicy.ModulePrefix + filepath.ToSlash(rel)

	mod, ok := policy.ModuleOf(importPath)
	if !ok {
		fmt.Printf("%s\n  unmanaged — not under any declared module root\n  (add a module to architecture-policy.yaml to enforce boundaries here)\n", importPath)
		return nil
	}
	fmt.Printf("%s\n  module:   %s\n  roots:    %s\n  requires: %s\n",
		importPath, mod.ID, strings.Join(mod.Roots, ", "), orNone(mod.Requires))

	// Inbound: which modules import this one, with sample packages.
	graph, err := archpolicy.BuildGraph(context.Background(), root)
	if err != nil {
		return err
	}
	inbound := map[string][]string{}
	for pkg, imports := range graph {
		pm, ok := policy.ModuleOf(pkg)
		if !ok {
			continue
		}
		for _, imp := range imports {
			if !strings.HasPrefix(imp, archpolicy.ModulePrefix) {
				continue
			}
			im, ok := policy.ModuleOf(imp)
			if !ok || im.ID != mod.ID {
				continue // only edges that actually point INTO the target module
			}
			if pm.ID != mod.ID {
				inbound[pm.ID] = append(inbound[pm.ID], pkg+" -> "+imp)
			}
		}
	}
	if len(inbound) == 0 {
		fmt.Println("  inbound:  nothing (nobody imports this module)")
		return nil
	}
	fmt.Println("  inbound:")
	ids := make([]string, 0, len(inbound))
	for id := range inbound {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		samples := inbound[id]
		if len(samples) > 3 {
			samples = samples[:3]
		}
		fmt.Printf("    %s: %s\n", id, strings.Join(samples, "; "))
	}
	return nil
}

func orNone(s []string) string {
	if len(s) == 0 {
		return "(none)"
	}
	return strings.Join(s, ", ")
}

// changedPackages maps files changed since the merge base with main (plus the
// working tree) to their package import paths.
func changedPackages(root string) (map[string]bool, error) {
	changed := map[string]bool{}
	addFile := func(name string) {
		name = strings.TrimSpace(name)
		if name == "" {
			return
		}
		dir := filepath.ToSlash(filepath.Dir(name))
		if dir == "." {
			return
		}
		changed[archpolicy.ModulePrefix+dir] = true
	}
	git := func(args ...string) ([]string, error) {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		out, err := cmd.Output()
		if err != nil {
			return nil, nil // best effort: an unavailable base means "nothing known"
		}
		var lines []string
		for _, l := range strings.Split(string(out), "\n") {
			if strings.TrimSpace(l) != "" {
				lines = append(lines, l)
			}
		}
		return lines, nil
	}
	if base, err := git("merge-base", "HEAD", "main"); err == nil && len(base) > 0 {
		files, _ := git("diff", "--name-only", strings.TrimSpace(base[0]), "HEAD")
		for _, f := range files {
			addFile(f)
		}
	}
	status, _ := git("status", "--porcelain")
	for _, l := range status {
		// porcelain: "XY path" — the path is everything after the 3rd char.
		if len(l) > 3 {
			addFile(l[3:])
		}
	}
	return changed, nil
}
