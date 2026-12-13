package main

import (
	"fmt"
	"os"

	cli "github.com/pulseaiclub/pli"

	"github.com/damien1141/a1/internal/lint"
)

// lintCommand runs the consistency linter (Turnstone #5): residue
// regexes + role-window scans over the repo's markdown. --check exits
// non-zero on any violation (pre-commit shape).
var lintCommand = cli.Command{
	Name: "lint",
	Desc: "consistency linter: residue regexes + role scans over docs",
	Flags: []cli.Flag{
		cli.Bool("check", "", "exit non-zero on any violation (pre-commit)"),
	},
	Run: runLint,
}

func runLint(_ []string, flags cli.Flags) error {
	check := flags.Bool("check")
	paths := lint.DefaultMarkdownPaths(".")
	if len(paths) == 0 {
		return fmt.Errorf("no markdown files to lint")
	}
	violations, err := lint.ScanPaths(paths)
	if err != nil {
		return err
	}
	for _, v := range violations {
		fmt.Printf("HIT  %s\n     %s:%d: %s\n", v.Rule, v.File, v.Line, v.Context)
	}
	if len(violations) == 0 {
		fmt.Printf("lint OK (%d file(s) scanned)\n", len(paths))
		return nil
	}
	fmt.Printf("\n%d violation(s) across %d file(s)\n", len(violations), len(paths))
	if check {
		os.Exit(1)
	}
	return nil
}
