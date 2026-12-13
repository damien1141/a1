package main

import (
	"fmt"
	"os"

	cli "github.com/pulseaiclub/pli"

	"github.com/damien1141/a1/internal/project"
)

// genSchemaCommand regenerates schema.json — the JSON Schema for
// config.yaml, reflected from the decoder's own struct tags so the two
// cannot drift as long as this command is run after config changes.
var genSchemaCommand = cli.Command{
	Name: "gen-schema",
	Desc: "regenerate schema.json (JSON Schema for config.yaml)",
	Flags: []cli.Flag{
		cli.String("out", "", "output path (default: schema.json)", ""),
	},
	Run: runGenSchema,
}

func runGenSchema(_ []string, flags cli.Flags) error {
	out := flags.String("out")
	if out == "" {
		out = "schema.json"
	}
	schema, err := project.GenerateConfigSchema()
	if err != nil {
		return err
	}
	if err := os.WriteFile(out, schema, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", out, err)
	}
	fmt.Printf("wrote %s (%d bytes)\n", out, len(schema))
	return nil
}
