# AUDIT-ZCODE.md — ZCode as a port source for a1

> **Source:** `~/Documents/Code/ZCode` — z.ai's AI coding workspace, v4.2.0
> (synced 2026-12-07), **Apache-2.0** (clean to port), ~1M LOC TS monorepo.
> Agent runtime: `apps/zcode-cli` (~385k LOC) + `packages/{services,provider,contracts}`.
> **Method:** six explore passes (runtime core / skills-plugins-workflows / tools
> surface / TUI-provider-telemetry / desktop-web UI / services-infra-meta), each
> ~7 tool calls, docs-first (ZCode documents itself unusually well: per-package
> READMEs, `zcode-cli/docs/`, architecture-policy, specs). Items an agent could
> not verify are marked **[inferred]** with a grep pointer. Passes' full reports:
> `~/.a1/jobs/job_20261212T2342*/result.md`.
> **Date:** 2026-12-13.
> **Port status:** #1 (architecture policy engine), #4 (semanticBoolean),
> and #9 (microcompact tier) ported 2026-12-13 — `internal/archpolicy` +
> `cmd/archpolicy.go` + `architecture-policy.yaml`,
> `internal/tools/tooldef/flexiblebool.go`,
> `internal/session/compaction/microcompact.go` + engine/guard integration.
> #3 (superpowers) and #7 (debug viewer) skipped as redundant — a1 already
> ships 42 methodology skills and `a1 sessions` + the web UI cover
> inspection.

## Verdict

ZCode is the strongest port source seen so far: current (not a leak snapshot),
Apache-2.0, and it ships several things a1 structurally lacks — a typed workflow
compiler with a sandboxed NDJSON runtime, a fresh-kernel JS REPL tool, a
parallel tool scheduler keyed off bash-AST read-only flags, an architecture
policy engine with baseline gating, and a much richer telemetry taxonomy. It
also *validates* two a1 deferrals (micro-compaction) and one a1 decision
(per-binary read-only grammars as the evolution of the semantic classifier).
a1 still leads outright on: full compaction, memory/persona/episodes, the
three-leg gate, edit tools, job/roles handoff, and the schedule daemon.

## Tier 1 — port now (high value, clear landing)

1. **Architecture policy engine** — `architecture-policy.yaml` (2740 lines) +
   `scripts/architecture/{policy,resolver,violations,architecture-check,adopt,context}.mjs`
   — modules declared with roots/requires/publicEntrypoints/layers/owner;
   fingerprinted violations (dependency cycles, layer violations,
   `unmanaged-new-file` with a per-entry `reason` exceptions registry);
   **baseline system** (register current debt, gate only the delta via
   `--changed`); the checker is itself meta-tested (9 suites).
   → a1: `cmd/archpolicy` over the Go import graph (`go list -deps`),
   `policy.yaml` + baseline + `make check` gate. **M** — the top meta-candidate;
   baseline+`--changed` makes adoption of 249k LOC feasible day one. [verified]

2. **js REPL tool (node-repl)** — `packages/contracts/src/tools/node-repl.ts` +
   `packages/node-repl-host/src/{server,runtime-bridge}.ts` — one `js` tool:
   `code` + explicit `timeout_ms` (≤120s) + user-facing `title`; **fresh kernel
   per call** (no cross-call state), imports restricted to `node:*` + absolute
   `file://` under the skill root, call ledger. Highest-value new capability
   a1 lacks (a1's `script` is Go/RPC-only).
   → a1: `internal/tools` + daemon child-process under Landlock. **M**. [verified;
   bridge internals inferred]

3. **Superpowers + skill-creator bundled skills** —
   `packages/superpowers-plugin/skills/*` (14 methodology skills:
   writing-plans, executing-plans, test-driven-development,
   systematic-debugging, verification-before-completion,
   dispatching-parallel-agents, subagent-driven-development,
   using-git-worktrees, …) + `packages/skill-creator-plugin/skills/skill-creator/SKILL.md`
   (capture-intent → draft → test-on-evals → revise).
   → a1 bundled skills; a1's SKILL.md format already matches. **S** — quick win;
   skip superpowers' session-start hook injection (a1 has its own preamble). [verified]

4. **Tool contract upgrades** — `packages/contracts/src/tools/json-schema.ts` +
   `edit.ts` — zod→JsonSchema conversion with `semanticBoolean()` (accepts
   "true"/"1"/"yes"/"on"), and **contract-local** `ToolResultBudget` +
   `askOptions` gating per tool.
   → a1: loose boolean coercion + per-tool result-budget/permission hints in
   `tools.Definitions`. **S**. [verified]

5. **Per-binary AST-whitelist bash read-only grammar** —
   `packages/core/src/tool/cmd-readonly/{contract.ts,module.ts,CONTRACT.md}` +
   `docs/bash-tool-ast-permission-semantics.md` — parses each command's AST and
   applies a *strict per-binary grammar whitelist* for read-only qualification
   (`sed` read-only only if the script is solely `p`/`Np` prints; `-i`/`w`/`e`
   reject; dated regression evidence: 49 real-execution scenarios). Emits
   `readOnly` **and** `concurrentSafe` — the second flag feeds the scheduler (#6).
   → a1: evolution of `internal/permission/readonly_classify.go` (AST via
   `mvdan/sh`; same whitelist tables). **L** grammars / **M** architecture.
   [verified — doc embeds dated evidence; treat as current facts]

6. **Dependency-aware parallel tool scheduler** —
   `packages/core/src/tool/scheduler.ts` + `executor/batch-runner.ts` —
   `parallelGroups` from per-call flags (readOnly/destructive/concurrentSafe/
   sideEffectScope), concurrent up to maxConcurrency (default 10). Composes
   with #5's `concurrentSafe`.
   → a1: `internal/agent` executor (currently linear). **M** — structural
   throughput win. [verified; a1-linearity known from session]

7. **`a1 debug`: trace viewer + network capture proxy** —
   `packages/debug/` (README + `server/`) — read-only web viewer over the jsonl
   logs + session DB, plus a local MITM capture proxy (own CA) enabled via
   `ZCODE_HTTP_PROXY` + `ZCODE_AGENT_CA_CERT`, proxy vars derived only inside
   controlled subprocess boundaries. a1's debuglog is write-only.
   → a1: `cmd/a1 debug` + `internal/debuglog`. **M/L** — biggest single
   observability steal. [verified]

8. **Telemetry taxonomy as structured records** —
   `packages/telemetry/src/{agent-metrics,otlp-exporter,model-api-recorder,error-sanitizer}.ts`
   — span taxonomy `agent_turn/agent_step/tool_execution/model_call/model_attempt`;
   per-attempt histograms (`firstContentMs`, `firstProviderEventMs`,
   `stallCount`, `streamMaxIdleMs`); token counters split
   input/output/**reasoning/cache_read/cache_write**; low-cardinality metrics
   vs high-cardinality traces hard boundary; sanitized failure enums
   (`ModelFailureReason`/`ModelTransportKind`/`ModelAttemptFailureStage`).
   → a1: structured debuglog records (no OTel dependency needed) +
   `internal/llm` error taxonomy. **M**. [verified]

9. **Microcompact tier** — `packages/contracts/src/compact/index.ts` +
   `packages/core/src/compact/{microcompact.ts,policy.ts,rounds.ts}` — zero-cost
   tier: `local_tool_result_clear` only, triggered by `time_based` or
   `token_pressure`, **no model call**; preserves last-N-assistant-rounds groups;
   reactive triggers (context_limit/model_downshift/provider_overflow) on the
   full tier; `COMPACT_PROMPT_TOO_LONG_RETRY_MARKER` with bounded retries.
   → a1: `internal/session/compaction`. **M**. [verified]
   **Revises this repo's earlier "deferred micro-compaction" decision** — the
   TODO's red-team asked for demonstrated pain; ZCode ships the tier with two
   trigger types and a reference implementation. (Full compaction stays a1's —
   ZCode's full tier is less elaborate than a1's JEV/evidence pipeline.)

10. **Markdown export sanitizer** —
    `packages/ui/src/v4/conversationShareMarkdown.ts` — export strips local
    images and flags remote-image destinations (visitor-privacy leak prevention).
    → a1: standalone share/export win. **S**. [verified header]

11. **Theme single-writer pattern** — `packages/ui/src/useTheme.ts` — one
    `applyTheme` writer for the root class, subscribers notified *after*
    applying (fixes memoized content stuck in the old palette on system
    switch). → a1 web UI theming. **S/M**. [verified]

12. **Streaming scroll-follow/freeze** —
    `packages/ui/src/ToolCallBlocks/renderers/ExecuteOutput.tsx` — auto-scroll
    while running; records `previousTop` and freezes on user scroll-up, resumes
    after. → a1 web transcript (+ mental model for TUI follow). **S**. [verified]

13. **Compaction as a timeline event** —
    `packages/tui/src/app-compact-timeline.ts` — compaction renders as a typed
    `context_compaction` timeline message with an operationId, not a log line.
    → a1: transcript display of the existing CompactionStarted/Complete events. **S**. [verified]

14. **Bash cwd persistence with boundary reset** —
    `docs/bash-cwd-persistence-plan.md` — fresh shell per call, but wraps as
    `cmd && pwd -P > cwdFile`; on success the runtime's working directory
    updates for the next call; leaves-project-boundary → reset to root with a
    stderr notice. → a1 bash handler. **S** (spot-check a1's current cd
    behavior first). [verified doc; a1 gap inferred]

15. **Generate-then-self-check convention** —
    `packages/design-plugin/` — skill routes request type → writes artifact →
    runs `scripts/design-lint.mjs` reporting every non-token color/font/spacing
    with file/line/nearest token → fix → deliver (74 skeletons + 23 design
    systems as reference). → a1: skill + lint-script convention; prompt-enforced,
    no Go code. **S**. [verified README; lint internals inferred]

16. **"Diagnose → concrete action" skill format** —
    `packages/zcode-guide-plugin/` — 6 diagnosis skills (MCP/skills/commands/
    hooks/plugins/settings) each ending in concrete config-file fixes.
    → a1: bundled skill for its own tool/contract/budget misconfig. **S**. [verified]

## Tier 2 — worth it, bigger

17. **dynamic-workflow, cheapest slice** —
    `packages/dynamic-workflow/src/facade/dts.ts` (model-facing API as an
    embedded `.d.ts` asset — **S**) + virtual-host typecheck
    (`src/compiler/compile.ts`: typecheck → site-table walk → fused
    interpreter → four graph projections + diagnostics; **M**) +
    `dynamic-workflow-runtime/src/{harness,protocol}.ts` NDJSON sandbox bridge
    (parent/child, `__host.*` shim, fire-and-forget create-actor, budget
    snapshots on responses, journal+resume via driver port — protocol.ts header
    is a complete spec; **M**, maps 1:1 onto a1's jobs/handoff/schedule).
    Phase 2 (**L**): schema synthesis (`ask<T>` type args → validated JSON
    schemas) + taint graphs. Port the *pipeline shape*, not the TS-AST transfer
    rules, unless embedding tsc. Specs: `dynamic-workflow/docs/{analysis,execution-engine}.md`.

18. **Stream-retry boundary + prelude buffering** —
    `packages/adapters/src/model/{stream-retry-boundary,streaming-tool-call-assembler,retry-policy,retry-budget,stream-idle-timeout,empty-completion-retry}.ts`
    — buffers mid-stream failures until a *committed* boundary; only prelude
    events released early; partial tool-input discarded on reset; exp backoff
    (2s base, ×2, 60s cap, 10 attempts) + Retry-After jitter cap (+20%, ≤5s).
    Prevents duplicate/garbled tool calls after reconnects.
    → a1 `internal/llm` client. **M**. [a1 gap inferred — session knowledge says
    a1 retries at loop level, not stream-boundary-buffered; spot-check]

19. **Port-injected ToolMetadata** — `packages/core/src/tool/types.ts` — tool
    handlers receive ~30 injected ports (FileSystemPort, ExecutionPort,
    BrowserControlPort, PdfDocumentPort…) instead of package globals.
    → a1: single `Env` interface for facade tools → per-capability unit tests. **M**. [verified]

20. **Typed session event store + stream-recovery anchors** —
    `packages/contracts/src/events/{event-reducer,in-memory-session-event-store,session-retention,stream-recovery.events,session.events}.ts`
    — full agent-loop event taxonomy + reducer + store with retention;
    `StreamRecoveryAnchor` reattaches a disconnected client to a live stream.
    → a1 `internal/session` (web :9001 reconnect). **M**. [verified]

21. **Marketplace/store adapter** — `packages/adapters/src/plugins/{marketplace,official-marketplace}.ts`
    — catalog install: zip+sha256, atomic dir activation, file locks,
    `plugins install/enable/disable/update/uninstall --scope user|project`,
    `plugins validate`; data under `~/.zcode/cli/plugins/`. Read
    `packages/plugin-api/src/CONTRACT.md` first (types-only extension API:
    contract/manifest/module/protocol-v4/sessions).
    → a1 `internal/plugins/` — needs a1's plugin format first. **M–L**. [verified headers; listing schema inferred]

22. **Office plugins — pdf text extraction first** —
    `packages/{pdf,spreadsheets,presentations,documents}-plugin/` +
    `packages/office-runtime/{CONTRACT.md,contract.ts,kinds.ts,domain/,adapters/}`
    (shared document-operations contract, kind/profile dispatch);
    `contracts/src/tools/read-pdf.ts` + `PdfDocumentPort` prove pdf extraction
    is first-class. → a1 `internal/office`. **L**. [inferred — read
    office-runtime/CONTRACT.md + kinds.ts before committing]

23. **Formal-proof behavior enumerator as a Go test** —
    `packages/formal-proof/src/model.ts` (918 lines) — pure model over context
    axes × user candidates → `buildTraceTree` → `evaluate` (allow/reject/
    enqueue/choice/**undefined**/bug) → stats; every context×candidate combo
    gets an explicit decision or is flagged.
    → a1: define axes (session phase × gate decision × contract state × queue
    state) in a table-driven Go test; unresolved cells fail the build. Skip
    the d3 UI. **M**. [verified structure]

24. **Pre-push contract + affected tests + stale-doc-phrases** —
    `docs/testing/{pre-push-hook,unit-test-quality}.md`, `scripts/{check-stale-doc-phrases,run-affected-engineering-tests}.mjs`,
    `scripts/engineering-test-files.json` — push gated by worktree cleanliness →
    lint → stale-doc-phrase registry → schema contract → arch meta-tests +
    changed-only arch check → affected tests; "skipped ≠ passed".
    → a1: `make check` composite + affected-selection via `go list` + stale-phrase
    registry (a1's AGENTS.md will drift similarly). **S–M**. [verified scripts; mapping inferred]

25. **Spec-first workflow + mechanical enforcement** — root `AGENTS.md` +
    `apps/zcode-cli/AGENTS.md` + `packages/services/AGENTS.md` (layered: root
    rules → per-package supplements, e.g. logging-level table keyed to failure
    purpose); "update the spec before changing behavior"; policy exceptions must
    cite a spec section. → a1: root AGENTS.md rule (**S**) + check script failing
    behavior-file changes without a matching docs/** spec (**M**). [inferred —
    read root AGENTS.md for exact wording]

26. **Session sharing** — `packages/ui/src/ConversationSharePermissionPicker.tsx`
    (private | link-viewer | link-editor), `share-ui` (1 file re-exporting the
    read-only timeline — "same components, no package boundary" trick),
    `web-share/` landing page + confirmation dock. → a1 web UI + share backend.
    **L** (sanitizer #10 lands first). [verified picker + re-export]

27. **Tool-call renderer registry + summary rows** —
    `packages/ui/src/ToolCallBlocks/` (`resolveRenderer.ts`, `ToolSummaryRow.tsx`,
    ~30 specialized renderers, progress indicator) — one collapsible row per tool
    call, expand for detail. → a1 web transcript mapper + Go TUI transcript. **M**. [verified]

28. **Patch diff viewer with line selection** —
    `packages/ui/src/components/ui/diff-viewer.tsx` + `DiffsWorkerPoolProvider` +
    `EditInlineDiffContent.tsx` — `@pierre/diffs` wrapper, worker-pooled
    computation, `selectedLines` ranges (start/end, side) so tool results can
    reference exact changed lines; two-tier UX (inline preview in the tool row,
    full viewer on demand). → a1 web UI + TUI edit echo. **M/L**. [verified headers; worker pool inferred]

29. **Turn machine with mid-turn steering** —
    `packages/core/src/agent/{turn-machine,turn-state}.ts` — explicit phase
    state machine (`canTransitionTo` guards) + `queuePendingInput`/
    `drainPendingInputs` (contracts: `TurnSteerCommandKind`,
    `TurnSteerDeliveryMode`). → a1 `internal/agent` — big refactor; only if
    steering/observability motivates it (a1 already has steer injection). **L**. [verified]

30. **Provider config/resolution split from wire** — `packages/provider/src`
    (config-overlay, registry, resolver, model-selection-config with
    `source: "configured-default" | "registry-fallback"`) vs `provider-node`
    (codec, runtime paths, builtin-provider sync). → a1 `internal/llm` config
    layer. **M**. [inferred — wire path not found in these packages; grep the
    agent runtime for the HTTP/streaming client]

31. **Workspace hook trust admission** —
    `packages/core/src/hooks/workspace-hook-trust-*.ts` +
    `contracts/src/hooks/workspace-hook-trust-store.ts` — per-workspace bundle
    digest + `securityRevision`, persisted trust records with corrupt-store
    recovery, review flow, runtime admission checks, telemetry.
    → a1: only if/when hooks become workspace-configurable (PXB is internal). **L**. [verified file list]

32. **Searchable, scoped settings** — `packages/ui/src/settings/` (40+ files:
    sections, `settings-search/`, `settings-scope/` global-vs-workspace,
    `settings-sync/`, dirty-state + validation + localized-title helpers).
    → a1 preact settings editor: search + scope indicators + dirty/validation
    template. **M**. [inferred internals from dir/file names]

33. **Transport resync frames** —
    `packages/ui/src/v4/agentConversationTransport.ts` —
    `TopicFrameDeliveryKind`, `TopicFrameAssembler`, `ConversationResyncParams`,
    `PROTOCOL_V4_LIMITS`: streaming designed for reconnect/resync.
    → a1 web transport if the :9001 WS ever drops. **M**. [inferred — header only]

34. **Mobile simulator MCP wrappers** — `packages/{ios-simulator,android-emulator}-plugin/`
    (plugin.json + skill + slash command + stdio MCP server) + `swift-bridge`.
    → a1: simctl/adb wrappers — only if a1 grows an MCP-client path to plugin
    servers. **M**. [verified READMEs; bridge contents inferred]

35. **Image-search capability split** — `packages/image-search-plugin/` —
    search deliberately split out of the office plugins so doc-generation stays
    auth-free; HTTP MCP server, namespaced tool name.
    → a1: search as its own facade capability + provider adapter (Bing/Google/
    Tavily). **S**. [verified README]

## Tier 3 — monitor / niche

- Registry alias layer + conflict rejection (`core/src/tool/registry.ts`) — only if a1 adds tool aliasing.
- Typed i18n copy tree (`packages/i18n` — `ZCodeCopy` as per-locale function interfaces, env locale detection) — if a1 ever localizes.
- plugin-creator meta-skill (`packages/plugin-creator-plugin/`) — after a1 has a plugin format; port the manifest spec doc even if the flow changes.
- zcode-site-plugin — only if a1 gains a deploy surface. [inferred]
- knip-equivalent unused-dep/export gating (`knip.json`) — a1's `deadcode` tooling likely suffices; the declared-ignore-list pattern is the transferable bit.
- Virtual clipboard / desktop notifications / global hotkeys (`packages/desktop/src/main/`) — a1 has no desktop shell; notifications via web Notifications API when relevant.
- Services inventory (`packages/services/src/` ~70 subsystems: data-sync domain splits, telemetry local/remote, oauth/credential, subagents, voice-input) — free reference if a1 grows sync/telemetry services; the debug-level discipline in `services/AGENTS.md` is directly portable to debuglog now.
- Unified-distribution spec format (`specs/zcode-unified-distribution.md` — single launcher forwarding to TUI or `--web` server) — imitate the spec's "ownership and boundaries" sections, not the code.

## Do NOT port

- **a1 leads outright** (only port if ZCode proves clearly better in use): full
  compaction engine, memory/persona/episodes, three-leg gating (but see #5 —
  the AST grammar is an *upgrade* of the classifier, not a replacement of the gate),
  edit tools (regex/append/CRLF/read-guard), job/roles handoff, schedule daemon,
  browser daemon (single-runtime is enough; multi-runtime selection is not worth it).
- **ZCode-specific:** provider accounts/routing/edition gating
  (`adapters/src/model/{offpeak-retry,official-coding-plan-gateway,endpoint-routing-*}`),
  `bootstrap/zcode-protocol*` wire protocol, desktop IAB/extension bootstrap
  scripts, SEA seed paths, plugin-cache copying.
- **CUA** (`packages/zcode-cua*`) — runtime is a fail-closed stub in the open
  build; only the broker protocol exists. Not portable as-is.
- **Removed on purpose:** `js_reset` / `js_add_node_module_dir` (removed
  2026-09-18; fresh-kernel model supersedes). Don't resurrect.
- Superpowers' session-start hook injection (`hooks/hooks.json`, cursor
  variant) — a1 has its own bootstrap/nudge mechanisms.
- `official-marketplace.ts` CDN/bundled partition merge — until a1 has a real CDN.
- The 2740-line policy exceptions registry *content* — a1 starts its own small registry.
- formal-proof's d3/vite UI — replace with a Go test + plain report.
- The taint-fixpoint analyzer as a Go rewrite — TS-AST-specific; port the
  pipeline shape unless embedding tsc.
- `skills-lock.json` (GitHub-source + computedHash skill pinning) — a1 doesn't
  ship skills as assets.
- `packages/client` web-remote-control relay, `provider-node` builtin-provider
  download machinery — distribution-specific.
- ZCode's bundled-vs-plugin skill discovery quirks (`.zcode/skills` override
  semantics) — a1's skill dirs differ.

## Meta-ideas (adopt, not port)

- **Architecture policy + baseline + `--changed` + meta-tests of the checker** —
  the enforcement shape for a1's boundaries (candidate #1 is its Go port).
- **Spec-first workflow with layered AGENTS.md** — root rules → per-package
  supplements; exceptions must cite a spec section.
- **Formal-proof enumeration as test discipline** — every context×candidate
  cell gets an explicit decision or fails the build (#23).
- **Stale-doc-phrases registry** — retired wording fails the build (#24).
- **"Gate bypass ≠ permission bypass"** — CLI may skip *confirmation gates*
  (workflow tools) but never persists allow rules from them
  (`tui/src/app-permission.ts` doctrine).
- **"Context must have exactly one construction point"** — permission
  re-check after hook-modified input (`core/src/tool/executor/permission-input-recheck.ts`;
  a1's readguard already embodies this for edits — extend the pattern to any
  future input-rewriting hook: **S**).
- **Dated regression evidence in docs** — ZCode's bash-AST doc cites 49
  real-execution scenarios with dates; treat such docs as current facts.

## Verification status & grep pointers

- All six passes ran at ~7 tool calls; **[inferred]** items above carry pointers:
  office ops (`office-runtime/CONTRACT.md`, `kinds.ts`), plugin-api capabilities
  (`plugin-api/src/CONTRACT.md`), transport frames (`TopicFrameDeliveryKind`),
  settings-search internals, swift-bridge contents, design-lint.mjs,
  marketplace listing schema (`@zcode/contracts` PluginStoreListing),
  provider wire path (grep agent runtime for the HTTP/streaming client),
  superpowers individual SKILL.md bodies, AGENTS.md spec-first exact wording.
- a1-gap claims spot-checked by the parent session: no microcompact tier (known
  — single-tier compaction), no parallel scheduler (known — linear executor),
  stream-retry boundary (a1 retries at loop level; adapter-level prelude
  buffering absent — confirm before porting #18), bash cwd persistence (check
  a1's bash handler cd behavior before #14).

## Implementation reading list (in order, for the first ports)

1. `zcode-cli/docs/bash-tool-ast-permission-semantics.md` (dated evidence; the
   per-binary grammar tables) → #5.
2. `packages/core/src/tool/{scheduler.ts,executor/batch-runner.ts}` → #6.
3. `packages/core/src/compact/microcompact.ts` + `packages/contracts/src/compact/index.ts`
   (trigger enums) → #9.
4. `scripts/architecture/{policy,violations}.mjs` + `architecture-policy.yaml`
   head → #1.
5. `packages/contracts/src/tools/node-repl.ts` + `node-repl-host/src/server.ts` → #2.
6. `packages/dynamic-workflow/docs/{analysis,execution-engine}.md` → #17.
7. `packages/telemetry/src/agent-metrics.ts` + `error-sanitizer.ts` → #8.
8. `packages/debug/README.md` + `server/` → #7.