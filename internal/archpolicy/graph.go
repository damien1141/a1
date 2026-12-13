package archpolicy

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
)

// ModulePrefix is the a1 module path; only imports under it count toward
// boundary checks (external dependencies are not boundary material).
const ModulePrefix = "github.com/damien1141/a1/"

// ImportGraph maps a package import path to its direct imports.
type ImportGraph map[string][]string

// BuildGraph runs `go list` over ./... in dir and returns each package's
// direct imports. Stdlib and external imports are kept in the graph but the
// resolver only attributes in-module ones.
func BuildGraph(ctx context.Context, dir string) (ImportGraph, error) {
	out, err := exec.CommandContext(ctx, "go", "list", "-f", "{{.ImportPath}}\t{{join .Imports \" \"}}", "./...").Output()
	if err != nil {
		// go list exits non-zero when a package fails to load; still
		// parse whatever it printed (partial graph beats no graph).
		if out == nil {
			return nil, fmt.Errorf("archpolicy: go list: %w", err)
		}
	}
	g := ImportGraph{}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		pkg, imports, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		var imps []string
		if strings.TrimSpace(imports) != "" {
			imps = strings.Fields(imports)
		}
		g[pkg] = imps
	}
	if len(g) == 0 {
		return nil, fmt.Errorf("archpolicy: go list produced no packages in %s", dir)
	}
	return g, nil
}
