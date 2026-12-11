# MCP

A1 connects to MCP the **mcptoon way**: configure as many servers as you want; **tool schemas never enter the model context**.

That is the main difference from hosts that dump every `tools/list` schema into the prompt — ten or a hundred servers will not burn tens of thousands of tokens before you ask a question.

| Audience | This document |
| --- | --- |
| Users | Configure servers, CLI, how to call from the TUI |
| Contributors | Interaction flow and code map |

---

## Why this is a highlight

| Pain | Typical MCP host | a1 |
| --- | --- | --- |
| Context | All schemas injected at startup | Model sees only three meta-tools |
| Many servers | Uninstall / reload Tetris | Always configured; call on demand |
| Permissions | Separate system or wide open | Same Gate / Ask / Hooks as builtins |
| Footprint | Heavy SDKs, always-on processes | Hand-rolled Go stdio client, lazy start |

Agent-facing tools:

- `mcp_list` — list tool **names** on one server (compact text)
- `mcp_inspect` — slim parameter summary for one tool
- `mcp_call` — actually invoke

Configured **server names** are listed in the system prompt (like Skills), so the model knows what exists without calling `mcp_list` first. Schemas still stay out of context.

Typical rhythm: pick a server from the prompt → `mcp_list(server=…)` → `mcp_inspect` → `mcp_call`.

---

## Interaction flow

```text
Start TUI / a1 run
  → load ~/.a1/mcp.json + <cwd>/.a1/mcp.json
  → build Pool (no subprocess yet)
  → tool list += mcp_list / mcp_inspect / mcp_call
  → system prompt += MCP catalog (server names only)

User prompt
  → model may call mcp_list(server=…) directly from the catalog
  → lazy Client → spawn → initialize → tools/list → names only
  → mcp_inspect → compact param summary
  → mcp_call → Executor → PreHooks → Gate → tools/call → result to model
```

Human CLI and the agent share the same `internal/mcp` stack:

```text
a1 mcp doctor|call  ──┐
                       ├──► Pool ──► Client (stdio JSON-RPC)
model mcp_* ───────────┘
```

Sub-agents do **not** inherit MCP meta-tools by default. Disable with `A1_MCP=off`.

---

## Quick start

Config file: `~/.a1/mcp.json` (project `<cwd>/.a1/mcp.json` overrides same-named servers).

```json
{
  "servers": {
    "browsermcp": {
      "transport": "stdio",
      "command": ["npx"],
      "args": ["@browsermcp/mcp@latest"]
    },
    "remote": {
      "transport": "http",
      "url": "http://127.0.0.1:3001/mcp",
      "headers": { "Authorization": "Bearer …" }
    }
  }
}
```

Or via CLI:

```sh
a1 mcp add browsermcp -- npx @browsermcp/mcp@latest
a1 mcp add -e API_KEY=xxx my-server -- npx my-mcp-server
a1 mcp add -t http sentry https://mcp.sentry.dev/mcp
a1 mcp add -t http -H "Authorization: Bearer …" corridor https://app.corridor.dev/api/mcp
a1 mcp add -s project shared -- ./bin/my-mcp-server   # <root>/.a1/mcp.json
a1 mcp list
a1 mcp doctor
```

**Restart a1** after config changes (Pool loads at startup).

### Env references in config

Config strings (command, args, url, headers, env values) may contain
`${VAR}` and `${VAR:-default}`; they are expanded when a session starts,
the same way Claude Code does it. A variable without a default that is unset
is reported by `a1 mcp doctor` (`unset env vars: …`) instead of failing
obscurely at spawn time.

### Scopes

- `user` (default) — `~/.a1/mcp.json`, this machine only.
- `project` — `<root>/.a1/mcp.json`, checked in with the repo; project
  entries override same-named user entries.

### Migrating from Claude Desktop config

Claude / Cursor style:

```json
{
  "mcpServers": {
    "browsermcp": {
      "command": "npx",
      "args": ["@browsermcp/mcp@latest"]
    }
  }
}
```

a1 equivalent:

```json
{
  "servers": {
    "browsermcp": {
      "transport": "stdio",
      "command": ["npx"],
      "args": ["@browsermcp/mcp@latest"]
    }
  }
}
```

`mcpServers` → `servers`; string `command` becomes the first element of the `command` array.

---

## CLI

```text
a1 mcp list                                list configured servers
a1 mcp add [-t stdio|http|sse] [-e KEY=VALUE] [-H 'Key: Value'] \
          [-s user|project] <name> [-- <cmd> [args…]]   add/upsert a server
a1 mcp remove [-s user|project] <name>     remove from a config scope
a1 mcp call <server> <tool> [json]         call a tool directly
a1 mcp doctor                              check config + connectivity
```

Logs: `~/.a1/logs/mcp/<name>.log` (override with `A1_MCP_LOG_DIR`).

---

## Limits (v1)

- Transports: **stdio** and **http** (POST JSON / SSE `data:` bodies, `Mcp-Session-Id`)
- MCP tools are not registered individually into the model tool list (by design)
- Dead subprocesses reconnect on the next call; no elaborate self-heal state machine
- Some third-party packages may crash on start — use `doctor` + logs.

---

## Related code

| Path | Role |
| --- | --- |
| `internal/mcp/` | config, Client, session, stdio/http transports, Pool |
| `internal/tools/mcptool/` | `mcp_list` / `mcp_inspect` / `mcp_call` |
| `internal/agent/engine.go` | `WithMCP` wires meta-tools |
| `cmd/mcp.go` | `a1 mcp` subcommand |
