package main

import (
	"context"
	"fmt"
	"time"

	cli "github.com/pulseaiclub/pli"

	"github.com/damien1141/a1/internal/doctor"
	"github.com/damien1141/a1/internal/project"
)

var doctorCommand = cli.Command{
	Name: "doctor",
	Desc: "run deterministic diagnostics (config, providers, extensions, vault, schedules, web UI)",
	Long: `a1 doctor checks the local install without starting a session.

Every check is a parse, a stat, or a bounded probe — no model calls, no
mutation of anything that already exists. Output is one line per check:

	ok    <name>   <detail>
	warn  <name>   <detail>   (unusual but not fatal; exit code unaffected)
	FAIL  <name>   <detail>   (exit code 1)

A fresh install legitimately warns on the vault (a1.db is created on
first session use); that is not a failure.`,
}

func init() {
	doctorCommand.Run = func(_ []string, _ cli.Flags) error { return runDoctor() }
}

func runDoctor() error {
	proj, err := project.TryDefaultProject()
	if err != nil {
		fmt.Printf("FAIL\tworkspace\t%s\n", err)
		return exitCode(ExitError)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	checks := doctor.Run(ctx, proj)
	for _, c := range checks {
		fmt.Printf("%s\t%s\t%s\n", c.Level, c.Name, c.Detail)
	}
	if doctor.AnyFail(checks) {
		return exitCode(ExitError)
	}
	return nil
}
