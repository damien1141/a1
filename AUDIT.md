# AUDIT — Claude Code → a1 porting audit

Date: 2026-12-12. Sources: `~/Documents/Code/claude-code` (leaked source, 2026-03-31, ~513k LOC TS/Bun) vs `a1` (~249k LOC Go). Method: three parallel audits (claude-code tools, claude-code systems, a1 inventory) plus targeted verification reads. Items cite exact paths so each can be re-checked cheaply.

## Caveat: the leak has holes

14 of claude-code's 57 tool dirs are **null stubs** — "not included in the leaked source": `SnipTool`, `VerifyPlanExecutionTool`, `TerminalCaptureTool`, `WebBrowserTool`, `WorkflowTool`, `MonitorTool`, `ListPeersTool`, `PushNotificationTool`, `SendUserFileTool`, `SubscribePRTool`, `SuggestBackgroundPRTool`, `TungstenTool`, `CtxInspectTool`, `OverflowTestTool` (`TaskOutputTool` is a name constant only). Nothing recoverable there — don't plan ports against them. Some hook/permission schemas below are marked **[inferred]** (docs + file naming, not source-read).

> **Port status:** #3 (read-before-edit) + #4 (edit coaching) ported 2026-12-12 —
> `internal/agent/readguard.go` + executor/script seams + tests. Same day: the edit
> tool gained regex mode, append mode, and CRLF fidelity (sed-fidelity pass), which
> deprioritizes #8. #1 (read-only bash classifier) ported 2026-12-12 —
> `internal/permission/readonly_classify.go`. #5 (compaction rails) ported
> 2026-12-12 as a breaker + palette toggle + overflow hint; the effective-window
> formula and graduated warning tiers were rejected as redundant against a1's
> valve/invariants/recovery-halving layers (reasoning in TODO.md). #6
> (micro-compaction) deferred: tool results are already budgeted; revisit with
> evidence of between-compaction pain. Next: nothing queued — #8 is the only
> remaining candidate, defense-in-depth only.

## Verdict

a1 is not behind claude-code on the things that matter — it's ahead on tool collapse (≤15 registered vs 57), permission depth (JEV risk scoring, trajectory limits, APPA per-mode git), sub-agent structure (handoff.json, role confinement), and memory (memstore/persona/episodes vs CC's CLAUDE.md + memdir). What CC genuinely has that a1 lacks, in rough value order:

1. **Semantic bash intelligence** — read-only command classification, sed-as-edit detection, destructive-command warnings. a1's gate is regex lists + ML scoring; CC's is per-command *semantics*.
2. **A hook engine** — user-scriptable gating at every lifecycle event with a JSON control protocol. a1's PXB extensions are the closest thing but are subprocess tools, not gate interventions.
3. **Compaction safety rails** — circuit breaker on repeated failures, graduated pre-compact warnings, micro-compaction (trim without an LLM turn). a1 has compaction (`internal/session/compaction/`) but no breaker, no warning tier, and the `PreviousPreserveData` wiring is an open TODO there.
4. **Edit discipline invariants** — hard read-before-edit gate; minimal-uniqueness prompt coaching.
5. **Plan mode as a first-class state machine** with a signal-style approval tool.
6. **Worktree isolation for parallel work** — directly useful for a1's job fleet.

Everything below is a port candidate, ranked. "a1 lands" names the package where it should live.

---

## Tier 1 — cheap wins (hours each, no architecture risk)

### 1. Read-only bash classifier
- **CC:** `src/tools/BashTool/readOnlyValidation.ts` (+ `bashPermissions.ts`, `bashSecurity.ts`, `commandSemantics.ts`; PowerShell twin identical in shape). Classifies a command as read-only from its parsed semantics → auto-passes the permission gate instead of prompting.
- **a1 lands:** `internal/permission` next to `defaults.go` (the `defaultBashAllow` regex list) and `risk.go`.
- **Why:** a1 already has an allow-list; a semantic classifier is the upgrade from "regex says `^git status` is safe" to "this pipeline is read-only therefore safe". Kills prompt fatigue, which is the #1 daily friction.
- **Note:** a1's JEV risk scoring (`risk_jev.go`) may already cover part of this — verify before building; if so, port the *taxonomy* (which commands count as read-only), not the mechanism.

### 2. Destructive-command warning tier
- **CC:** `src/tools/BashTool/destructiveCommandWarning.ts` (warns on `rm -rf` etc. before execution) + `src/utils/permissions/dangerousPatterns.ts` (on auto-mode entry, **strips** allow-rules for code-execution entry points — `Bash(python:*)`, `Bash(node:*)`, package runners — because they bypass the classifier).
- **a1 lands:** permission gate (a third effect between allow and deny: warn) + rule-stripping on mode change.
- **Why:** a1's gate is binary allow/deny (+ask). A warn tier and the "your allow-rules are dangerous in auto mode" insight are both cheap and directly protect the unattended/daemon runs a1 does that CC doesn't.

### 3. Read-before-edit enforcement
- **CC:** `FileEditTool` prompt + code: "You must use FileRead at least once in the conversation before editing. This tool will error if you attempt an edit without reading" — enforced in code, not just prompt.
- **a1 lands:** `internal/tools/edittool` (and `writetool` for the write-over case).
- **Why:** confirmed absent in a1 (grep found no such invariant). Cheap state per file-path; stops blind edits — the most common agent mistake class.

### 4. Edit prompt coaching
- **CC:** `FileEditTool` prompt adds "use the smallest old_string that's clearly unique — usually 2-4 adjacent lines, avoid 10+ lines of context" (for `USER_TYPE==='ant'`); plus compact line-prefix file display (`isCompactLinePrefixEnabled()`, `src/utils/file.ts`).
- **a1 lands:** `edittool` prompt text; the compact-prefix idea maps onto a1's `read` output rendering (`internal/components`).
- **Why:** a1's edit docs say "match on old_str/new_str literally" but nothing about *minimal* uniqueness. Measurable reliability win for near-zero cost.

### 5. Compaction circuit breaker + graduated warnings
- **CC:** `src/services/compact/autoCompact.ts` — effective window = ctxWindow − min(maxOutputTokens, 20K); fire at effectiveWindow − 13K (`AUTOCOMPACT_BUFFER_TOKENS`); **circuit breaker: `consecutiveFailures ≥ 3` stops retrying** (comment: 1,279 sessions with 50+ failures wasted ~250K API calls/day), keyed per `turnId`, reset on success. Plus `compactWarningHook.ts`/`compactWarningState.ts`: warning UX at a 20K buffer before the cliff.
- **a1 lands:** `internal/session/compaction/` (confirmed: no breaker, no warning tier exists there today).
- **Why:** a1 compacts via LLM/JEV modes and can fail repeatedly on a marginal window — same failure mode CC documented. The math (13K buffer, 3-failure cap) is directly liftable.

### 6. Micro-compaction (trim without a summary turn)
- **CC:** `src/services/compact/microCompact.ts` + `apiMicrocompact.ts` + `timeBasedMCConfig.ts` — tool-result-level trimming with **no LLM call**, gated on timing. The secret sauce for long sessions between full compactions.
- **a1 lands:** `internal/session/compaction/` — **read `cut.go` first**; a1's mid-turn cut may already cover part of this. If not, this is the highest-value context item after #5.
- **Why:** full compaction costs an LLM turn and loses fidelity; micro-compact keeps sessions alive cheaper.

### 7. Post-compaction cleanup contract
- **CC:** `postCompactCleanup.ts`, `promptCacheBreakDetection.ts`, `setLastSummarizedMessageId` — a defined reset state after compaction (cache-break notification, summarized-id tracking, UI boundary message).
- **a1 lands:** `internal/session/compaction/` — a1 already has the same wound: `compact.go` carries `// TODO: wire into Compact / AppendCompaction so hook preserveData survives across compaction rounds (currently collected but unused)`.
- **Why:** porting #5/#6 without this leaves compaction state half-wired. Do them together.

### 8. sed-as-edit detection
- **CC:** `src/tools/BashTool/sedEditParser.ts` + `sedValidation.ts` — parses `sed` invocations in bash commands and, when a sed is really a file edit, routes it to edit semantics: edit-style permissions and diff display instead of raw bash.
- **a1 lands:** `internal/tools/bashtool` (pre-gate analysis) feeding `internal/permission`.
- **Why:** unique magic, no a1 equivalent, and a1's `script` tool makes sed-via-python common enough to matter. Models that reach for sed in bash currently bypass every edit discipline in #3/#4.
- **Status 2026-12-12: deprioritized.** The edit tool gained regex mode + append mode + CRLF fidelity — the main reasons to escape to sed are gone. Kept queued as defense-in-depth: bash-side sed still bypasses the #3 guard.

### 9. Sleep tool as a primitive
- **CC:** `src/tools/SleepTool` (19 LOC) — concurrent-safe sleep that doesn't hold a shell process, preferred over `Bash(sleep)`; pairs with a `<tick>` check-in convention where idle agents look for useful work.
- **a1 lands:** small tool or built-in action in the tool loop.
- **Why:** trivial, and a1's schedule daemon + wake-ups make idle-wait behavior more relevant than CC's.

---

## Tier 2 — structural (days–weeks each)

### 10. Hook engine with JSON control protocol  *(biggest single port)*
- **CC:** `src/utils/hooks.ts` + `src/utils/hooks/hooksConfigManager.ts` + `src/plugins/loadPluginHooks.ts`. Events: `PreToolUse`, `PostToolUse`, `UserPromptSubmit`, `Notification`, `Stop`, `SubagentStop`, `PreCompact`, `SessionStart`, `SessionEnd` **[inferred from docs; grep-verified the event names exist in `utils/`]**. Configured in settings as event → matcher+command entries; hook stdout parsed as JSON (`hookSpecificOutput`: `permissionDecision: allow|deny|ask`, `additionalContext`); exit code 2 = blocking error fed back to the model.
- **a1 lands:** the tool loop — AGENTS.md fixes it as `ExtensionPre → Gate/Ask → Run → ExtensionPost`. Hooks slot in as a *user-scriptable* layer inside Gate (PreToolUse can veto/rewrite) and Post (PostToolUse can annotate/block-continue). `SubagentStop` needs `internal/job`.
- **Why:** PXB extensions are subprocess *tools*; hooks are gate *interventions* with a machine-readable control protocol. This is the missing piece for "let my own scripts police the agent" without writing Go.

### 11. Declarative permission rule DSL + modes
- **CC:** `src/utils/permissions/permissionRuleParser.ts` + `PermissionRule.ts` — rules are `{toolName, ruleContent, behavior: allow|deny|ask, source}`, e.g. `Bash(git commit:*)`, `Read(./.env)`; evaluated deny → ask → allow; layered sources (user/project/local/enterprise managed + `remoteManagedSettings`/`settingsSync`); modes `default | plan | acceptEdits | bypassPermissions` (`PermissionMode.ts`, `getNextPermissionMode.ts`, plus `bypassPermissionsKillswitch.ts` and `permissionExplainer.ts` — an explainer that tells the *model* why it was denied).
- **a1 lands:** `internal/permission` on top of the existing regex lists + JEV. Port the *grammar and layering*, not the engine.
- **Why:** a1's rules are code-shaped; CC's are user-codifiable trust. The `permissionExplainer` idea (denials explained back to the model so it adapts) is worth stealing regardless.

### 12. Plan mode as file + signal approval tool
- **CC:** `EnterPlanModeTool` / `ExitPlanModeTool` — the plan is **written to a plan file; the exit tool takes no plan content** and just signals readiness (prevents plan duplication between prompt and file). Prompt hard-gates usage: implementation planning only; ambiguity resolved via AskUserQuestion *before*; explicit "do NOT use AskUserQuestion to ask 'is this plan okay?' — that's what THIS tool does".
- **a1 lands:** new plan-mode state in the TUI controller + a signal tool; pairs naturally with a1's existing `contract`/evidence machinery (`internal/permission/contract.go`, `internal/evidence/`).
- **Why:** a1 has contracts for done-criteria but no plan-then-approve *mode*. CC's discipline (questions before, signal for approval, never both) is the magic.

### 13. Worktree isolation for parallel jobs
- **CC:** `EnterWorktreeTool` / `ExitWorktreeTool` — git worktree under `.claude/worktrees/` on a new branch off HEAD; **outside a git repo, delegates to configurable `WorktreeCreate`/`WorktreeRemove` hooks** (VCS-agnostic); exit with `action: keep|remove`, and `remove` **refuses when uncommitted changes/commits exist unless `discard_changes:true`**, listing the changes first; clears CWD-dependent caches on exit; handles attached tmux sessions.
- **a1 lands:** `internal/job` — worker jobs currently share the parent workspace; per-job worktrees make parallel workers actually parallel.
- **Why:** the discard-guard + cache-clearing details are the part people forget; CC solved it.

### 14. Rewind / checkpoints
- **CC:** `src/commands/rewind/` + `useFileHistorySnapshotInit.ts` — restore conversation *and* files to a checkpoint; file-history snapshots taken automatically.
- **a1 lands:** `internal/session` (conversation rewind) + existing `internal/snapshot/` (git side already there).
- **Why:** a1 has git snapshots but no "undo the last 5 turns" UX. With compaction in the picture, rewind is the safety net that makes aggressive compaction acceptable.

### 15. Unified task lifecycle
- **CC:** `src/tasks/types.ts` + `stopTask.ts` + `pillLabel.ts` — one discriminated union for LocalShellTask (bg bash with output polling), LocalAgentTask, RemoteAgentTask, MonitorMcpTask, InProcessTeammateTask, DreamTask, with a common stop/monitor path and UI status pills.
- **a1 lands:** `internal/job` — a1's jobs are already the LocalAgentTask slice; this is a refactor toward the union + unified stop, plus a background-bash-with-output-polling task type (a1's `bash` background mode is close).
- **Why:** not a new feature — a structural cleanup that makes #16/#17 possible.

### 16. Deferred-tool registry (generalized tool search)
- **CC:** `ToolSearchTool` (593 LOC) + `src/utils/toolSearch.ts` — MCP tools are **always deferred** (no schema in prompt); built-ins can opt in via `shouldDefer`; `alwaysLoad` via `_meta['anthropic/alwaysLoad']` opts out; the model loads schemas on demand via `tool_search` with `select:Read,Edit,Grep`, keyword queries, or `+slack send` (require-in-name + rank).
- **a1 lands:** MCP stays meta-tool-only per AGENTS.md (CC's approach and a1's are the same idea, differently packaged — a1's is fine). The portable part is the *registry pattern*: if a1's registered-tool count grows past ~15, defer schemas the same way.
- **Why:** low priority while a1 stays lean; the trigger is tool-surface growth, not today.

### 17. MCP output collapse
- **CC:** `src/tools/MCPTool/classifyForCollapse.ts` — heuristic that collapses noisy MCP responses before they hit context.
- **a1 lands:** `internal/mcp` / `mcptool` result path.
- **Why:** a1 already filters MCP schemas; this filters MCP *output*, which is the louder half.

### 18. Config tool with settings allowlist
- **CC:** `ConfigTool` (772 LOC) + `supportedSettings.ts` — the model can inspect/modify settings **only through an enumerated allowlist**, never arbitrary file writes.
- **a1 lands:** new small tool (or a mode of the existing permission/config surface); a1's settings live in `~/.a1/config.yaml` + the web SPA.
- **Why:** "let the agent fix its own config, but only these keys" — pairs with a1's self-config history (the `a1 mcp add` port).

### 19. Git-operation telemetry
- **CC:** `src/tools/shared/gitOperationTracking.ts` — shell-agnostic regexes that tolerate git global opts (`git -c key=val commit`), parse PR numbers out of stdout URLs (`github.com/{owner}/{repo}/pull/{n}`), fire lifecycle counters for commit/push/PR.
- **a1 lands:** `internal/usage` / job tracking.
- **Why:** drop-in, and a1's `git` facade already knows when it commits — this extends tracking to raw-bash commits.

### 20. Remote approval bridge
- **CC:** `src/bridge/` (25+ files) — JWT device pairing (`trustedDevice.ts`, `jwtUtils.ts`), WS/poll transport (`replBridge.ts`, `capacityWake.ts`, `flushGate.ts`), inbound message+attachment injection, and **permission callbacks forwarded to a remote approver** (`bridgePermissionCallbacks.ts`). Also `src/remote/` (remote session lifecycle) and `src/ssh/` (host sessions over SSH).
- **a1 lands:** `internal/webserver` + `internal/ws` + dashboard — a1 already serves a SPA and has Discord/Matrix bridges; the delta is *approving permission gates from the phone*.
- **Why:** a1 runs unattended (daemon, schedule wake-ups) — gates that block at 3am are dead gates unless they're pushable.

---

## Tier 3 — delight & later

### 21. Companion sprite (buddy)
`src/buddy/` — tamagotchi companion beside the input box: seeded PRNG (`mulberry32` over a hash of user+session), species/hat/rarity rolls (`RARITY_WEIGHTS`), speech bubbles that answer when addressed by name, driven by task events (`useBuddyNotification.tsx`). System-prompt integration is one attachment type (`companionIntroAttachment`). Pure delight; cheap; very a1 (the harness already has personalities).

### 22. Idle memory consolidation (DreamTask)
`src/tasks/DreamTask/` + `src/services/autoDream/` — background "dreaming" during idle: memory consolidation while nothing is asked. a1 has wake-ups (`internal/schedule`) + memstore; an idle-consolidation wake-up is the same shape. Also relevant: CC's `services/extractMemories/` (durable-fact extraction) and `memdir/` (age-based relevance scoring, `findRelevantMemories.ts`, team-scoped memory paths) — a1's episode/memstore machinery already covers most of this; port the *age scoring* idea if memory recall quality matters.

### 23. Keybinding schema + vim
`src/keybindings/` — declarative, validated, user-overridable keymaps with `reservedShortcuts.ts` protection (`schema.ts`, `parser.ts`, `resolver.ts`, `validate.ts`). `src/vim/` — full modal editing as a composable state machine (motions × operators × text objects). Only if the TUI input story matures; a1's TUI is controller-based and would need an input-layer refactor first.

### 24. MCP-delivered skills
`src/skills/mcpSkillBuilders.ts` — MCP servers can publish/build skills. a1's skills are already SKILL.md-with-frontmatter (same format as CC, triggers in metadata), and skillstats exists; the delta is letting an MCP server contribute skills through the meta-tool contract.

### 25. Feature flags + kill-switched telemetry
`src/services/analytics/growthbook.ts` + `sinkKillswitch.ts` + `feature()` gating everywhere — every new behavior behind a flag with a remote kill-switch. a1 has `internal/telemetry` + `internal/usage`; the discipline (ship dark, kill remotely) is the port.

### 26. LSP tool
`src/tools/LSPTool` (1,778 LOC: `schemas.ts`, `formatters.ts`, `symbolContext.ts`) — LSP-op-based code intelligence as a model tool. a1 covers much of this with `diagnostics` (compiler-level), `graph`, and `code`; port only if symbol-level navigation proves missing in practice.

### 27. Easter eggs
`commands/thinkback/` ("Your Claude Code Year in Review" — Spotify-Wrapped for sessions), `commands/stickers/` (order merch). Cheap morale; a1 has the usage data to do a year-in-review honestly.

---

## Do NOT port

- **The 57-tool sprawl.** a1 deliberately collapsed 45+ packages to ~20 registered with facade tools (`code`, `search`, `context`, `git`) — rationale in `internal/tools/tools.go` comments and `doc/tool-audit.md`. CC's per-tool granularity is what a1 moved away from.
- **Full tool schemas on the model.** a1's MCP meta-tool contract (`mcp_list`/`mcp_inspect`/`mcp_call`) is AGENTS.md law and is *better* than CC's schema-on-prompt for large MCP fleets.
- **The 14 stub tools** (see caveat) — nothing to port, only names.
- **PowerShell twin** — 7,829 LOC of Windows surface; a1 is Go-first Linux/macOS. Revisit only if Windows becomes a target.
- **Plugin marketplace** — CC's plugin system (commands+skills+agents+hooks+MCP from one manifest) overlaps a1's PXB extensions + `a1 plugin`. Different architecture, don't duplicate.
- **moreright** — external-build stub only (`src/moreright/useMoreRight.tsx`: "the real hook is internal only"); purpose not recoverable from the leak.
- **CLAUDE.md memory hierarchy** — a1's memstore/persona/episodes + vector search already exceed it.
- **CC's compaction *engine*** — a1's (`internal/session/compaction/`, with JEV selection, evidence ledger, file-ops tracking, templates) is more elaborate than CC's. Port the *rails* (#5–#7), not the engine.

## Implementation reading list (when a port starts)

Big-five detail the audits could not fully reach: `src/tools/FileEditTool/utils.ts` (fuzzy-match/whitespace normalization), `src/tools/FileReadTool/limits.ts` (cap values + truncation message style), `src/tools/BashTool/prompt.ts` + `readOnlyValidation.ts` (classifier taxonomy), `src/tools/GrepTool/GrepTool.ts` (output truncation), `src/services/compact/compact.ts` + `prompt.ts` (summarization prompt + `CompactionResult` shape), `src/tasks/types.ts` + `stopTask.ts` (job lifecycle), `src/utils/permissions/permissionSetup.ts` (auto-mode rule stripping).

## Verification status

- **Verified from source:** compaction constants/thresholds/breaker rationale (autoCompact.ts read), permission rule schema (PermissionRule.ts read), dangerous-pattern stripping (dangerousPatterns.ts read), ToolSearch deferral rules (prompt.ts read), coordinator mode, buddy PRNG, brief-tool prompt, worktree/sed/destructive-warning mechanics (file lists + heads), a1 inventory (listings + AGENTS.md + targeted greps).
- **[inferred]:** hook event list + JSON protocol shape (engine file located at `utils/hooks.ts`, schema not read), settings layering order, skill frontmatter details, CC plugin contribution list.
- **a1 gaps confirmed by grep:** no read-before-edit invariant; no compaction circuit breaker/warning tier; `PreviousPreserveData` compaction TODO open.