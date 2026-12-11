package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	cli "github.com/pulseaiclub/pli"

	"github.com/damien1141/a1/internal/mcp"
	"github.com/damien1141/a1/internal/project"
)

var (
	mcpCommand = cli.Command{
		Name: "mcp",
		Desc: "manage MCP servers (list, add, remove, call, doctor)",
		Long: `Set A1_MCP=off to disable MCP meta-tools in the agent.
See doc/mcp.md.`,
	}

	mcpListCommand = cli.Command{
		Name: "list",
		Desc: "list configured servers",
	}

	// mcpAddCmd is built by newMcpAddCommand so its repeatable-flag
	// accumulators are always fresh.
	mcpAddCmd *cli.Command

	mcpRemoveCommand = cli.Command{
		Name:    "remove",
		Aliases: []string{"rm"},
		ArgsUse: "[-s user|project] <name>",
		Desc:    "remove a server from a config scope (default: user)",
		Flags: []cli.Flag{
			cli.String("scope", "s", "config scope: user (default) or project", "user"),
		},
	}

	mcpCallCommand = cli.Command{
		Name:    "call",
		ArgsUse: "<server> <tool> [json]",
		Desc:    "call a tool (optional JSON args object)",
	}

	mcpDoctorCommand = cli.Command{
		Name: "doctor",
		Desc: "check config + connectivity",
	}
)

func init() {
	mcpAddCmd = newMcpAddCommand()
	mcpListCommand.Run = func(_ []string, _ cli.Flags) error { return mcpList() }
	mcpRemoveCommand.Run = mcpRemove
	mcpCallCommand.Run = func(args []string, _ cli.Flags) error { return mcpCall(args) }
	mcpDoctorCommand.Run = func(_ []string, _ cli.Flags) error { return mcpDoctor() }

	mcpCommand.Add(
		&mcpListCommand,
		mcpAddCmd,
		&mcpRemoveCommand,
		&mcpCallCommand,
		&mcpDoctorCommand,
	)
}

// newMcpAddCommand builds a fresh `mcp add` command. Repeatable flags
// accumulate via closures, so each build must own them (a shared command
// would leak values across parses in tests).
func newMcpAddCommand() *cli.Command {
	cmd := &cli.Command{
		Name:    "add",
		ArgsUse: "[-t stdio|http|sse] [-e KEY=VALUE] [-H 'Key: Value'] [-s user|project] <name> [-- <cmd> [args…]]",
		Desc:    "add an MCP server to a config scope (default: user ~/.a1/mcp.json)",
		Long: `Examples:
  a1 mcp add fetch -- npx -y @modelcontextprotocol/server-fetch
  a1 mcp add -e API_KEY=xxx my-server -- npx my-mcp-server
  a1 mcp add -t http sentry https://mcp.sentry.dev/mcp
  a1 mcp add -t http -H "Authorization: Bearer …" corridor https://app.corridor.dev/api/mcp
  a1 mcp add -s project shared -- ./bin/my-mcp-server

Config strings may contain ${VAR} / ${VAR:-default} env references; they are
expanded when a session starts.`,
		Flags: []cli.Flag{
			// Default nil so an absent --transport stays distinguishable
			// from an explicit one (drives the URL-detection warning).
			{
				Name:  "transport",
				Short: "t",
				Meta:  "TYPE",
				Usage: "transport type: stdio (default), http, or sse",
				Parse: func(s string) (any, error) { return s, nil },
			},
			repeatFlag("env", "e", "set env var KEY=VALUE for the server (repeatable, stdio)"),
			repeatFlag("header", "H", "set HTTP header 'Key: Value' (repeatable, http/sse)"),
			cli.String("scope", "s", "config scope: user (default) or project", "user"),
		},
	}
	cmd.Run = mcpAdd
	return cmd
}

// repeatFlag returns a flag spec that collects every occurrence into a
// []string; pli overwrites single values otherwise.
func repeatFlag(name, short, usage string) cli.Flag {
	var vals []string
	return cli.Flag{
		Name:  name,
		Short: short,
		Meta:  "V",
		Usage: usage,
		Parse: func(s string) (any, error) {
			vals = append(vals, s)
			return vals, nil
		},
	}
}

func mcpList() error {
	servers, err := mcp.Load(project.GetDefaultProject().MCPConfigFile())
	if err != nil {
		return err
	}
	if len(servers) == 0 {
		fmt.Println("(no servers — try: a1 mcp add fetch -- npx -y @modelcontextprotocol/server-fetch)")
		return nil
	}
	for _, name := range sortedKeys(servers) {
		fmt.Printf("%s\t%s\n", name, mcpServerTarget(servers[name]))
	}
	return nil
}

// mcpServerTarget renders how a server is reached: the URL for http/sse, the
// argv for stdio.
func mcpServerTarget(cfg mcp.ServerConfig) string {
	if cfg.IsHTTP() {
		transport := strings.ToLower(strings.TrimSpace(cfg.Transport))
		if transport == "" {
			transport = "http"
		}
		return transport + " " + cfg.URL
	}
	cmd, err := cfg.CmdLine()
	if err != nil {
		return "(invalid config: " + err.Error() + ")"
	}
	return strings.Join(cmd, " ")
}

func sortedKeys(m map[string]mcp.ServerConfig) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func mcpAdd(args []string, flags cli.Flags) error {
	if len(args) == 0 {
		return mcpAddCmd.Usagef("missing <name> [-- <command>]")
	}
	name := args[0]
	rest := args[1:]
	// allow optional "--" (Parse already strips a lone "--")
	if len(rest) > 0 && rest[0] == "--" {
		rest = rest[1:]
	}

	transport := "stdio"
	transportExplicit := false
	if t, ok := flags["transport"].(string); ok && strings.TrimSpace(t) != "" {
		transport = strings.ToLower(strings.TrimSpace(t))
		transportExplicit = true
	}
	switch transport {
	case "stdio", "http", "sse":
	default:
		return mcpAddCmd.Usagef("unknown transport %q (want stdio, http, sse)", transport)
	}

	scope, err := mcpScope(flags)
	if err != nil {
		return mcpAddCmd.Usagef("%v", err)
	}
	envs, _ := flags["env"].([]string)
	headers, _ := flags["header"].([]string)

	// claude-code style hint: a URL passed without --transport is almost
	// always meant for the http transport, not as a stdio command.
	if !transportExplicit && len(rest) > 0 && looksLikeURL(rest[0]) {
		fmt.Fprintf(os.Stderr,
			"warning: %q looks like a URL but --transport was not given; "+
				"treating it as a stdio command.\nFor HTTP use: a1 mcp add -t http %s %s\n",
			rest[0], name, rest[0])
	}

	cfg, err := buildServerConfig(rest, transport, envs, headers)
	if err != nil {
		return err
	}
	path, err := mcpConfigPath(scope)
	if err != nil {
		return err
	}
	if err := mcp.UpsertServer(path, name, cfg); err != nil {
		return err
	}
	fmt.Printf("added %s (%s transport) to %s config\nfile modified: %s\n", name, transport, scope, path)
	return nil
}

// buildServerConfig validates the positional command-or-URL plus the env and
// header flags and assembles the server config.
func buildServerConfig(rest []string, transport string, envs, headers []string) (mcp.ServerConfig, error) {
	if transport == "stdio" {
		if len(rest) == 0 {
			return mcp.ServerConfig{}, errors.New("missing command after --")
		}
		env, err := parseEnvPairs(envs)
		if err != nil {
			return mcp.ServerConfig{}, err
		}
		if len(headers) > 0 {
			fmt.Fprintln(os.Stderr, "warning: -H/--header applies to http/sse transports and is ignored for stdio")
		}
		return mcp.ServerConfig{
			Transport: "stdio",
			Command:   rest[:1],
			Args:      rest[1:],
			Env:       env,
		}, nil
	}
	if len(rest) == 0 {
		return mcp.ServerConfig{}, fmt.Errorf("missing URL for %s transport", transport)
	}
	if len(envs) > 0 {
		fmt.Fprintln(os.Stderr, "warning: -e/--env applies to stdio and is ignored for http/sse")
	}
	hdr, err := parseHeaders(headers)
	if err != nil {
		return mcp.ServerConfig{}, err
	}
	return mcp.ServerConfig{
		Transport: transport,
		URL:       rest[0],
		Headers:   hdr,
	}, nil
}

// parseEnvPairs turns repeated KEY=VALUE flag values into an env map.
func parseEnvPairs(pairs []string) (map[string]string, error) {
	if len(pairs) == 0 {
		return nil, nil
	}
	out := make(map[string]string, len(pairs))
	for _, p := range pairs {
		k, v, ok := strings.Cut(p, "=")
		if !ok || strings.TrimSpace(k) == "" {
			return nil, fmt.Errorf("invalid env %q (want KEY=VALUE)", p)
		}
		out[k] = v
	}
	return out, nil
}

// parseHeaders turns repeated 'Key: Value' flag values into a header map.
func parseHeaders(items []string) (map[string]string, error) {
	if len(items) == 0 {
		return nil, nil
	}
	out := make(map[string]string, len(items))
	for _, item := range items {
		k, v, ok := strings.Cut(item, ":")
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		if !ok || k == "" {
			return nil, fmt.Errorf("invalid header %q (want 'Key: Value')", item)
		}
		out[k] = v
	}
	return out, nil
}

// looksLikeURL is the claude-code heuristic: something passed where a command
// belongs but shaped like an endpoint.
func looksLikeURL(s string) bool {
	switch {
	case strings.HasPrefix(s, "http://"), strings.HasPrefix(s, "https://"):
		return true
	case strings.HasPrefix(s, "localhost"):
		return true
	case strings.HasSuffix(s, "/sse"), strings.HasSuffix(s, "/mcp"):
		return true
	}
	return false
}

// mcpScope normalizes the --scope flag value.
func mcpScope(flags cli.Flags) (string, error) {
	scope := strings.ToLower(strings.TrimSpace(flags.String("scope")))
	if scope == "" {
		scope = "user"
	}
	if scope != "user" && scope != "project" {
		return "", fmt.Errorf("unknown scope %q (want user or project)", flags.String("scope"))
	}
	return scope, nil
}

// mcpConfigPath resolves a scope to its config file.
func mcpConfigPath(scope string) (string, error) {
	if scope == "project" {
		return project.GetDefaultProject().MCPConfigFile(), nil
	}
	return mcp.UserConfigPath()
}

func mcpRemove(args []string, flags cli.Flags) error {
	if len(args) != 1 {
		return mcpRemoveCommand.Usagef("expected <name>")
	}
	scope, err := mcpScope(flags)
	if err != nil {
		return mcpRemoveCommand.Usagef("%v", err)
	}
	var removed bool
	if scope == "project" {
		removed, err = mcp.DeleteServerFrom(project.GetDefaultProject().MCPConfigFile(), args[0])
	} else {
		removed, err = mcp.RemoveServer(args[0])
	}
	if err != nil {
		return err
	}
	if !removed {
		return fmt.Errorf("%q not in %s config", args[0], scope)
	}
	fmt.Printf("removed %s from %s config\n", args[0], scope)
	return nil
}

func mcpCall(args []string) error {
	if len(args) < 2 {
		return mcpCallCommand.Usagef("expected <server> <tool> [json-args]")
	}
	server, tool := args[0], args[1]
	argMap := map[string]any{}
	if len(args) >= 3 {
		raw := strings.Join(args[2:], " ")
		if err := json.Unmarshal([]byte(raw), &argMap); err != nil {
			return mcpCallCommand.Usagef("args must be a JSON object: %v", err)
		}
	}
	pool, err := mcp.LoadPool(project.GetDefaultProject().MCPConfigFile())
	if err != nil {
		return err
	}
	if pool == nil {
		return errors.New("MCP disabled (A1_MCP=off)")
	}
	defer func() { _ = pool.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	out, err := pool.Call(ctx, server, tool, argMap)
	if err != nil {
		return err
	}
	fmt.Println(out)
	return nil
}

func mcpDoctor() error {
	if mcp.Disabled() {
		fmt.Println("A1_MCP=off — MCP disabled")
		return nil
	}
	pool, err := mcp.LoadPool(project.GetDefaultProject().MCPConfigFile())
	if err != nil {
		return err
	}
	if pool == nil {
		return errors.New("no pool")
	}
	defer func() { _ = pool.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	results := pool.Doctor(ctx)
	fail := 0
	for _, r := range results {
		status := "ok"
		if !r.OK {
			status = "FAIL"
			fail++
		}
		fmt.Printf("%s\t%s\t%s\n", status, r.Name, r.Detail)
	}
	if fail > 0 {
		return exitCode(ExitError)
	}
	return nil
}
