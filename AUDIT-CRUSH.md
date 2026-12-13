# AUDIT-CRUSH.md — Crush as a port source for a1

> **Source:** `~/Documents/Code/crush` — charmbracelet/crush, terminal AI
> coding assistant, **Go** (same language as a1 — lowest port cost of the
> three audits), **FSL-1.1-MIT**, 284K LOC, commit 2026-12-12 (yesterday).
> **License:** Functional Source License 1.1, MIT Future License. Permitted
> Purpose = any purpose other than Competing Use (a commercial product that
> substitutes for Crush/Charm offerings). a1 is personal/MIT/non-competing →
> **ideas AND direct code copies are fine**; each version converts to MIT
> after 2 years. Caveat: if a1 ever becomes a commercial Crush-substitute,
> revisit.
> **Method:** five explore passes (agent+compaction / permission+ledger+hooks
> +plan / tools+LSP+diff / UI+pubsub / config+gateway+db+plugins), each ~7
> tool calls, docs-first (AGENTS.md is their dev guide). Items unverified are
> **[inferred]** with pointers. Pass reports:
> `~/.a1/jobs/job_20261213T015149_*/result.md`.
> **Date:** 2026-12-13.
> **Port status:** #4 partially ported 2026-12-13 — the offloaded-region
> companion (`internal/session/compaction/offload.go`). The bundle's other
> items were verified against a1: output budget, provider-usage trigger,
> persisted cut, and huge-turn split already present; pre-pay and measured
> overhead deferred (valve backstops; see TODO.md). Also shipped 2026-12-13:
> crash-window repair for interrupted tool calls (Crush's first-class state +
> Turnstone's trichotomy, via `internal/agent/interrupt_repair.go`),
> ANSI control-char escaping (#8 — `internal/util/ansi.go` + ToolBlock
> wiring; body corrected 2026-12-13: U+2421 is SYMBOL FOR DELETE ␡, not ␐),
> hook engine (#2 — `internal/hooks/` + executor wiring, CC-compatible
> contract; see CHANGELOG), LSP stack (#1 — `internal/lsp/` + 6 tools on
> powernap MIT + apply.go post-edit diagnostics + lsp_rename (proposal-
> only, gated application) + lsp_call_hierarchy; definition/references/
> hover/diagnostics/rename/call-hierarchy proven end-to-end against
> gopls; config-file servers are the remaining follow-up), diffdetect +
> diff rendering (#11 — bash-routed diffs line-styled in ToolBlock;
> edit results were already DiffBlock-rendered), schema-gen (#10 —
> schema.json reflected from the decoder's yaml tags + drift test), and
> permission levers (#7 — skipped as redundant: the read-only classifier
> + BashAllow cover it; see TODO.md), and Crush #6
> (background job registry) verified already present in a1.

## Verdict

Crush is the most *mechanically* portable source: Go, stdlib-heavy, tested
(the pubsub broker ships with a 497-line test file), and it fills a1's
clearest structural gap — **LSP integration** (7 agent tools: diagnostics,
definition, symbols, call hierarchy, rename, replace-symbol, restart). Its
compaction work is the most refined of the three harnesses (measured overhead,
output-budgeted summarization requests, persistent cut points, hysteresis
pruning), its memory ledger is a genuinely new axis (typed distilled memory
that survives re-summarization, decisions dropped last), and its hook engine
is Claude Code-compatible — a free ecosystem win. a1 still leads on: session
tree (Crush's SQLite CRUD has no branching/parent links), compaction triggers
(growth gate is complementary — don't regress to fixed thresholds), edit
tools, the gate itself, 42 skills (Crush has 3), archpolicy, micro-compact.

## Tier 1 — port now (high value, clear landing)

1. **LSP client stack** — `internal/lsp/` (manager.go, client.go, apply.go,
   handlers.go, textedit.go) + `internal/agent/tools/lsp_*.go` +
   `lsptest/fakeserver.go` — lazy per-filetype client startup, auto-discovery
   via powernapconfig `Manager.LoadDefaults()` merged with user config
   (command/args/env/filetypes/rootMarkers/init_options, Disabled flag,
   per-server timeout, retry backoff 30s→5min), diagnostic cache
   (`csync.VersionedMap`), restart logic. Seven agent tools:
   `lsp_diagnostics` (file or project-wide; two paths — read-only cached vs
   post-edit didChange + wait ≤5s — copy that split), `lsp_definition`,
   `lsp_symbols`, `lsp_call_hierarchy`, `lsp_rename`, `lsp_replace_symbol`,
   `lsp_restart`. `apply.go` `PlanEdit` validates workspace edits (rejects
   deletes, out-of-root paths, non-absolute URIs), offset-encoding aware,
   `ErrFileChanged` staleness guard. Fakeserver makes it testable offline.
   → a1: new `internal/lsp` + `internal/tools/lsp`; heavy lift is the powernap
   dep; manager/client/apply depend only on config/fsext/cs (stub easily). **L**.
   [verified]

2. **Hook engine (13-event lifecycle, Claude Code-compatible)** —
   `internal/hooks/` (hooks.go decisions+aggregation, events.go, runner.go
   parallel exec/timeout/dedup, input.go stdin payload+env) wired via
   `internal/agent/hooked_tool.go` (PreToolUse decorator). Events:
   PreToolUse, PostToolUse, PostToolUseFailure, PermissionRequest,
   PermissionResult, SessionStart/End, TurnStart/End, StopFailure, Interrupt,
   PreCompact, PostCompact. First five DECIDE (allow/deny/replace); rest
   fire-and-forget. `input.go` advertises Crush + Claude Code compat
   [inferred — verify payload shape before promising CC scripts run unchanged].
   → a1: `internal/hooks/` — a1 lacks lifecycle hooks entirely (PXB is
   in-process); PermissionRequest/PermissionResult/PreCompact events are the
   novel ones. **M**. [verified package; aggregation inferred]

3. **Memory ledger (Entry/Select/Render model)** —
   `internal/compaction/ledger.go` (261 L, pure policy) +
   `internal/ledger/ledger.go` + `db/compaction_ledger.sql.go` +
   `agent/observe.go` (background observer distills transcript → entries) +
   `tools/recall.go` + `render.go`. Append-only rows: `Kind` ∈ {observation,
   reflection, drop}; `Relevance` ∈ {Context < Notable < **Decision** —
   decisions with rationale/rejected approaches are last to drop};
   content-addressed IDs (sha256 of session+kind+text+sources+retires);
   `Sources` cite message ids (auditable against transcript — "a second story
   nobody can verify" is rejected by design); `CoversThrough` coverage marks;
   supersession via Drop-with-Retires (never edit/delete — reconstructable);
   `Select(budget)/Render(budget)` pure kept/dropped split; checkpoints render
   FROM the ledger rather than re-summarizing the summary. Structurally
   different from a1's JEV-scored summaries: durable typed memory that decays
   by relevance with coverage-gap honesty (`Unobserved(ids)`).
   → a1: new `internal/ledger/` (pure policy first); pairs with APPA
   trajectories. Cheapest slice: **Drop-as-coverage-marker** ("read this
   region, held nothing durable, observer won't re-read it"). **L**.
   [verified ledger.go:1–100]

4. **Compaction refinements bundle** — `internal/compaction/compaction.go` +
   `checkpoint.go`:
   - **Pre-pay the next completion** (S): trigger = "window minus reserve for
     the NEXT round trip"; reserve = 20% (<200K) or 20K (≥200K), scaled up to
     `min(maxOutputTokens, 25% of window)` — "a pending completion that does
     not fit has to be paid for before the cliff edge rather than at it."
     Unknown window → auto-compact disabled entirely (protects custom/local).
   - **Measured overhead** (S): fixed request cost (system prompt + tool defs)
     measured from provider-reported prompt tokens minus estimated message
     tokens, clamped at 50% — measured vs guessed.
   - **Summarization-request output budget** (S): `CheckpointOutputBudget`
     caps max_tokens on the compaction request itself (1024–8192, shrunk to
     window−promptTokens), `tight` flag warns when even the floor doesn't fit
     — prevents the summarize request being rejected for length (the exact
     failure compaction exists to prevent). `RegionWindowRatio=0.6` bounds one
     request's region.
   - **`<compaction_info>` footer + offloaded transcript** (M): deterministic
     machine-written footer — counts as XML attributes (UI) AND prose (model)
     — plus `transcript_path` pointing at the replaced region's full text
     OFFLOADED outside the context window ("when you need an exact quote, read
     that file instead of guessing").
   - **Persistent cut point** (M): `Cut.MessageID` persisted so later reads
     rebuild the same view instead of re-deriving a moving cut; tail budget
     max(15% window, 4096) capped at 25% (survives model switches),
     `MaxTailShare=0.5` guarantees ≥half replaced; cut prefers user-turn
     boundaries but SPLITS inside a huge turn (100-tool-call agentic turns are
     common) when no whole-turn tail fits; never orphans a tool call from its
     result.
   → a1: engine trigger logic + compaction call site. Port INTO a1's growth
   gate — do NOT regress to fixed-threshold triggering. **S–M each**.
   [verified compaction.go:144–230, checkpoint.go full]

5. **Pubsub broker semantics** — `internal/pubsub/broker.go` (406 LOC,
   stdlib-only, 497-line test file) — `Broker[T]` with three delivery
   semantics: lossy non-blocking `Publish` (drop+counter, buffer 4096),
   bounded-blocking `PublishMustDeliver` (fast path → blocking send, 50ms
   timeout), `NewCoalescingBroker(key)` (≤1 pending per key per subscriber,
   newer replaces in place holding position); `SubscribeWithOverflow` (second
   channel closed on first drop → gap-intolerant subscribers resync from
   source of truth — the relevant piece for a1's web streams); drop counters;
   `Shutdown` drains with 100ms deadline. Publisher discipline
   (agent.go:751, app.go:780–860): terminals always MustDeliver, streaming
   deltas always coalescing, fan-in preserves the flag; per-service brokers
   (message/lsp/permission/terminal each own one).
   → a1: hardened drop-in for `internal/tui` controller/bus; port broker.go +
   tests as-is, then classify a1's bus call sites lossy vs must-deliver. **M**.
   [verified]

6. **Background job registry model** — `internal/shell/background.go` —
   `JobScope{Owner,Session}`, bounded pools (MaxRunningJobs=500,
   MaxFinishedJobs=250, 8h retention, 64MB cap), exposed to the LLM as
   `job_list`/`job_output`/`job_kill`. a1 has `mode=start` background shells
   without retention accounting.
   → a1: bashtool + job registry. **S–M**. [verified]

7. **Permission config levers** — `internal/config/config.go` Permissions
   struct (~L485) + `internal/permission/permission.go` —
   `AllowedTools` (tool-level auto-approve), `BlockedCommands` (extends danger
   list), `AllowedCommands` (removes from it — e.g. un-block curl),
   `SafeCommands` = **exact-literal command lines** that skip prompts,
   deliberately NOT a pattern language ("the narrow form on purpose"; flag
   policies like git log vs git push live in the built-in table, not config);
   `GrantKey` scoping ("allow for this session" narrowed beyond Path);
   `PermissionMode` {Normal, Yolo}; per-session auto-approve +
   `InheritAutoApproval(parent, child)` for sub-agents; `SessionScope` (one
   pending prompt per scope); `PromptObserver` (non-blocking prompt telemetry);
   `SubscribeModeChanges`.
   → a1: permission/gate + config — a1 has legs but no user-facing rule
   config. **M**. [verified]

8. **ANSI control-char escape** — `internal/ansiext/ansi.go` (25 LOC) —
   `Escape()` replaces 0x00–0x1F with Unicode Control Pictures (␀–␟) + DEL
   with ␡ (U+2421, SYMBOL FOR DELETE) for displaying raw tool output safely.
   → a1: TUI/web transcript rendering guard. **S**. [verified] — shipped
   TUI-only 2026-12-13 (web DOM-safe by React's HTML escaping); a1's port
   keeps newlines + expands tabs, unlike Crush's single-line contexts.

9. **DB schema steals** — `internal/db/migrations/` — per-session token/cost
   counters on `sessions` (prompt_tokens, completion_tokens, cost),
   `compaction_ledger` (seq/kind/relevance/sources/retires), `read_files`
   (path+session read tracking), per-session versioned `files` snapshots,
   `datadirlock.go` (single-writer lock on the data dir — prevents two a1
   processes corrupting the session DB).
   → a1: `internal/session` sqlite. **S**. [verified]

10. **JSON-Schema config generation** — `internal/config/config.go`
    `jsonschema:"description=..."` struct tags + root `schema.json` (49KB,
    draft-2020-12) generated from tags — editors validate a1's config.
    → a1: `internal/config`. **S**. [verified tags+schema; generation script
    location unverified — check scripts/Taskfile]

11. **diffdetect + diff for edit-result display** —
    `internal/diffdetect/detect.go` (`Inspect(content) Signal{HasHunk,
    HasFileHeader, HasGitHeader}` + `IsUnifiedDiff` heuristic; consumers:
    ui/chat/tool_result_content.go:52) + `internal/diff/diff.go` (30 L,
    go-udiff, unified text + add/remove counts) — render diff-looking tool
    results as syntax-highlighted diffs.
    → a1: web/TUI transcript. **S**. [verified]

12. **filetracker session read ledger** — `internal/filetracker/service.go` —
    SQLite per-session read tracking: `RecordRead(sessionID, path)` (paths
    relativized), `LastReadTime`, `ListReadFiles`; view/write/edit tools
    record reads; edit refuses/gates when `LastReadTime` is zero
    (edit.go:283, write.go:76). Session-history-based read-before-write
    policy — a1's readguard is per-call content-hash + tree-based; these are
    complementary; `ListReadFiles` could power "files touched this session".
    → a1: session state. **M**. [verified]

## Tier 2 — worth it, bigger

13. **Persistent shell (mvdan/sh POSIX interpreter)** — `internal/shell/`
    (60+ files) — `NewShell(&Options{WorkingDir})` keeps env+cwd across Exec
    calls (exported vars persist); stateless `Run` with BlockFuncs deny-list,
    `CoreutilsMode` (Turtle = restricted coreutils), Exports callback, PTY
    exec, `CrushEnvMarkers()` (CRUSH=1, AGENT=crush, AI_AGENT=crush —
    agent-detection env contract). a1's bash is one-shot + Landlock; Crush's
    is stateful. Biggest ideas: persistent-session semantics, Turtle mode,
    the env-marker contract. **L**. [verified]

14. **Copy-on-write atomic config reload** — `config.go:1187`
    (`cloneForWrite` clones mutable fields → mutate clone → atomically swap
    published pointer; reads take no lock) + atomicwrite/store/syncer/refresh
    (single-flight provider/model refresh with cooldowns).
    → a1: `internal/config` hot reload. **M**. [verified]

15. **jq gateway adapter** — `internal/gateway/adapter.go` + `stream.go` +
    `internal/jq` — provider wire-format adaptation via request/response jq
    programs (http.RoundTripper from oauth.GatewaySpec); streaming:
    eventConverter holds the last JSON event until a successor or EOF resolves
    finality, rewrites each SSE frame, preserves trailing passthrough in
    order; 64 MiB body cap. NOT a provider router (no failover).
    → a1: `internal/gateway` feeding `internal/llm` — for PXB-provided odd
    endpoints. **M**. [verified]

16. **Generic OAuth provider spec** — `internal/config/provider.go` AuthSpec
    (browser/device flows, refresh_scopes, token_headers, extra_params,
    loopback callback) — a1 login for non-Anthropic/OpenAI providers. **M**.
    [verified via schema.json; oauth pkg unread]

17. **CustomTools** — `config.go:1168` — shell-command-backed tools declared
    in config/plugins; complements PXB without its runtime. **S–M**. [verified]

18. **Backend/workspace lifecycle for a1 server mode** —
    `internal/backend/backend.go` — transport-agnostic workspace manager:
    CreateGrace 30s (client must open SSE after create), IdleShutdownDelay
    60s (avoid shutdown races; CRUSH_SERVER_IDLE_TIMEOUT), detach grace (a
    dropped SSE stream doesn't kill the workspace), DisableWorkspaceAutoClose
    (headless); `ssh.go` forwards SSH/askpass prompts to the client over the
    protocol; `host_context.go` pushes host context (visible files) into the
    agent. "Remote execution" = persistent local server + thin clients.
    → a1: headless/server mode. **L**. [verified backend.go; server/proto unread]

19. **Staged checkpoint preview** — `checkpoint.go` (`Preview`,
    `Info.Render/ParseInfo`) — compaction is a lossy rewrite; stage the row
    first (accepting costs no second model call, all commit fields
    precomputed, PromptTokens recomputed at preview time so commit can't
    drift). → a1: engine + session. **M**. [verified]

20. **Tool-output prune with hysteresis** — `prune.go` — replaces stale
    tool-result bodies with one-line skeletons; TOOL CALL ITSELF KEPT (the
    model knows what ran and can re-run it); view-only (nothing persisted);
    protected-tools list; protection window = tail/2; two ideas a1's
    tombstones may lack: **hysteresis** ("once pruning starts it keeps going,
    rather than stopping as soon as it has made room… would miss the cache
    every other turn") and measuring against the full transcript not the
    view. Complements a1's micro-compact (skeleton vs tombstone). **M**.
    [verified prune.go head]

21. **Request/response over pubsub** — `internal/terminal/terminal.go` (274
    L) — `Service` bridges tool-driven actions to UI: Show() publishes Request;
    client/server split: Exec() publishes Call to a specific client (Router
    picks, session→client pinning), waits on per-call done channel, OpCancel
    on ctx cancellation, DropClient fails pending calls on disconnect, Respond
    resolves by call ID. Permission and question services mirror this shape.
    → a1: tool→UI interaction with disconnect handling. **M**. [verified]

22. **Transcript rendering invariants** — `internal/ui/AGENTS.md` + ui/chat/
    (~40 files): single top-level model with imperative sub-components;
    tool-renderer registry in one factory with generic.go fallback; cached
    message items invalidated on data change; streaming-markdown scanner +
    incremental glamour; render-path memoization (ChromaStyle, MatchLexer);
    lazy list with Prewarm + bounded Overflows; scrollbar column always
    reserved. Ideas only (Charm-coupled widgets). → a1 TUI/web transcript.
    **L ideas / S per idea**. [verified AGENTS.md; file detail inferred]

23. **Custom commands from markdown** — `internal/commands/commands.go` —
    XDG config/home/project markdown commands, `$([A-Z][A-Z0-9_]*)` named-arg
    parsing, MCP prompt commands, user-invocable skills; user:/project:
    prefixes. → a1: slash-command surface on top of skills. **M**. [verified]

24. **Loop detection + interruption states** — `internal/agent/
    loop_detection.go` (92 L, body unread) + test suite names:
    interrupted_tool_call_test.go, session_busy_test.go, queued_runid_test.go,
    dispatch_cancel_test.go, refusal_retry.go, usage_fallback.go — mid-tool-
    call interruption is a first-class state; busy sessions queue runs with a
    runid; cancel propagates through dispatch. → a1: read, then decide. **S
    to read**. [inferred]

25. **Question service upgrades** — `internal/question/question.go` — batch
    Request with per-question Type {yes_no, single_choice, multi_choice,
    free_text}, Validate() with labeled errors, Notes on answers. Marginal
    upgrade over a1's ask_user. **S**. [verified]

26. **Plan ReadyMarker as machine-checkable signal** — `internal/plan/
    markers.go` — `<!-- CRUSH_PLAN_START -->`…`<!-- CRUSH_PLAN_READY -->`,
    code-fence-aware, title→timestamped slug filename. No plan tool (marker
    convention). Weak fit overall (a1's TODO.md+contracts supersede); only
    the ReadyMarker→contract-check-ids mapping travels. **S**. [verified]

27. **Prefix-sum cut estimation** — `estimate.go` — prefix sums so every
    candidate cut is a subtraction, not a rescan (sessions up to 3k
    messages). Cheap pattern if a1 re-derives cut points. **S**. [verified]

28. **Agent-detection env contract** — `CrushEnvMarkers()` (CRUSH=1,
    AGENT=crush, AI_AGENT=crush) — tools/subprocesses can detect the agent
    context. **S**. [verified]

29. **Telemetry queue/flush pattern** — `internal/event/` (~490 L) — single
    uploader goroutine, 256-cap queue, atomic.Bool init guard, anonymous
    machine ID (machineid.ProtectedID + MAC fallback), bounded flush on exit
    (500ms), event-level exceptions. Port the pattern only if a1 wants
    telemetry (pairs with AUDIT-ZCODE #8's taxonomy). **S**. [verified]

30. **Commit-pinned plugin distribution** — `internal/plugins/` — GitHub
    install with commit pinning + manifest; plugins declare providers/MCP/
    custom tools/gateway specs. No sandboxing — trust documented, not
    enforced. Borrow the pinning idea only (PXB covers distribution). **S**.
    [inferred manifest contents]

## Tier 3 — monitor / niche

- Skill trust model (`skills/trusted.go`) + catalog discovery — skim when a1
  grows skill distribution. [inferred — unread]
- Diff rendering (`ui/diffview/` — unified+split, chroma) — lands with #11.
  [inferred]
- `db/reconcile.go` — session DB reconciliation.
- `internal/projects` + `discover` — workspace/project management; re-read
  before recommending (pass budget cut).
- sshaskpass prompt forwarding — if a1 grows SSH flows.
- `internal/history` — shell prompt history only (215 L), irrelevant.

## Do NOT port

- **a1 leads outright:** session tree (Crush's SQLite CRUD has no branching,
  no parent links — strictly poorer), compaction triggers (a1's growth gate +
  valve + recovery-halving is the dynamic side; Crush is threshold-based —
  port the reserve-scaling and measured-overhead ideas INTO a1's gate, never
  regress), edit tools (regex/append/CRLF/readguard), the gate itself
  (Crush's per-tool Danger classification matches a1's JEV approach), 42
  skills (Crush has 3), archpolicy, micro-compact (but prune's hysteresis +
  skeleton ideas are complementary, #20).
- **Crush-specific:** `crushrc`/`internal/shellconfig` (bash-driven dual-
  source config merge — complexity isn't worth it), `internal/gateway` as a
  provider router (it ISN'T one — no failover), GitHub plugin installer
  (commit-pinning idea only), widget implementations (bubbletea/lipgloss/uv-
  coupled — AGENTS.md itself says only the invariants travel), PostHog client
  itself (endpoint/key hardcoded for Charm), shell builtins_registry/
  coreutils/jq/gpg/gitconfig (Crush-specific interception + pinentry/
  sshaskpass handoffs), skill builtin content (3 vs 42).
- **PermissionMode Sysadmin** — "never prompts, refuses nothing" is a footgun
  a1's floor-based JEV design makes unnecessary; Normal/Yolo suffice.
- **Ledger Decay/UndoDecay checkpoint coupling** — tightly coupled to their
  checkpointing; port the Entry/Select model only.
- **SafeCommands grown into a pattern language** — their docs argue exactly
  why not; matches a1's gate philosophy.
- **Plan markers wholesale** — a1's TODO.md/contracts supersede; don't add a
  second planning representation.
- **Coordinator/named-agents layer** (`coordinator.go`, 2619 L) — a1's
  jobs/handoff + Turnstone's workstream analysis covers delegation.
- **Dual-driver build tags** (modernc vs ncruces) — pick one for a1.

## Meta-ideas (adopt, not port)

- **Pre-pay the next completion** — a pending completion that doesn't fit has
  to be paid for before the cliff edge, not at it.
- **Measured overhead vs guessed** — provider-reported prompt tokens minus
  estimated message tokens = the real fixed request cost.
- **Persist the cut** — a stable view (Cut.MessageID) beats re-deriving a
  moving cut.
- **Offload the transcript** — `<compaction_info>` footer with transcript_path:
  "when you need an exact quote, read that file instead of guessing."
- **Drop-as-coverage-marker** — "read this region, held nothing durable,
  observer won't re-read it."
- **Decisions dropped last** — relevance tiers; rationale and rejected
  approaches outlive generations of summaries.
- **Never edit/delete, supersede** — Retires by Seq; memory stays
  reconstructable and auditable (Sources cite message ids).
- **Hysteresis in pruning** — once it starts, it keeps going; stopping as
  soon as room is made misses the cache every other turn.
- **Exact-literal safe commands** — "the narrow form on purpose"; flag
  policies live in the built-in table, not config.
- **Delivery triage** — lossy vs must-deliver vs coalescing; an overflow
  signal lets gap-intolerant subscribers resync from source of truth.
- **Agent-detection env markers** — subprocesses should know they're in an
  agent context.
- **Grace-period lifecycle tuning** — create grace, idle shutdown delay,
  detach grace: server lifecycles need explicit race budgets.
- **Claude Code-compatible hook contract** — free ecosystem win.
- **Threshold + growth synthesis** — Crush's reserve-for-next-completion AND
  a1's growth gate are complementary, not alternatives.

## Verification status & grep pointers

Unverified/blocked items and where to close them:
- `internal/hooks/hooks.go` aggregation internals + `input.go` payload shape
  (CC-compat claim) — before #2.
- `internal/compaction/ledger.go` full read + `agent/observe.go` (who writes
  entries, when) — before #3 scoping.
- `internal/lsp/manager.go` merge loop + `agent/tools/lsp_helpers.go` — before
  #1 landing plan.
- `internal/pubsub/broker.go` doc comment L1–31 (complete spec of the port) +
  broker_test.go — before #5.
- `internal/shell/doc.go` + `background.go` — before #6.
- `internal/config/config.go` Permissions struct (~L485) — before #7.
- schema.json regeneration (scripts/Taskfile, likely go-generate-style) —
  before #10.
- `internal/plugins/manifest.go`, `internal/oauth`, `internal/projects`,
  `discover`, `internal/server`+`proto`, `loop_detection.go` body, ui
  file-level detail, `skills/trusted.go`/`catalog.go`, `diffview` — all
  budget-cut; re-read before the relevant port.
- Crush's session.py-equivalent line numbers are from report time; re-locate.

## Implementation reading list (in order, for the first ports)

1. `internal/compaction/ledger.go` (whole file — the pure policy is the crown
   jewel) + `internal/agent/observe.go` → #3.
2. `internal/lsp/manager.go` + `apply.go` + `agent/tools/lsp_helpers.go` → #1.
3. `internal/hooks/hooks.go` + `events.go` + `input.go` → #2.
4. `internal/pubsub/broker.go` doc comment + `broker_test.go` → #5.
5. `internal/compaction/compaction.go` L144–230 (budgets + reserve) +
   `checkpoint.go` → #4.
6. `internal/shell/doc.go` + `background.go` → #6.
7. `internal/config/config.go` Permissions (~L485) + `permission.go` → #7.
8. `internal/db/migrations/` + `datadirlock.go` → #9.