package agent

import (
	"os"
	"path/filepath"
	"strings"
)

// checkAdviceForPaths renders the "run the relevant checks" advice for the
// verify nudge, chosen from the ecosystems the workspace and the changed
// paths actually declare. The nudge used to name Go's toolchain
// unconditionally — wrong advice for a Python or TS project, and ignored
// advice trains the model to skip the nudge entirely.
//
// Detection is marker-file based and deliberately shallow: one marker per
// ecosystem, no lockfile analysis, no version parsing. A monorepo whose
// sub-project declares its own ecosystem still gets that ecosystem's advice
// (the walk descends from the changed path's directory), but a sub-project
// with no manifest at all falls back to the root's advice — reading every
// nested Makefile/justfile is the model's job, not the gate's.
func checkAdviceForPaths(root string, paths []string) string {
	root = strings.TrimSpace(root)
	dirs := probeDirs(root, paths)

	var hasGo, hasJS, hasRust, hasPython bool
	for _, d := range dirs {
		if hasFile(filepath.Join(d, "go.mod")) {
			hasGo = true
		}
		if hasFile(filepath.Join(d, "package.json")) {
			hasJS = true
		}
		if hasFile(filepath.Join(d, "Cargo.toml")) {
			hasRust = true
		}
		if hasAnyFile(d, "pyproject.toml", "requirements.txt", "setup.py", "setup.cfg") {
			hasPython = true
		}
	}

	var advices []string
	if hasGo {
		advices = append(advices, "go build ./..., go vet ./..., go test ./...")
	}
	if hasJS {
		advices = append(advices, "the project's test script (npm/bun/pnpm/yarn test) and its typecheck (tsc --noEmit)")
	}
	if hasRust {
		advices = append(advices, "cargo test (and cargo clippy)")
	}
	if hasPython {
		advices = append(advices, "pytest")
	}
	if len(advices) == 0 {
		return genericCheckAdvice
	}
	return strings.Join(advices, "; ")
}

const genericCheckAdvice = "the project's test suite, and its build/typecheck if one exists"

// probeDirs collects the directories whose manifests decide the advice: the
// workspace root, plus every directory from each changed path up to the root
// (or to the filesystem root when no root is known). A changed path under
// web/ of a Go workspace therefore also probes web/ — the sub-project's
// ecosystem counts even though the root's does not.
func probeDirs(root string, paths []string) []string {
	seen := make(map[string]bool)
	var out []string
	add := func(d string) {
		if d == "" || seen[d] {
			return
		}
		seen[d] = true
		out = append(out, d)
	}
	if root != "" {
		add(root)
	}
	for _, p := range paths {
		d := filepath.Dir(p)
		if root != "" && !filepath.IsAbs(p) {
			d = filepath.Dir(filepath.Join(root, p))
		}
		for {
			add(d)
			// Stop at the root (already probed); otherwise walk to the
			// filesystem root, which terminates on parent == d.
			if root != "" && d == root {
				break
			}
			parent := filepath.Dir(d)
			if parent == d {
				break
			}
			d = parent
		}
	}
	return out
}

func hasFile(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

func hasAnyFile(dir string, names ...string) bool {
	for _, n := range names {
		if hasFile(filepath.Join(dir, n)) {
			return true
		}
	}
	return false
}
