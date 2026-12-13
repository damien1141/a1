# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/).

This project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Fixed
- **Flaky bridge test hardened, not weakened.** TestBridgeReplyChunksLongAnswers
  failed ~1-in-2 full-suite runs under parallel load: the done→finishTurn→
  fetch→2×POST chain stretched past its 10s Eventually window on goroutine
  starvation (raced out by elimination: per-test state isolation, mutexed
  sent(), no seen-cursor race, 429 retries — no product bug found). The
  window is now 30s with the assertion byte-identical (exactly two chunks,
  byte-exact round trip), and failures are self-diagnosing: the bridge log
  is captured and the send count is reported, so the next occurrence names
  its cause instead of staying mysterious. Verified 5/5 in isolation and
  green in the full suite.
- **Crash-window resume integrity.** The engine persists an assistant
  message before its tool results; a crash inside that window left dangling
  tool calls in the session tree, and the resumed session sent history the
  provider rejects (every tool_use needs its tool_result) — unresumable
  until manual surgery. BuildContext now repairs the projection: a synthetic
  result ("the harness was interrupted before this tool call completed…
  re-run the tool if you still need it") is emitted right after the dangling
  assistant — the only wire-safe position. The append-only tree is never
  mutated; every build emits exactly one synthetic per dangling call.
  Credited to Crush's first-class interrupted-tool-call state and
  Turnstone's ledger trichotomy (an unfinished dispatch is "unknown", never
  silently absent).

### Fixed
- **Compaction preserveData carry-forward.** `compact.go` collected the
  previous round's `PreserveData` into the preparation but nothing
  consumed it — the new `CompactionEntry` silently dropped it. Both
  success returns (main + jev-mode) now carry it forward: whatever a
  producer wrote in an earlier round survives every subsequent round.
  The collection side was already wired; the consumer side was missing.
  2 tests (carry-forward + absent-stays-nil).
- **Last bridge flake hardened.** `TestBridgeTypingFollowsTurns` — the
  EndTyping window was still 5s while its ReplyChunks sibling had been
  widened to 30s: same load-starvation family. Widened to 30s +
  captured bridge logs dumped inline on failure (self-diagnosing,
  same pattern). The suite now has zero known-flaky tests.

### Added
- **Dark Frosted web palette (user request).** A new web UI theme — the
  "Awesthetic Pro - Dark Frosted" palette (#0F0F11 frosted ground,
  #8AB4F8 accent blue, gold/teal/mauve bridges) rendered as futuristic
  glassmorphism: translucent panels with backdrop blur, rounded
  rectangles as the default shape language, and two tasteful circles (an
  ambient top-right orb + circular personas). It is a SECOND dimension
  from light/dark: `web.palette: frosted` in config.yaml (PUT
  /api/palette), stamped onto the served document's <html> tag
  (`data-palette`) so the first paint is right in every browser — same
  rulings as the theme button (config = source of truth, localStorage =
  cache, cross-tab sync, CSRF-guarded write). The classic themes stay as
  options (sidebar snowflake toggle + Settings picker; "classic" clears
  the key). The drift tests earned their keep on day one: schema.json
  and the OpenAPI spec both regenerated for the new field/route.
  4 Go tests + live stamp verification.
- **Per-directory persona memory.** Switching (or creating) a persona in
  a working directory now records it (`~/.a1/personas/dir-active.json`,
  beside the registry); loading into that directory brings the persona
  back — `GET /api/personas/active` and the fresh-engine adoption path
  resolve per-directory record first, global registry second, default
  last. The girlfriend stays in her directory, the workhorse in his.
  Precedence is per-directory > global > default; a record naming a
  deleted persona falls back to global; a corrupt record falls back to
  empty rather than breaking switching. The config's dead
  `personas.active` field is superseded by this (it was parsed but never
  written or applied). 5 test suites incl. the full handler loop.
- **Session memory ledger (Crush #3, the big bet).** `internal/ledger`
  ports Crush's ledger mechanism: a second record of a session — what
  happened, what was decided, which entries were retired — so compaction
  can render a checkpoint from it instead of asking a model to rewrite
  the past each time. Policy: append-only Entries (observation /
  reflection / drop kinds; drop = supersedes-without-deletes, or a
  coverage marker when it retires nothing), Relevance tiers (decisions
  claim the render budget first and are shed oldest-first with the newest
  kept whatever it costs), Select/Render with entry ids on every line
  (evidence-followable memory), Unobserved honesty checks, transitive
  Drop retirement. Service over a1's sqlite vault: store-assigned Seq
  (the ledger's single clock cannot fork), session isolation, Decay with
  checkpoint-tagged retirement + UndoDecay. 11 tests. Remaining
  integration: observer distillation + compaction render wiring + real
  CoversThrough watermark.
- **Eval suite hygiene (Turnstone #12).** `internal/eval` gains the three
  hygiene mechanisms: `ValidateCase` (bad specs — invalid regexes, toolless
  forbidden entries, empty variants — halt the sweep at startup; wired
  into `a1 eval adherence --cases`), `ForbiddenActions` (any match fails
  the run with score 0, whatever else it did — "must NOT call X"), and
  `ExpectedContent` (case-insensitive regexes the final answer must
  match; the score scales by the fraction found). `PromptVariants`
  cycle phrasings across runs for robustness sampling, with per-run
  provenance recorded in the report. `CaseRunner` now returns a
  `RunResult` (tool log + final content). The demo exercises all of it:
  a case with a forbidden `rm -rf`, a build-passed content check, and
  two prompt variants sampled. 4 new test suites.
- **Channel notification seam (Turnstone #9).** `internal/notify` — the
  notification→reply loop's a1 shape: a `Notifier` interface + process
  default registry (a1's topology is one channel per process, so the
  singleton is faithful, not lazy). Each bridge (stoat/discord/matrix)
  gains `SendNotification` — pushes content to the channel tied to the
  bridge's session; replies route back inherently (single-session
  bridges: the persisted session IS the tie; matrix sends as a bot
  notice). All three channel commands register their bridge on startup.
  Best-effort by design (`notify.Notify`: no channel, no failure).
  REMAINING: producer wiring — schedule wake-ups (serve.go:128 wake
  callback) calling notify.Notify, pending a topology check (whether the
  scheduler shares a process with the channel bridge; cross-process
  would need a loopback hop).
- **Two-arm lift harness (Turnstone #4, arms).** `internal/eval/arms.go`
  completes the skill-adherence eval: each case runs N times WITH the
  skill (treatment) and N WITHOUT (control); lift = treatment_rate −
  control_rate, scored by the deterministic tool-log scorer. Ships
  `CaseRunner` + `ScriptedRunner` (hermetic verification — no model
  endpoint, no tokens) and `a1 eval adherence` (`--demo` runs three
  built-in seed cases through the full machinery; `--cases` validates
  case files). `eval_adherence_cases.json` seeds the corpus (search-first,
  read-before-edit, verify-after-change — real a1 tool names). The
  injection seam is identified for the engine-runner follow-up: the
  engine's PendingSkills option → pendingSkillsInstruction → Loop event
  capture. Engine runner (real model) documented as remaining M.
- **Consistency linter (Turnstone #5).** `internal/lint` + `a1 lint`
  port Turnstone's lint_hypothesis mechanism: residue regexes (things
  fixed in prior rounds must never reappear) + role-window scans, over
  the repo's markdown audit surface. The residue table is seeded with
  a1's real fix history — the ␐/␡ DEL-glyph mixup, the U+2410-as-DELETE
  misclaim, the `0x2400 + c` byte-overflow formula — with a table-level
  exemption for documented benign references (the AUDIT-CRUSH correction
  note that quotes the wrong glyph on purpose). Role scans pin real
  permission-domain boundaries: JEV only tightens (config overrides are
  exempt — tuned after the first run false-flagged them), the
  read-only classifier detects but never authorizes. `--check` exits
  non-zero; wired as `make lint-docs` into the `check:` gate (named to
  avoid colliding with the existing golangci-lint `lint:` target).
  Repo's own docs pass: 7 files, 0 violations. 4 test suites.
- **Skill-adherence scorer (Turnstone #4, scorer).** `internal/eval/adherence.go`
  ports Turnstone's deterministic tool-log scorer — no judge, no LLM:
  match modes exact / ordered_subset / subset (one-to-one) /
  contains_any, `args` partial-key matching with stringified comparison,
  `args_pattern` regex-per-arg-key (re.search semantics, missing key →
  "", invalid regex fails closed), unparseable-args `_raw` fallback
  (name-only matching). `SkillAdherenceCase` carries the case format
  (inline skill, prompt, expectations, mode, max_turns) and
  `Rate`/`Lift` carry the two-arm formula. This is the missing "did the
  model FOLLOW the skill?" eval — the companion Mirror scorer keeps its
  harness-health role. 4 test suites incl. a ported Turnstone case
  (search-first) with a treatment/control lift. Arms + skill injection
  (running cases against a1's 42 skills) are the M follow-up.
- **Authority attenuation on spawn (Turnstone #7).** `permission.AttenuateMode`
  + a clamp in `ForkChildGate`: a child's requested role mode is now
  clamped to the parent's authority — a restrictive parent (readonly /
  headless-strict) propagates no matter what role was requested, so a
  worker spawned under a readonly session can no longer write files the
  parent couldn't ("a parent inventing an approval it never held is the
  tricked-judge case wearing a manager's badge"). The deny and
  sensitive-path lists were already inherited by the fork's Policy copy;
  the mode was the last laundering edge. Registry INV-G5's mechanism
  updated and its property test extended with the fork edge; fully
  autonomous (yolo) runs remain the documented exception — authorization
  frozen at launch.
- **Bounded parallel executor + approval integration (Turnstone #3).**
  Concurrent read-only batches (`runConcurrent`) are now bounded: a
  semaphore caps concurrent tool execution at 8 (Turnstone's
  ThreadPoolExecutor shape, tuned for a1's I/O-bound read-only calls).
  The batch-atomic approval machinery from #2 is now LIVE: a concurrent
  batch opens one approval cycle; the first call that needs approval
  prompts ONCE with every batch member listed (dispatch-time commands,
  hook-rewrite divergence documented; deny always wins), and the verdict
  applies to the whole cycle. The batch operation is swept at batch end:
  a cycle nobody asked about closes as Deny (undecided = unapproved,
  matching the Ask≡Deny headless fold); decided cycles are untouched.
  Sequential batches and headless runs (no prompter) keep the per-call
  path unchanged. 4 new tests + existing concurrency tests preserved.
- **Batch-atomic approval gate (Turnstone #2).** `internal/approval/`
  ports Turnstone's ApprovalCycle shape: a parallel batch of gated calls
  is ONE approval unit with a stable `cycle_id`; decisions target exactly
  one cycle or one member `call_id`; selector-less resolution picks the
  OLDEST cycle containing a call (legacy-client rule); workstream
  stop/close performs a denial sweep over all cycles under the cancelled
  operation; a force-cancel successor registers under a FRESH operation
  witness so a predecessor's late sweep cannot deny it; verdicts
  arriving after close are persisted as `superseded`, never silently
  dropped. Tested with pinned semantics + a randomized property test
  (60 random operation/cycle/decision/sweep interleavings) + a
  concurrency hammer under `-race`. Executor integration (coalescing
  runConcurrent's per-call Ask prompts into one cycle prompt) is the
  documented follow-up landing with #3 (bounded executor).
- **Governance invariant registry (Turnstone #1).** `internal/governance/`
  catalogs the five mechanically checkable claims a1's mechanisms must
  uphold (Turnstone's HYPOTHESIS.md checklist, adapted): replay
  determinism (enforced; property test pending an engine harness),
  gate-never-loosens, gate purity, crash-resume trichotomy, and authority
  attenuation — four of the five now have randomized property tests
  (200-iteration collisions, fresh-gate determinism, 30 random crash
  histories, 100 mode×request attenuations). The registry is the audit
  surface: every invariant names its enforcing mechanism, its test, and
  an honest Status — an invariant with no test is a claim, not a
  guarantee. Two findings surfaced while writing the tests: the
  readonly fold covers file mutations and Ask (bash writes are guarded
  by the deny list + classifier, by design for headless sub-agents), and
  deny survives every mode including yolo — both now pinned by property.
- **Agent-configurable LSP servers (the "magical" layer).** `lsp_configure`
  lets the agent register a language server at runtime — work in a
  TypeScript repo, notice no server claims `.ts`, install one, register it,
  and IDE features come alive for the session. `Manager.RegisterServer`
  replaces same-name configs in place (re-registering is how the agent
  fixes a server) and surgically clears failure/backoff state while never
  killing running clients. The tool is non-readable, so the gate runs its
  full flow (Ask in default mode) — registering a server means executing a
  command, and that deserves a prompt. Registration is session-only;
  persisting to config.yaml (`lsp.servers`) is the documented follow-up.
  Proven: a manager with an empty server list gains full gopls
  functionality after one RegisterServer call.
- **Diff-rendered bash output (Crush #11).** Tool results that carry a
  unified diff — `git diff`, `git show`, patch output from bash — now
  render line-styled in the TUI instead of a flat dim dump: added lines
  mint, removed red, hunk headers teal, file headers bold
  (`util/diffdetect` marker scan, memoized per block). Red-team finding
  during the port: a1 already diff-rendered edit/write results via
  DiffBlock (CC-style card with line numbers) — the real gap was
  bash-routed diffs, which this fills. Interactive diff review stays in
  the editor's diffpane overlay.
- **Config JSON Schema (Crush #10).** `schema.json` at the repo root —
  a JSON Schema for config.yaml, reflected from the decoder's own yaml
  struct tags (`internal/project/schema_gen.go`), so the published
  schema cannot drift from what the code actually accepts. `a1 gen-schema`
  (make target `gen-schema`) regenerates it; a drift test fails when
  config struct fields change without a regen. Wire your editor to it
  for completion + validation while hand-editing config.yaml, e.g.
  VSCode + YAML extension: `"yaml.schemas": {"/path/to/a1/schema.json":
  "~/.a1/config.yaml"}`. Deliberately permissive where the format is
  free-form; nothing is required (every key is optional by design).
- **LSP stack (Crush #1).** Code intelligence for Go files: a lazy
  per-file-type language-server manager (`internal/lsp/`, Crush's
  architecture on charmbracelet/x/powernap MIT + jsonrpc2) with
  retry/backoff for unavailable servers, root-marker discovery, and a
  client wrapper (didOpen/didChange sync with wire versions, cached
  publishDiagnostics with generation tracking, graceful shutdown).
  Four new agent tools — `lsp_definition`, `lsp_references`,
  `lsp_hover`, `lsp_diagnostics` — ride the tool-call context like
  cwd/permission-mode do, and degrade gracefully (no manager →
  explanatory result, never a panic). **Post-edit diagnostics
  (Crush's apply.go):** after edit/multi_edit/write succeed, the
  language server is synced with the new content and its diagnostics
  are appended to the tool result — compile errors surface in the same
  round the edit landed. **`lsp_rename`** proposes symbol renames
  across the workspace (gopls's DocumentChanges union handled, plus
  the legacy Changes map); it never writes files — the model applies
  through edit/multi_edit so every change stays gated and
  transcript-visible. **`lsp_call_hierarchy`** shows who calls a
  function (incoming) or what it calls (outgoing), one level per call —
  recurse by issuing another call on a returned symbol. v1 server list:
  gopls for Go when the binary is found (PATH or ~/go/bin);
  config-file server definitions and engine-lifecycle Close wiring
  (stdin-EOF reaping covers process exit) are documented follow-ups.
  Proven end-to-end: tests spawn real gopls and verify definition
  lookup, the clean→broken diagnostic transition, a two-site rename
  proposal, and both call-hierarchy directions.
- **Hook engine (Crush #2).** User-defined shell commands fire on 13 hook
  events (PreToolUse, PostToolUse, PostToolUseFailure, PermissionRequest/
  Result, SessionStart/End, TurnStart/End, StopFailure, Interrupt,
  Pre/PostCompact) with Claude Code-compatible stdin/stdout: the payload
  fields, the decision envelope (decision/halt/reason/context/
  updated_input/updated_output/continue/stopReason/hookSpecificOutput),
  and the exit codes (2 = block, 49 = halt, JSON-on-stdout wins) all
  match, so CC hook scripts keep working. Config: ~/.a1/hooks.yaml
  (event → matcher/command/timeout), hot-reloaded per event. Wired into
  the executor: PreToolUse fires before the extension pipeline (a hook
  rewrite is what the gate sees; deny/halt beat everything downstream),
  PostToolUse/Failure can rewrite output, add context, or halt. Matchers
  are regexes over tool names; duplicate commands dedupe; timeouts
  abandon rather than block; bad configs disable themselves per read
  without spamming the log. 25 tests (19 package + 6 wiring). Lifecycle
  events (session/turn/compact/permission) are defined and wire-ready.
- **Control-char escaping for tool output (TUI).** Raw tool bodies — bash
  output in particular — can carry ESC/CR/NUL/DEL that would repaint the
  screen, hide lines, or swallow glyphs in the terminal. ToolBlock now
  renders through `util.EscapeControlChars` (Crush's ansiext, ported in
  shape): C0 controls become Unicode Control Pictures (␀–␟), DEL becomes
  ␡, tabs become four spaces (the composer's desync rule), newlines are
  kept. Display-only and memoized per block; copy and stored text stay
  raw. The web UI needs no equivalent — React HTML-escapes, so control
  chars can't inject behavior into the DOM. 4 test suites incl. a 1MB
  fast-path check. (AUDIT-CRUSH #8.)
- **Compaction offloaded region.** When a compaction drops a region of the
  conversation from the model's context, the region's FULL text is now
  rendered to a markdown file next to the session files, and the summary
  carries a pointer to it — "if you need an exact quote or detail from
  before this compaction, read that file instead of guessing." Covers both
  JEV and summarizer modes and the mid-turn cut prefix; fail-open (a write
  error leaves the compaction intact, minus the pointer). Ported in spirit
  from Crush's `<compaction_info>` transcript_path discipline (AUDIT-CRUSH
  #4). The other #4 items were checked against a1 and found already present
  (summarization output budget + input cap, provider-usage trigger,
  persisted cut point) or deliberately deferred (max-output pre-pay — a1's
  valve already ≈ typical provider output; measured overhead — the valve
  backstops the growth gate's estimate).
- **Architecture policy engine (`a1 archpolicy`).** Machine-enforced module
  boundaries over the Go import graph: `architecture-policy.yaml` declares
  module families with `requires` lists; `a1 archpolicy check` fails on
  requires breaches and module cycles not covered by
  `architecture-baseline.json` (fingerprinted frozen debt — the baseline
  system + `--changed` mode ported in shape from ZCode's
  `scripts/architecture/`). `adopt` freezes accepted debt with a note;
  `context <path>` answers "what module owns this, and what may depend on
  it?". Wired into `make check`. Initial policy: 9 modules (the spine),
  160 packages; the one deliberate exception — util/image → llm and the
  llm↔util cycle — is frozen in the baseline as debt to fix. The checker
  is meta-tested (7 suites) and the repo-green smoke test pins adoption.
- **Micro-compact tier.** A zero-cost pre-emptive stage under full
  compaction: when the model-facing context nears the full tier's safety
  valve (threshold = min(0.9×valve, valve−2K)), stale tool results — older
  than the 5 most recent, estimated ≥512 tokens — are tombstoned in the
  projection ("[tool result cleared by micro-compaction — re-run the tool
  if you still need it]"), no model call involved. The session tree is
  untouched: the UI scrollback, the transcript, and the summarizer all keep
  the full history. Read-before-edit guard integration: a cleared read
  re-triggers the guard with a dedicated "cleared by micro-compaction"
  refusal shape, elision skips cleared entries, and authored anchors are
  unaffected. Ported from ZCode's microcompact.ts; a1 variant: size-based
  filtering instead of tool-name filtering, token-pressure trigger only.
- **Flexible boolean coercion in tool arguments.** Boolean tool-input fields
  (edit/multi_edit fuzzy/replace_all/regex/append, ask_user multi_select,
  search count, skill verbose) now accept "true"/"1"/"yes"/"on" strings and
  1/0 numerics — robustness for weaker models (ZCode's semanticBoolean).
  Anything else stays a bad-args error; JSON Schema declarations remain
  strict.
- **Ctrl+K palette: compaction controls.** Two new session entries:
  "Toggle automatic compaction" — gates every automatic compaction path
  (the post-turn scheduled compaction and the overflow-recovery compaction;
  manual /compact is never gated) — and "Compact context now", the manual
  hatch. With auto off, an overflow surfaces the original error with the
  manual path named instead of silently rewriting history. The toggle label
  is state-free on purpose (the palette list rebuilds on extension reload,
  not on every open); the toast reports the new state.
- **Compaction failure breaker.** Three consecutive compaction failures
  (summarizer provider down, persistent overflow) stop the automatic paths
  instead of burning tokens silently against the same wall; the trip is
  named in the debug log, any success resets the counter, and a manual
  /compact bypasses the breaker — it is the human override. (claude-code
  autoCompact.ts consecutiveFailures >= 3, re-derived for a1's paths.)
- **JEV confidence floor with session-LLM escalation.** A bash-risk
  verdict below `jev.FloorEscalate` (0.60, new constant in the floor
  registry) escalates to the session model — a one-shot strict-JSON
  classification over the engine's client — instead of being discarded;
  the reason names who decided ("risk session LLM"). An unset, failed,
  or still-hedged escalation falls through to the policy default. The old
  fixed floor (0.70) discarded hedged verdicts entirely — in autonomous
  modes that was a blind Deny with no second opinion. The escalator is
  re-armed on every gate rebuild (mode switch) and reads the session
  client at call time (SetModel-safe).
- **Semantic read-only bash classifier.** A deterministic allow path beside
  the deny list and the regex allowlist: commands that match neither but
  can only read — grep/find/du/stat, unlisted git read subcommands,
  bundles of them through pipes and `&&`, curl GETs, timeout/command/env
  wrappers — are allowed without a prompt and without a JEV round trip.
  Conservative by construction (any doubt is not read-only): per-command
  flag analysis for the write-capable programs (sed -i, find -exec/-delete,
  sort -o, curl -o/-d, dmesg -c, journalctl --flush, ip add/del, systemctl
  start/stop, git branch -D / config --add / remote add…), a stricter
  substitution scan than the allowlist's (it misses $() inside double
  quotes), and strict /dev/null redirect checking. The deny list, a stated
  BashDefault=Deny, and sandbox containment all still win. Ported from
  claude-code's BashTool readOnlyValidation concept, re-derived for a1's
  gate flow.
- **Read-before-edit guard.** A `write`/`multi_edit` call targeting an
  existing file is refused unless the session has provably seen that file's
  current content: a `read` whose message still rides in the live context,
  or content the session authored with a successful write/edit. Refusals
  come in three shapes — never read / read compacted away / changed since
  the read — each naming the offending files and the fix, and feeding the
  loop guard. Ported from claude-code's FileEditTool invariant; rides the
  same compaction-aware read cache as read elision, covers in-script
  (`script` RPC) mutations, and re-anchors after every successful mutation
  so write→edit sequences are not interrupted. The `write` description
  gained the guard note plus smallest-unique-`old_str` coaching.
- **Regex and append modes on the edit tool.** `edit` (and `multi_edit`)
  now take `regex: true` — old_str is a Go pattern, new_str stays literal,
  the same one-match-unless-replace_all discipline applies, with
  match-location reports on ambiguity. `write` gains `mode: append` —
  echo >> semantics under the guard and the diff: a separating newline is
  inserted when the file doesn't end with one, missing files are created,
  and appending to an existing file still requires a prior read. Together
  they remove the main reasons to drop to sed or python for file surgery.
- **Grouped settings editor in the web app.** The config editor moved from the
  standalone `config.html` page into the preact web app: a full-screen editor
  overlay (`#/group` deep links) with six sections — Overview (tool-usage
  stats), Models (+ usage & spend), Agent behavior, Capabilities (incl. a
  live MCP server manager), Personal (incl. a live persona manager), Surfaces
  — per-group dirty indicators, validation that routes to the offending
  section, and the same en/zh dictionaries (now complete: bridge, web-GUI,
  MCP, and persona labels that the old page hardcoded in English are
  translated). Save semantics are unchanged: one whole-document write with
  dirty-section merge, `config.yaml.bak` backup, and mid-save edit guard.
  The editor is code-split from the chat bundle and reachable from the
  command palette ("Open config editor") and `GET /settings`.
- **Claude-code-style MCP self-configuration.** `a1 mcp add` gained
  `--transport/-t stdio|http|sse`, repeatable `--env/-e KEY=VALUE` and
  `--header/-H 'Key: Value'`, and `--scope/-s user|project` (project writes
  `<root>/.a1/mcp.json`); `a1 mcp remove` gained the same `--scope`. A URL
  passed without `--transport` prints the claude-code-style warning. MCP
  config strings now support `${VAR}` / `${VAR:-default}` env expansion at
  session start; unset variables are named by `a1 mcp doctor`. `a1 mcp list`
  shows the URL for http/sse servers. (claude-code `mcp add` +
  `envExpansion.ts`.)
- **`a1 doctor`.** New top-level command: deterministic, read-only
  diagnostics of the local install — config validity (via the real
  loader), provider endpoint reachability (bounded probes), extension
  exec-binary health, vault integrity (`PRAGMA integrity_check`, read-only),
  schedule store, and the embedded web UI bundle. One line per check
  (`ok`/`warn`/`FAIL`); WARN never affects the exit code, FAIL exits 1.
  No model calls, no mutation of anything that already exists. (Turnstone
  doctor.py, deterministic a1 flavor.)
- **OpenAPI spec for the webserver API.** `doc/openapi.json` (OpenAPI 3.0.3)
  documents all 58 paths / 76 operations of the `/api` surface with 22
  schemas mirroring the `web/src/api.ts` client shapes. A test pins the
  spec to the Go route table in both directions and pins the core schema
  fields, so the spec cannot drift from the mux and client-breaking schema
  edits fail loudly. (Turnstone's openapi-server.json + typed SDKs, minus
  the SDKs.)
- **Session-list context menu.** Right-click a session row in the sidebar:
  Open / Pin / Delete, viewport-clamped, Escape or backdrop-click closes.
  Delete arms the existing inline two-step confirmation — the menu never
  deletes on a bare click. (ZCode TaskList.)
- **Selection-action tooltip.** Selecting text in the transcript raises a
  Copy / Quote menu above the selection, scoped to the transcript root
  (ZCode's inspect() shape). Quote seeds the composer with the selected
  text via a one-shot prop the composer consumes and clears, so the same
  selection can be quoted again. (ZCode ConversationSelectionTooltip;
  a1's action mapping — no tasks or side chat to port.)
- **Fetch is SSRF-guarded.** The generic fetch path dials a validating
  transport: cloud-metadata and link-local addresses (169.254.0.0/16,
  fe80::/10, fd00:ec2::254) are refused — including on redirect hops — so
  a prompt-injected "fetch http://169.254.169.254/latest/meta-data/…" can
  no longer hand the model instance credentials. Loopback and RFC1918 stay
  reachable (self-hosted SearXNG setups keep working), and the validated IP
  is the one dialed, so a DNS answer cannot change between check and
  connect. The search engines' fixed API clients are untouched. (Turnstone
  web.py ip_classify + PinnedTransport, Go-shaped.)
- **Fetched content is assessed before the model sees it.** A regex output
  guard scans fetch results for embedded-instruction shapes (ignore-previous-
  instructions phrases, fake system turns, role/identity rewrites) and
  credential shapes (private-key blocks, URLs with userinfo passwords); on
  a match an advisory marker rides on top of the content — data-not-
  instructions reminder, secrets-are-secrets reminder. Clean content stays
  byte-identical; nothing is blocked or redacted. (Turnstone output_guard.py
  blatant tier, minus the camouflaged tier and LLM judge stage.)
- **Chained bash commands are now classified segment by segment.** The gate
  refused the allowlist for ANY command with control syntax, so `git status && ls`
  paid a risk-classifier round-trip (or an Ask) even though both segments were
  individually allowlisted. A quote-aware top-level splitter (`;`, `&&`, `||`, `|`,
  `&`, newlines) now classifies each segment and lets the worst verdict win: any
  denied segment denies, every segment allowlisted allows, and anything the lists
  cannot judge (unknown command, substitution, redirect) falls through to the
  ambiguity zone with the full command intact. Quoted and escaped separators are
  literal text, never split points.
- **Oversized tool results are persisted, not lost.** The context cap kept the
  tail of an over-budget result and named what was dropped — but "dropped" meant
  gone from the model's reach; the full result lived only in the display
  transcript. Now the full result is saved to `~/.a1/artifacts` (256 MiB cap,
  oldest-first eviction, the newest write always survives), the truncation marker
  names the path, and the read gate exempts the artifacts directory so the model
  can retrieve the whole thing with its own read tool. A failed save degrades to
  the old marker — losing retrieval never fails the turn. (ZCode's
  tool-result-settlement idea; their generated Fig command registry was audited
  and deliberately NOT ported — the LLM risk classifier already covers novel
  destructive commands.)
- **`replace_all` for edit, `write(mode=edit)`, and `multi_edit`.** An ambiguous
  `old_str` is the most common edit failure, and when the intent really is
  "every occurrence" the old flow forced N separate disambiguation edits. Now
  one: `replace_all: true` replaces every occurrence, and the ambiguity error
  names it as the escape hatch. A unique match stays the default, so the
  str_replace contract is unchanged unless asked otherwise.

- **Skills are three tools instead of one, so the catalog is no longer paid for on
  every call.** `list_skills` returned name + triggers + routing for all 42 skills
  (measured **2,462 tokens** per call — 40% of what every tool schema in the product
  costs). It now returns names only, with `describe_skill` for the triggers and
  `activate_skill` for the body. Measured after: **162 tokens**, and depth is paid
  for only when asked for. `activate_skill` records the pick for the skill-stats
  bandit, so unhelpful skills still sink.

- **The web editor now covers every config setting.** Six settings round-tripped
  through the payload but had no control, including the whole sub-agent routing
  block (`agents.models.explore/review/worker` and the per-role candidate pools) —
  the feature shipped and was unreachable from the UI. Also added: per-model
  `description` (the text the role selector reads) and `api_keys` for rotation,
  `permissions.sandbox` / `sandbox_network`, `tools.max_tool_calls`, and
  `discord.gateway`. Four sections (memory, matrix, stoat, discord) had no
  counterpart at all, so editing *any other* setting silently deleted them — the
  fifth occurrence of that pattern in one pass, which is why it is now two tests
  rather than attention.

- **Sub-agent models are chosen per task.** `models[].description` records what a
  model is good at; `agents.models.candidates.<role>` lists the models a role may
  use. With two or more candidates the decision model picks for the task at hand,
  reading each description. The static mapping stays as the fallback: a single
  candidate makes no call at all, a name that is not a configured candidate is
  rejected, and an indecisive or failed answer falls back silently. Toggleable at
  runtime without editing config (`/agentsselector`, `POST /api/agents-selector`).

- **Provider spend and balance, read from the provider.** A `usage:` section
  (`provider: none | nano-gpt`, optional `api_key`, `refresh_sec`,
  `monthly_budget_usd`) with a web panel, a TUI footer segment
  (`$1.94 today · $128.22 left`), and an advisory `budget_warning` on sub-agent
  spawns past 90% of a configured budget. Deliberately not computed locally:
  refunds exist and local arithmetic has no concept of them, reasoning tokens are
  billed but reported *outside* `totalTokens`, and cached reads are priced far
  below input. Month-to-date reads the reported total, never a sum of per-model
  buckets. It warns and never substitutes a cheaper model — a silent downgrade
  would produce a worse answer and explain nothing. Rendered as a chip **beside
  the context readout** in both surfaces — the TUI appends `· $128.22 left` to the
  ctx label, the web footer does the same from `GET /api/usage/balance` — because
  both answer "how much room is left". Balance only: daily spend was built, looked
  at, and removed as a question nobody asked that took the width the context figure
  needs.

- **`A1_DEBUG_PROMPT=1` reports what a request costs** — system prompt, tool
  schemas, history, and the total as a share of the window, plus a once-per-process
  per-tool split. Fixed cost is invisible until it is a problem. Measured floor:
  **8,201 tokens = 25% of a 32K window**, now held by two guards (floor under 28%,
  no single schema above 20% of the tool budget).

- **`cmd/jevbench` scores the decision-model call sites against labelled
  fixtures** instead of waiting a week of live traffic. Ten dedupe pairs and ten
  completion turns, each adversarial by design. Errors are reported in the two
  directions separately because they are not equally bad — a wrong merge destroys a
  stored fact, a wrong split only leaves a duplicate.

- **SearXNG search backend (`search.searxng_url`).** The fetch tool gains a
  dependable general-web path: a self-hosted SearXNG instance answers its
  documented JSON API, aggregates the upstream engines server-side, and is
  not subject to the captcha walls that make the DuckDuckGo Lite scraper
  unreliable on datacenter IPs — the "fetch does not work reliably" report.
  Configured via `search.searxng_url` in config.yaml or the
  `A1_SEARXNG_URL` env var (env wins, no file edit needed); unset means the
  engine is never registered and the fallback order is byte-identical to
  before. It ranks FIRST among the fallbacks, ahead of the DDG Lite scrape
  and the BetterWright browser handoff. Failure modes are actionable rather
  than mysterious: a 403 or a non-JSON 200 both say to enable `json` in the
  instance's `search.formats`, because that is what the symptom always means.
- **Persona memory panel reads the real memory store, with edit and reset.**
  The manager listed the executor's per-call trace mirror (the JSONL bank)
  rather than the semantic store `remember`/`recall`/consolidation actually
  operate on, so a persona could remember plenty while the panel read "empty
  bank". `GET /api/personas/memories` now serves `memstore.List` rows (with
  the ids `Forget`/`Revise` take), `PUT /api/personas/memories` edits one in
  place — re-embedding, so the correction reaches recall instead of leaving a
  stale vector — and the panel grew inline edit alongside forget.
  `DELETE /api/personas/avatar` resets an uploaded profile picture back to
  the emoji rendering, closing the one-way door uploads used to be.

- **The Discord bridge — `a1 discord`, the third chat surface.** One
  Discord channel bridged onto one a1 session, on the rulings the
  roadmap note locked before any code: bot tokens (not OAuth — a bridge
  is a bot), the `!`-prefix command convention the Matrix bridge set
  (over slash-commands' application registry), message chunking at the
  platform cap, and a bucket-aware rate-limit pacer ("Discord's are
  aggressive; the send path needs a bucket-aware pacer that Matrix
  never needed"). The architecture is the same loopback-client ruling:
  ephemeral in-process webserver, the bridge a client of the chat API +
  SSE the GUI uses, agent posture untouched. The chunker counts UTF-16
  CODE UNITS (2,000) — the unit every Discord client counts
  (`content.length` in JavaScript: an astral emoji is two units, a CJK
  character one; a rune counter would emit "2,000 characters" of emoji
  and watch Discord reject it as 4,000), cut on line boundaries with
  concatenation byte-exact and hard cuts never splitting a rune. The
  pacer waits before requests from X-RateLimit-Remaining /
  Reset-After (SECONDS, floating — the one unit difference from
  stoat's milliseconds), sleeps out a 429's retry_after exactly once
  with every 429 teaching the limiter even when it ends the call, and
  takes a process-wide lockout on a global 429 that spans even the
  typing route. The gateway speaks v10 over the stoat bridge's
  hand-rolled `internal/ws` unchanged: HELLO opens the heartbeat
  contract (first beat after a jittered fraction of the interval, the
  spec's anti-thundering-herd guidance; beats carry the dispatch
  sequence), IDENTIFY carries the token + guild-messages/DMs/privileged
  message-content intents + honest connection properties, READY pins
  the self user (absence is fatal), MESSAGE_CREATE is the only consumed
  dispatch, op-1 requests get an immediate beat, and op-9/op-7 end the
  connection for the reconnect loop — no RESUME in v1 (history is
  context, not prompts, same as the other bridges; documented).
  Typing rides `POST /channels/{id}/typing` on prompt and every 7s
  (Discord's indicator lives ~10s with no end-typing route, so it dies
  on its own when the beats stop). Other bots never get a turn
  (author.bot is the skip); the channel is the trust boundary. The
  prerequisite no code can supply is documented loudly: the MESSAGE
  CONTENT intent must be enabled in the Developer Portal — without it
  the gateway either refuses the connection (close 4014, surfaced with
  its reason in the log) or delivers messages with empty content, which
  is indistinguishable from a quiet channel. Config: discord: section
  (token, channel, optional api/gateway overrides), Connect validates
  with two REST calls (/users/@me for the token + self id, channel
  fetch for visibility + bridgeable type — guild text, announcement, or
  DM; voice/categories/forums/threads refused with the reason). Tests:
  the client trio against a fake API with rate-limit knobs in
  Discord's own units (pacing before, retry after, the bound, the
  global lockout spanning routes, error messages surfaced); the bridge
  trio against a fake loopback chat API + a fake gateway v10 speaking
  real websocket frames (HELLO → IDENTIFY shape with token/intents/
  properties pinned → READY → MESSAGE_CREATE, heartbeats on the HELLO
  interval carrying the sequence, op-1 immediate beats, op-9/op-7
  fatal, no-self READY fatal, pre-READY drops, the full bridge battery:
  prompt→reply, chunking with the byte-exact concat property, approvals
  y/n/expiry, `!stop`/`!new`, echo/other-channel/other-bot filtering,
  stored-session resume with the diff anchor, unavailable sessions
  starting fresh, the typing lifecycle, undriven sessions ignored,
  Connect's validation ladder); the chunker's golden table with
  hand-computed counts and the astral-emoji differential, the standard
  library's own utf16.Encode as the independent counting oracle.
  `doc/discord.md` carries the rulings. Zero new dependencies
  (`internal/ws` was the stoat bridge's foundation; Discord reuses it
  unchanged).
- **The stoat bridge — `a1 stoat`, the second chat surface.** One
  stoat.chat channel (the Revolt lineage: `X-Bot-Token` REST + a v1
  JSON event websocket) bridged onto one a1 session, built on the
  Matrix bridge's loopback-client ruling unchanged: the webserver boots
  in-process on an ephemeral port and the bridge drives the same chat
  API + SSE the GUI uses, so the agent's network posture is untouched.
  Channel messages become prompts; replies return as chunked markdown
  sized to stoat's wire limit — 2,000 units counted the way the backend
  counts them (Unicode scalar values, so a full-CJK answer is one legal
  message, cut on line boundaries with concatenation byte-exact);
  approvals decide by y/n with deny-on-timeout (the bridge's window
  sits 30s under the webserver's ask timeout); `!stop` cancels the
  running turn, `!new` starts a fresh session, and restarts resume via
  the session id in `~/.a1/stoat/state.json` (the bot token is config's
  business and is cached nowhere). The typing indicator runs over the
  event socket (stoat has no REST typing route), refreshed on a 3s
  tick and ended the moment the last turn finishes. Sends are paced
  against stoat's fixed-window limiter (10 per 10s per channel) from
  the response's `X-RateLimit-*` headers before the request, and a 429
  in spite of pacing is slept out per its `retry_after` body once.
  Other bots never get a turn (their events carry embedded bot
  information — the marker to skip on); the channel is the trust
  boundary. The event protocol was scoped against the platform's
  published protocol docs and OpenAPI: Authenticate as a message (not a
  query parameter — tokens in URLs leak into logs), Ready's self user
  found by `relationship == "User"` (fatal when absent — the echo
  filter cannot be built), `Bulk` recursed, server `Ping` answered
  with `Pong`, and a client `Ping` every 20s per the doc's 10–30s
  window. New foundation under it: `internal/ws`, a hand-rolled RFC
  6455 client — client role only (masked sends), text frames only,
  fragmentation assembled, ping answered automatically, close surfaced
  as a `CloseError`, RSV bits refused (no extension was negotiated),
  and a hard 90s idle deadline, because a silently-dead TCP connection
  is the one failure a write can never reveal. Zero new module
  dependencies (gorilla/websocket is a fine library; the bridges need
  one client role speaking text frames, not a framework). Tests: the
  ws trio against a real server-side websocket (handshake negatives,
  mask/length-band differentials against an independent unmask oracle,
  fragmentation, ping-pong, close both ways, idle teardown, slow
  consumer); the stoat trio against a fake REST API with rate-limit
  header knobs and a fake event gateway speaking real websocket frames
  (prompt→reply, chunking, approvals y/n/expiry, `!stop`/`!new`, echo
  and other-bot and other-channel filtering, stored-session resume
  with the diff anchor, typing lifecycle, the gateway's Ready/auth/Error
  contract); the chunker's golden table with hand-computed counts and
  the byte-exact round-trip property; the config section trio (parse,
  overrides, absent, half-section negatives, pasted-newline trimming).
  `doc/stoat.md` carries the rulings.
- **The Matrix bridge — `a1 matrix`, the text-the-harness surface.** One
  Matrix room bridged onto one a1 session: room messages become prompts,
  each finished turn's reply lands back in the room as chunked markdown
  (plain body + goldmark-rendered Matrix HTML, raw HTML dropped so model
  output can never inject markup), and a typing indicator runs while the
  agent works. The architecture is the locked loopback-client ruling from
  the roadmap note: the command boots the webserver in-process on an
  EPHEMERAL loopback port and drives it through the same chat API + SSE
  stream the web GUI uses — `POST /api/prompt`, `GET /api/events`,
  `POST /api/ask` — so the agent's network posture is unchanged and no
  new exported surface exists for Matrix; the only new connection is the
  bridge's outbound sync long-poll. The reply path reads the transcript
  (authoritative record) on turn completion instead of accumulating SSE
  deltas, so a dropped event stream mid-turn cannot eat an answer.
  Permissions bridge into the room: an ask arrives as a notice, a plain
  y/n inside the window decides, and an unanswered approval DENIES — the
  bridge's window sits 30s under the webserver's 10-minute ask timeout
  so the room hears "window closed" just before the denial lands.
  `!stop` cancels the running turn (rendering the cancel as a clean
  "stopped.", not the raw context error), `!new` detaches the room from
  its session, and the session id persists in `~/.a1/matrix/state.json`
  so restarts resume the conversation. Config is a `matrix:` section
  (homeserver, user, access_token-or-password, room; the login flow
  caches its granted token in the state file so reboots stop minting
  device sessions). Stated limits: plaintext rooms only (an encrypted
  room is refused loudly at startup — megolm is not v1), no history
  replay (messages sent while the bridge was down stay unanswered), and
  the room is the trust boundary — every member can prompt, keep it
  invite-only. New package `internal/matrix` (dependency-free beyond
  net/http + encoding/json + the tree's existing goldmark: six endpoints,
  not a framework), config section in `internal/project`, `a1 matrix` in
  `cmd`, `webserver.Start` relaxed to accept port 0 for the ephemeral
  embed, and doc/matrix.md carries the rulings. Tests: the wire shapes
  against a fake homeserver (login/whoami/sync/send/join/typing, txn
  uniqueness, errcode surfacing), the bridge end-to-end against a fake
  loopback chat API + fake homeserver (prompt→done→reply round trip,
  multi-round join, chunk round trip, the y/n approvals both ways, the
  expiry notice, !stop/!new, the ignored shapes — own sends, notices,
  emotes, edits — the encrypted-room refusal, session resume with the
  transcript-diff anchor, and Connect's auth ladder including stale-token
  recovery), and the format trio (reply-fallback golden fixtures, the
  chunker's byte-exact round-trip property, the HTML renderer's escape
  behavior).
- **The mail configurator — chunk 8: mail accounts editable in the app,
  the keyring never the letters.** The user's words: "still cant
  configure email servers/accounts and app passwords- but that should be
  easily fixable." Chunk 7's multi-account mail was real but
  config-file driven; now the mail card's not-configured state leads
  with "Add mail account", the card header carries a gear, the reader's
  rail ends in "Manage accounts", and the command palette has the door —
  all opening one modal that edits the saved list (rows with edit/
  remove, the IMAP-vs-Maildir segmented form, one Save that PUTs the
  whole list). The ruling that lets it exist beside chunk 4's "nobody
  writes here": that law governs MAIL — messages, flags — and stands
  untouched; the account LIST is configuration, the same object the
  /settings editor edits. The credential contract is the chunk's sharpest
  line: GET /api/personal/mail/accounts returns hasPassword, never the
  password (an editor that cannot show a secret cannot leak one); PUT
  entries carry password (set) or keepPassword (preserve), resolved by
  name for named accounts and by type-and-server fingerprint for
  unnamed ones — the collision the browser pass caught: two accounts
  saved without names both key on the empty string, and a first-match
  rule handed the IMAP account the maildir's empty password — landing
  only on a unique match so row edits and deletions cannot shuffle
  credentials onto the wrong account an index-anchored keep could
  (renaming does not carry the password — the UI says so); and
  POST /api/personal/mail/test takes the same single-spec body with the
  same keep resolution, so a saved account is tested without its app
  password ever crossing the wire — while persisting nothing (a dead
  server answers 200 ok:false with the reason; the button exists to
  fetch exactly that). A successful save runs the config-reload path
  (onConfigSaved — live engines rebind their personal tools too), so the
  new account is on the rail and in the agent's envelope-only facade
  without a restart; the dashboard refetches behind the still-open modal.
  Writes compose personalGate(guard()) — the kanban's composition — and
  validation is deliberately stricter than the read path's lenient
  degrade: the configurator refuses known-bad shapes (unknown type, imap
  sans host, maildir sans root, port out of range, >32 accounts) with a
  400, because a configurator that saved known-bad entries would be a
  slower way to hand-edit YAML; hand-edited YAML keeps degrading
  honestly at read time. Under it, project.SetMailAccounts is the
  surgical YAML write (modifyConfigYAML: sparse keys, wholesale sequence
  replacement, empty saves prune the sequence and the personal block
  only when it empties — enabled/calendar_dir/mail_dir survive
  untouched), passwords land as plain scalars beside the model api_keys
  (the config file is already the project's secret store), and
  project.ExpandHome is exported so "~ means home" is one rule on both
  sides of the wire. Pinned by the project trio (the write→parse
  round-trip differential against loadConfig, wholesale replacement,
  empty-save pruning with siblings kept), and the webserver trio: the
  list/save/keep positive (with the live-reload proof read back through
  the rail and the kept credential asserted on disk), the test-dial
  positive whose fake IMAP listener records the LOGIN line — the keep
  rule's server-side merge proven on the wire — the gate/guard/validation
  negatives, and the endpoint-vs-file differential (the test's own YAML
  parse of config.yaml compared entry-by-entry with the GET, plus the
  resolved pills vs the rail's account list: two endpoints, one truth).
  Full gates: build PASS, vet PASS, go test ./... all green (146 ok /
  0 fail), -race all green (146 ok / 0 races), trio gate 147/147, dist
  rebuilt and committed, browser-verified end to end (the add-account
  form, a maildir save landing on disk with the card refetching to the
  new account live, the dead-server test verdict inline, the
  keep-password flow through a saved account, zero console errors).

- **The webUI tightening pass — chunk 7, the user's own screenshots as
  the spec.** The session drawer collapsed by default at every viewport
  (it had floated at z-50 over the z-40 modals — open dialogs ran
  underneath it; the z-ladder is now page < edge zone z-20 < drawer
  z-30 < modals z-40 < toasts z-50) and opens from a left-edge hover
  zone — a quiet pill brightens as the pointer lands, the close is
  debounced 300ms so a pointer crossing the gap never flickers, and
  the slide runs 260ms ease-out-quint. The file-browser toggle moved
  into the composer, left of the send button; the second dodecahedron
  beside the composer is gone (the hero is the one mark); the heatmap
  autoselects today so the day-filter readout opens filled instead of
  blank; and the calendar became the ask's month grid — every day a
  button with event dots, the selected day's events listed beneath,
  one `/api/personal/calendar/range` fetch per visible month, today
  autoselected on the current month. The file editor now highlights
  WHILE editing — the classic overlay (a live-highlighted pre under a
  transparent-text textarea, identical font metrics, scroll-locked,
  pointer-events-none), capped at 256 kB past which it says so
  honestly and edits plain. And mail grew multi-account:
  `personal.mail_accounts` mixes local Maildirs and remote IMAP
  servers (the legacy `mail_dir` resolves as the "local" account, so
  existing configs do not move). The new `internal/imapmail` (on
  emersion/go-imap v2) is read-only to the bone — read-only SELECTs,
  BODY.PEEK fetches, one stateless connection per call, 10s/30s
  timeouts, UID as the message id — and both transports return the
  maildir package's own types, so the web handlers and the widget
  carry ONE wire shape and the semantics cannot drift. A dead account
  renders its outage inline from the rail's per-account error while
  the other accounts stay clickable; list/read answer 502 for a dead
  or rejecting server, 404 for a missing box or message, 400 for
  unknown accounts and malformed ids. The agent's personal_mail
  facade is unchanged (envelopes only, the legacy root) — the docs
  say so. Pinned by the imapmail trio (a real in-process emersion
  imapserver fixture, hand-written golden letters, and the flagship
  differential: the SAME letter set through both transports, disk vs
  wire, entry-by-entry including bodies), the account-resolution trio
  in project (defaults, de-duplication, legacy-vs-modern
  differential), and the webserver multi-account suite (default rail,
  per-account selection, the outage that renders instead of
  blanking, unknown-account 400s, dead-server 502s). Full gates:
  build PASS, vet PASS, go test ./... all green (146 ok / 0 fail),
  -race all green, trio gate 147/147 (+imapmail), dist rebuilt and
  committed, browser-verified end to end on the user's own list
  (single dodec, today selected on the heatmap, month-grid day clicks
  listing their events, three account pills with the dead-server
  outage inline and per-account rails in the reader, the composer's
  pane toggle, the highlighted editor screenshot-verified, drawer
  open/close on edge hover under the modal layer, zero console
  errors).

- **RRULE expansion, the responsive sweep, and the epic's design note —
  chunk 6 of the dashboard epic: the polish pass.** `internal/calendar/
  recur.go` expands the recurrence subset a personal calendar actually
  carries: FREQ=DAILY/WEEKLY/MONTHLY, INTERVAL, COUNT, UNTIL (both
  spellings, both inclusive), and BYDAY — a day-of-week filter under
  DAILY, the day set under WEEKLY, and the ordinal forms under MONTHLY
  (2TU the second Tuesday, -1FR the last Friday, plain FR every Friday
  of the month). Every occurrence surfaces as its own Event through
  Agenda (same UID and fields, its own Start/End, the recurring marker
  on each), and the walk generates from DTSTART so COUNT and UNTIL
  bound the whole series — a window that opens mid-series consumes the
  earlier occurrences against the budget. The semantics the RFC leaves
  room for are chosen and pinned: a DTSTART that does not match its own
  pattern is not force-included (the first occurrence is the first
  generated match), a DATE-form UNTIL under a timed DTSTART bounds at
  the whole last day, expansion runs in DTSTART's own zone (09:00
  stays 09:00 wall clock across the DST fall-back), and WKST is fixed
  at MO. Anything outside the subset — YEARLY, BYSETPOS, BYMONTH,
  RDATE, RECURRENCE-ID, WKST≠MO, COUNT and UNTIL together — degrades
  to the first occurrence with a Warnings entry saying why; full RFC
  5545 compliance is not claimed, and recur.go's doc comment is the
  scope statement. A step cap (200k candidates) keeps an
  absurdly-anchored rule from spinning. The trio is the hand-computed
  golden table: every expectation worked out from the 2026 calendar
  itself (the second Tuesdays, the last Fridays, the Mondays, the 31st
  skipping the short months), so the oracle cannot agree with a wrong
  week arithmetic — plus ParseRule refusals for 21 hostile rules,
  Agenda degradation negatives, and a memo-stability pin. Downstream
  pins flipped with the behavior: the calendar trio's hand-enumerated
  agenda membership (the weekly golden event now expands across its
  windows) and the webserver fixture count (the 14-day window sees the
  recur anchor plus its +7-day occurrence). The responsive sweep
  kills the chunk-1 leftover: below lg the sidebar is now an off-canvas
  drawer — hamburger bar, scrim, Escape, pick-to-close — instead of a
  240px column pinching a 375px phone's conversation to 135px; the
  widget grid drops to a single column, the split-screen file browser
  covers the screen, and above lg everything is the static layout with
  the drawer state inert. Browser-verified on every axis: personal off
  renders three locked cards with exactly one /api/personal/* request
  on the wire (the ungated status — zero gated fetches); dark and
  light round-trip on the body palette and the hljs token colors; RRULE
  counts through the real widget (weekly ×2, all-day weekly ×2,
  DAILY;COUNT=4 ×4, the unsupported YEARLY degraded ×1). The docs
  sweep: doc/dashboard.md is the epic's design note (the surface map,
  the write-permission ladder, the honest states, the recurrence
  claim, the chunk ledger); README's Web GUI paragraph (en + zh-CN)
  carries the dashboard; CHANGELOG gained the chunk 3 and 4 entries
  the sweep found missing; config-reference.md cross-checked
  key-by-key against config.go — in sync, no edit needed.

- **The split-screen file browser — chunk 5 of the dashboard epic: three
  file endpoints, the FileBrowser pane, and vendored syntax
  highlighting.** `GET /api/files/list?path=` serves one directory's
  rows — name, dir, symlink target, size, mtime; an empty path means
  the server's own working directory ("current directory" per the ask).
  `GET /api/files/read?path=` serves a preview after a utf-8 sniff (a
  NUL byte refuses the file as binary) under a 2 MiB cap that REFUSES
  rather than truncates — exactly 2 MiB passes, one byte over is a 413,
  because a half file presented as the file is the one lie a viewer
  cannot tell — and names the language by extension so the client never
  guesses twice. `PUT /api/files/write {path, content}` is the one
  write: guard()ed like every mutating verb (a cross-origin page must
  not be able to edit files), symlink-refusing, readonly-mode-refusing
  at write time via /api/mode's mode source ('this session writes
  nothing' includes the user's own files), with no implicit mkdir -p;
  it preserves an existing file's permissions (editing a script never
  strips its execute bit) via atomic temp+rename in the target
  directory. The gate ruling separates this surface from both dashboard
  siblings: files are workspace machinery, not personal data — no
  personalGate — and deliberately NOT the /api/code viewer's project
  confinement, because the ask was full-system navigation: reads go
  anywhere the server's user may, and A1_FILES is the env kill-switch
  (the A1_MCP precedent — trimmed, lowercased, "0/false/off/no", so
  "OFF " and " No" disable) returning 503 on reads and writes alike.
  Two listing rulings the trio pins: dir means NAVIGABILITY, not dirent
  type — a symlink to a directory lists as a dir AND carries its target
  (clicking it has to go somewhere), broken ones keep the target and
  list as plain rows — and size/mtime are the entry's own lstat values
  (ls -l semantics). The SPA grows its first split screen: FileBrowser
  is a sibling of main, not an overlay (it stays up while the user
  chats; below lg it covers the screen), opened from the sidebar
  header, the dashboard's quick action, or the command palette; it
  carries an absolute-path address bar, breadcrumbs, a dirs-first
  listing, click-to-preview, and Edit → textarea + Save + dirty
  indicator + error toasts. Leaving with unsaved edits is refused by
  disabled buttons + a toast, not a modal. highlight.js is vendored the
  sparse way — core plus exactly the languages the server's extension
  map rules, one ruling on both sides of the wire (an unmapped
  extension previews as plaintext server and client alike); tsx/jsx
  and toml register as aliases of TypeScript/JavaScript/ini, the honest
  best available since hljs 11 ships no standalone grammars for them,
  and the token theme derives from the palette's own channel variables
  so light and dark hold with one rule set. Trio: the write→read
  byte-fidelity round-trip and the list-vs-os.ReadDir differential;
  negatives cover binary and oversized previews, readonly-mode and
  symlink writes, the unreadable directory, and every kill-switch
  spelling. The differential earned its keep on landing day: it caught
  the handler's sort comparator written backwards (files first, dirs
  last) — the oracle expected dirs first and the diff flipped.

- **The dashboard's mail — chunk 4 of the dashboard epic: the Maildir
  reader, and the strictest privacy ruling of the personal trio.** The
  personal section's last placeholder is a live Maildir client: the
  mailbox rail (name, total, unread), one box's latest messages (flags,
  senders, subjects, dates), and one message with its body — three GETs
  behind the chunk-0 `personalGate` (`mailboxes`, `messages?box&limit`,
  `message?box&id`), read-only by construction because this file would
  not know how to write mail and no other verb exists. The ruling that
  separates mail from both siblings: NOBODY writes here. Not the web
  (the handlers are GETs; there is nothing to guard), and not the model
  — `personal_mail`'s Deps struct has no write hook at all, so
  `personal_write` grants nothing on this surface; the ruling is
  structural, not advisory. One privacy line goes further than
  read-only: the model reads the ENVELOPE, never the letter. The
  facade's per-message surface is `maildir.Summary` (headers, flags,
  sizes) while `Open` (bodies) stays a webui privilege — the model can
  say "you have mail from X about Y" without ever seeing the text. The
  widget renders the same honest states as its siblings — locked,
  not-configured (`mail_dir` spelled out), empty, degraded with counted
  skips — and a maximize overlay for reading long letters. Nothing can
  send, move, or mark: flags come from filenames, never written back
  (the anti-goals: no HTML mail with remote content, no sending in v1).
  Behind it, `internal/maildir` parses the on-disk format honestly —
  cur/new/tmp semantics, the `:2,` flag suffix, maildir-format
  timestamps — with a trio that pins the facade-vs-library parity after
  both read paths and the handler set (gate-off 403s, hostile box ids,
  missing dir = empty not error, a dangling symlink degrades honestly).

- **The dashboard's kanban — chunk 3 of the dashboard epic: the
  vault-backed board, and the ruling that splits it from the
  calendar.** The personal section's second placeholder is a live
  three-column board (todo / doing / done) over `internal/kanban`, the
  vault-stored list surface, with drag-and-drop moves, inline card
  edits, adds per column, and delete-with-confirm. The ruling: the WEB
  writes here. Calendar writes are commitments the model makes on the
  user's behalf, so that write face lives in the agent tool behind
  `personal_write` — but dragging a card IS the product; the human
  clicking their own dashboard needs no per-model opt-in. The master
  switch still gates every route server-side (`personalGate`, 403
  before any handler runs — the personal block is one surface, on or
  off, with no per-widget grants by the anti-goals), and every
  mutating verb composes `guard()` like every other write in the
  webserver: a cross-origin page must not be able to rearrange the
  board. Four endpoints carry it — `GET /api/personal/kanban` for the
  board, `POST` to add, `PUT /card` to move or edit, `DELETE /card` to
  remove — plus the agent's `personal_kanban` facade and `kanbantool`
  (the model's own writes DO require the `personal_write` opt-in: the
  tool mounts only when the master switch is on AND the checkbox is
  checked). Trios on both faces: the kanban package's
  facade-vs-library differential over a golden vault (column and card
  surgery, move semantics, malformed lines counted not fatal), the
  kanbantool trio (flag-off refusals, bad inputs, both write paths
  landing identical state), and the handler trio (gate-off 403s,
  guard-CSRF on the mutating verbs, endpoint-vs-library parity).

- **The dashboard's calendar — chunk 2 of the dashboard epic: the .ics
  agenda widget, the gated endpoints, and the agent's `personal_calendar`
  tool.** The personal section's calendar card (chunk 1's locked
  placeholder) is now the live agenda: the next 14 days off `GET
  /api/personal/calendar?days=N`, grouped by local day with today's
  header in cinnabar, all-day badge and location subtitle per event, a
  recurring marker (RRULE surfaces at its first occurrence — expansion is
  chunk 6), and the scan's honest accounting when a directory is
  degraded ("2 lines unparsable" instead of silently fewer events). A
  companion `GET /api/personal/calendar/range?from&to=` serves explicit
  windows for the month-grid stretch; both endpoints compose the chunk-0
  `personalGate` (403 when the master switch is off — enforced
  server-side, never just hidden in the UI), follow the usage endpoint's
  hostile-input doctrine (unparsable or non-positive days fall back to
  the default, oversize clamps; malformed range bounds fall back to
  sane windows, inverted normalize, spans cap at 400 days), and are
  READ-ONLY: the write face belongs to the agent tool, not the web UI.
  The widget keeps the honest states — locked when personal data is off
  (a 403 mid-flight folds back there too, because the switch can flip
  while the dashboard is open), "no calendar directory" with the config
  key spelled out when `calendar_dir` is unset, and zero gated fetches
  from either. Behind it, `internal/calendar` is a deliberately SUBSET
  RFC 5545 parser — line unfolding per §3.1 (the fold consumes one
  leading space; a content space needs two, which the fixtures encode),
  VEVENT identity + timing + the big three text fields, DATE vs
  DATE-TIME, `Z` vs `TZID` (unknown zones degrade to UTC with a warning,
  not an error) vs floating (server-local), DURATION (§3.3.6, months
  refused — they are not a fixed duration), all-day boundaries, and
  nested components (a VALARM's DESCRIPTION never lands on the event) —
  with the everywhere-doctrine that malformed content is
  skipped-with-count, never fatal: one bad .ics file must not take the
  agenda down. Scans memoize per file on mtime+size; a missing directory
  is an empty calendar, not an error. The write side is surgical:
  `Create` writes one-event files (atomic temp+rename, never rewriting a
  user's multi-event file to add to it), and `Update` patches the exact
  property lines inside the matching VEVENT — everything else in the
  file (RRULE, VALARM blocks, X- properties, other events) is re-emitted
  byte-for-byte modulo re-folding, DTSTAMP is bumped per §3.8.7.2, and
  the operation returns what the real parser reads back, verifying
  itself. The agent-side `personal_calendar` facade (agenda / range /
  create / update, the scheduletool shape) enforces chunk 0's ruling
  TWICE: the engine mounts it only when the live master switch is on
  AND the active model opted into `personal_read`, and every call
  re-reads both — a mis-mounted tool (stale mount after a config flip,
  hand-built engine, future wiring mistake) can neither read nor write.
  Writes additionally clear a NEW permission class, `ActionPersonal`:
  consented out of band by the config opt-ins rather than a per-call
  prompt (interactive mode does not re-ask what config.yaml already
  answered), but still folded by mode — readonly denies, because "this
  session writes nothing" includes the user's calendar. A config save
  now rebinds live web engines (`RefreshPersonalTools`), so flipping
  the switch mounts or unmounts the tool on the next turn of an OPEN
  chat, not only in new ones. Tests: the calendar package's trio (parser
  differential over golden fixtures — DST crossings, folded lines,
  all-day edges, the fold-space pin; write trio — escape/fold round-
  trips, surgical-update byte-preservation, atomic create), the
  calendartool trio (flag-off refusals leave the directory untouched;
  facade-vs-library parity after both write paths), the handler trio
  (gate-off 403s, hostile days/ranges fall back, missing dir = empty
  not error, dir emptied at runtime serves empty not stale, a dangling
  symlink degrades honestly; endpoint-vs-library differential over the
  response's own window), permission tests for the new action class,
  and engine tests pinning the mount table (both consents, either
  missing, no provider) plus the live-state re-check. Full gates: build
  PASS, vet PASS, `go test ./...` all green, trio gate 140/140, dist
  rebuilt and committed, browser-verified end to end.

- **The dashboard is the new landing page of a new chat — chunk 1 of the
  dashboard epic: shell, usage heatmap, pinned sessions.** The SPA's
  welcome branch is now a widget grid instead of a lone centered composer:
  a bigger Dodec hero, a GitHub-commit-style usage tracker, pinned
  sessions, honest locked/coming placeholders for the calendar / kanban /
  mail trio (their widgets are chunks 2-4), a quick-actions row, and the
  composer docked bottom-center with the bigger avatar. Submitting from
  the dock is the old welcome flow verbatim — `selectSession('')` +
  `sendPrompt`, then the chat view takes over — so nothing new was routed
  (there is no router; the Overlay union remains the app's navigation).
  The usage tracker is fed by `GET /api/usage/daily?days=N` (default
  371 = 53 weeks × 7, clamped at 4000; unparsable or non-positive values
  fall back to the default — a hostile value can only select a valid
  window): sessions from `sessions.created_at`, tool calls from
  `tool_runs.at`, and messages/tokens from `session_entries` payloads via
  json_extract where kind='EntryMessage' — user+assistant rows only (tool
  results are machinery, runtime riders are ambient context), with
  usage.total_tokens summing onto the day the turn completed. Every
  metric is bucketed on the UTC calendar day: SQLite's `date()` folds the
  entry timestamps' local offsets (a naive `substr(ts,1,10)` day-key
  would mis-bucket a +01:00 entry onto the wrong day), and every
  json_extract sits behind a CASE WHEN json_valid guard — json_extract
  RAISES on malformed JSON, so a corrupt payload row is skipped, never
  fatal. The response is zero-filled (a missing day means zero, not
  unknown) and TTL-cached 60 seconds, because the aggregate walks every
  entry payload; a naive Go scan over the same rows ships beside the SQL
  as both the differential test's oracle and the runtime fallback. In the
  grid, clicking a day filters the view to sessions last active that day
  — session rows now carry a machine-readable `data-mtime` (UTC
  RFC3339Nano) beside the friendly "2h ago" label, which cannot express a
  calendar day — and the heatmap scrolls to its newest weeks on mount so
  today is visible without dragging. Pinned sessions are pure
  composition over the pins/sessions surfaces that already ship: zero new
  backend. Pinned by the webserver trio: the flagship differential runs
  the SQL rollup against the naive Go scan over a fixture vault seeded
  with the cases that make naive implementations lie — non-UTC entry
  timestamps, tool-role rows, runtime riders, a corrupt payload,
  out-of-window rows, a NULL tool timestamp — across seven window sizes;
  negatives cover hostile days (0, -5, "abc", absent, 4001), corrupt rows
  skipped not fatal, and empty + degraded (nil-vault) zero-fills.

- **`judge` classifies files without loading them — `files` glob mode.**
  `code mode=judge` (and the `judge` tool) accepts a `files` glob plus the
  usual questions: the tool expands the glob (20 files default, 100 cap),
  truncates each file's head to 24KB, skips binaries, and asks the
  decision model per file in one concurrent batch (4 at a time). The
  result is one verdict with confidence per file — a classification
  question like "which of these contain a TODO?" costs one sub-cent
  round trip instead of dozens of reads filling the context. The system
  prompt routes classification questions over files to it (answers
  reported as given; grep/read fallback when no decision model is
  configured), and the judge mode's docs no longer claim Ollama-only —
  it routes through whatever jev provider is configured (api or
  ollama).

- **Compaction cuts at semantic boundaries when a decision model is
  configured.** The positional cut knows token budgets, not tasks — it
  would land between a tool call and its result and let the mid-turn
  turn-prefix summary patch the orphan afterwards (a second summarizer
  call running in parallel with the history summary). Now the candidate
  boundaries nearest the positional cut (±3, subject to the kept-zone
  constraints) are classified — "does the work just before this
  boundary reach a natural completion?" — and the cut moves to the
  closest clean one, nearest first, ties preferring the older boundary
  (more context kept). Fail-open by construction: no classifier, a
  classifier error, or nothing classified clean leaves the positional
  cut exactly as it was — the refinement can never block, delay beyond
  its own timeout, or break compaction. A refined clean boundary also
  eliminates the turn-prefix summary: one summarizer call instead of
  two.

- **`permissions.bash_risk_guard` — the decision model as a second net
  for the bash ambiguity zone.** Off by default. When enabled and a
  decision model is configured, bash commands that match neither the
  allow nor the deny list and that containment does not answer are
  classified before execution (one round trip, two questions:
  destructive? cheaply reversible?). A ≥0.70-confidence
  destructive-and-irreversible verdict tightens the decision — Ask with
  the verdict annotated in interactive mode, Deny in autonomous modes
  (the sub-agent hole: ChildPolicy's BashDefault=Allow used to run
  novel destructive commands — `git push --force`, `find / -delete` —
  silently). The contract is fail-closed toward today's behavior:
  nothing maps to Allow, every miss (unset, unconfigured, errored,
  timed out, low confidence, half-answered) is exactly the decision
  today's policy would have made, yolo skips the classifier entirely,
  and forked child gates inherit the guard. Setting the flag without a
  decision model debuglogs that the guard is inactive; a classifier
  miss debuglogs the miss. Mid-session deconfiguration is pinned by
  tests at both new jev call sites (here and compaction): the asker
  re-resolves its provider per call, so removing the `jev:` section
  surfaces `ErrNotConfigured` on the next classification — a miss
  folded into the fallback, never a stale verdict from the dead
  provider.

- **Persona settings are the defaults everywhere.** The active persona's
  Model, PermissionMode, MemoryModel, and memory toggle now define what a
  new session actually runs and what every selector shows — the "falls back
  to the startup model" gap is closed at every layer:
  - The DEFAULT persona's settings are real settings. `applyPersonaSettings`
    dropped its isDefault skip (the editor writes Model/PermissionMode for
    every persona; they were silently dead on the default one), fresh web
    engines now adopt the active persona even when it is the default
    (`liveFor` no longer skips SetPersona for it), and the memory-ops client
    routes the default persona's MemoryModel too — smart session names and
    consolidation finally run on the configured second model instead of the
    main one.
  - The memory-ops model resolves through the model catalog before the
    legacy name-swap, so a MemoryModel on another provider (a local 8B
    against a hosted main model) gets that provider's base URL, API key, and
    request hooks. Persona model swaps carry the override model's hooks the
    same way, and reverting restores the construction-time pair.
  - The web GUI shows — and writes — what the persona owns. The footer chip,
    the settings panel, and the mode switcher resolve the EFFECTIVE values
    (manual knob → persona override → project default) exactly like the
    engines do; the model picker and the mode switcher persist to the
    persona when it carries the corresponding override (the memory toggle's
    ownership rule, applied consistently); and a persona switch clears the
    stale per-run model knob so the new persona owns the defaults from the
    first render. The persona editor's memory toggle is tri-state
    (Inherit / On / Off, via `clearMemoryEnabled`) — the old binary form
    silently pinned "off" on every save.

- **`browser.headless` in config.yaml** forces the interactive browser's
  window mode past the display probe: `false` gives `/browser open` a
  visible window from DISPLAY-less TUI environments (tmux over SSH), `true`
  keeps servers/CI invisible. `A1_BROWSER_HEADLESS` still wins per
  invocation.

- **JEV is configurable from the config web server — TypeSafe API or a
  local Ollama model.** A new `jev:` section in config.yaml (and a real
  editor panel replacing the stale "JEV placeholder", which actually
  edited `judge:` — that panel is now titled Judge and points at the
  code tool's judge mode) selects the decision-model backend used by the
  two wired call sites (fetch classify, evidence verdict):
  - **`provider: api`** — the hosted TypeSafe System One endpoint
    (`api_key` / `base_url` / `model`, each falling back to the
    TYPESAFE_* environment variables; `model` defaults to `jev-latest`).
  - **`provider: ollama`** — a local Ollama chat model interrogated with
    the same noul/choice/score questions under a strict JSON contract:
    `format: "json"` constrained decoding, temperature 0, thinking off,
    num_predict capped at 512, and the same validation spine as the
    TypeSafe wire (every asked question answered, the choice drawn from
    the question's alternatives, the score inside the rubric range and
    whole, confidence required and in 0..1). Any miss is an error and the
    call site falls back to its deterministic path — a bad local model
    can never do worse than no JEV. Base URL falls back to OLLAMA_HOST
    and then `http://127.0.0.1:11434`; the model tag is required
    (pulling a local model is never a default).
  - **Resolution is live.** `project.loadConfig` pushes the section to
    `jev.Configure` on every load, and the asker the call sites hold
    resolves its backend per decision — so the web GUI's save → reload →
    next-turn flow switches providers without a restart (the fetch
    classifier rebuilds per search anyway). No `jev:` section keeps the
    env-only TYPESAFE_API_KEY behavior byte-for-byte; nothing configured
    means JEV stays off everywhere.
  - **Provider-aware timeouts.** The hosted API keeps the tuned 3s/4s
    call-site ceilings; the Ollama provider raises them to 20s (a local
    model can take seconds); `jev.timeout_sec` overrides both directions
    so fast hardware can lower the ceiling too.
  - **Editor panel.** Provider select (Off / TypeSafe API / Ollama) with
    conditional fields, a password-type API key field, positive-integer
    timeout validation, and en + zh i18n. Save-time validation rejects a
    typo'd provider with a clear message; the runtime resolver stays
    lenient (unknown provider = off, debuglog note) so a hand-edited
    config.yaml never bricks the harness.
  - New surface in `internal/llm/jev`: `Asker` (the backend-agnostic
    seam both call sites' duplicated `jevAsker` interfaces now alias),
    `Settings` + `Configure`/`CurrentSettings`, `Configured`,
    `NewConfiguredAsker`, `TimeoutHint`/`EffectiveTimeout`,
    `NewOllamaClient`/`OllamaConfig`, `ErrNotConfigured`.

- **JEV wired into exactly two places — fetch classify and evidence
  admission — with fallbacks everywhere.** The TypeSafe System One client
  (`internal/llm/jev`) existed complete and tested but nothing imported
  it; `cmd/jev` is still an empty stub by user decision (only these two
  homes). Both wirings share one discipline: **nil without
  TYPESAFE_API_KEY** (byte-for-byte pre-JEV behavior), hard per-call
  timeouts (3s classify / 4s verdict), confidence floors, and
  debuglog-traced decisions.
  - **`fetch` Phase 0 engine routing.** When configured, the decision
    model picks the search engine with one Choice question (11 criteria:
    the ten domain engines plus the merged web engine; BetterWright is
    deliberately not a choice — it is an emergency path). The pick gets
    first dibs but no veto: an empty result or engine error falls through
    to the untouched predicate order, and every failure mode of the call
    itself (no key, timeout, unknown choice) means the predicates run
    exactly as they always did. Observable via debuglog ("jev routed X
    to Y").
  - **Evidence admission for the unclassified tail.** The deterministic
    classifiers cover the major runners; `make check`, `just verify`,
    `./ci.sh` and friends recorded nothing — invisible to the verdict
    gate, forever NO EVIDENCE in contracts. When a completed bash command
    produces no deterministic records, the advisor asks one Score
    question (0 = not a check, 1 = failed, 2 = unclear, 3 = likely
    passed, 4 = clearly passed); a confident (≥ 0.6) 1 fails and 3/4
    passes, admitted as a `jev:<command-slug>` ledger record that
    ratchets like any other (a JEV pass protects; a later fail
    regresses). 0/2/any-doubt records nothing. A cheap pre-filter keeps
    `cat`/`ls`/`git status` from paying the round-trip, the advisor is
    never consulted when a deterministic classifier already spoke, and
    fail details carry the first error line plus `[jev verdict,
    confidence N.NN]` provenance. `jev:` ids are ValidCheckID-legal, so
    contracts can declare them as done-criteria.

- **Tool rows can start expanded — and do by default.** A new
  `ui.auto_expand_tool_output` config key (editable in the web config editor
  under "Terminal UI") opens every tool row by default, so file diffs and
  command output are visible without pressing Enter. The key defaults to **on**,
  so a config that never mentions it expands anyway; set
  `auto_expand_tool_output: false` to opt out. Collapsing a row still sticks for
  the rest of the session — the user's toggle always beats the config default.

- **The TUI now names what is happening.** The composer status slot used to say
  only "Calling tools…" while a tool ran. It now names the running tool and its
  target while a single call is in flight (`Running edit (internal/permission/gate.go)…`),
  falls back to a count when several run concurrently, and still ignores
  user-initiated `!cmd` runs. Read-only and other tool rows also report how much
  came back (`✓ grep EvaluateProspective (2 lines)`), so a finished row states its
  outcome without expanding.

- **File edits and reads render as cards.** `write` / `edit` tool rows render as
  a Claude-Code-style card — `✓ internal/path.go +12 -3` on the header, with the
  unified diff body carrying old/new line numbers, `+`/`-` colored against the
  theme's success / destructive roles, and a dim separator between hunks.
  `read` / `grep` rows use the same card shape with a line-number gutter instead
  of a diff: `✓ read haiku.txt (3 lines)`, `✓ grep "cursor" in . (1 lines)`.
  Added and removed lines are counted from the diff itself, so the edit stat is
  never a guess; a failed edit shows its error immediately instead of hiding
  behind the expand arrow.

- **Sub-agent branches fork from the parent trajectory.** `agent_spawn` now
  seeds the child gate from the parent's live label and shares its effect log
  (`L0c := Lp`), instead of building a fresh gate from scratch. A child can no
  longer start from an unconstrained top label, which was a laundering path for
  data the parent had already ingested. Child acceptances and rulings stay
  scope-bound, so they never cross the fork boundary.

- **Curated skill library:** 41 pre-built skills ship embedded and install to
  `~/.a1/skills/` on first run. Each is a `SKILL.md` with YAML frontmatter, a
  structured operating loop, and a `references/` directory. The harness loads
  them into the system prompt and routes by keyword trigger. Covers keel skills
  (`rigorous-coding`, `agent-orchestration`, `spec-driven-development`,
  `debugging-wizard`), language skills (Go, Rust, Python, TypeScript, C++, .NET,
  Swift, JVM, PHP, Ruby, Lua), framework skills (React, Astro, Vue, Angular,
  HTMX, Alpine), and domain skills (system architecture, API design, cloud-native,
  SRE, data engineering, LLM engineering, testing, code review).
- **Skill routing guide** in the system prompt: keel → domain → language →
  framework loading order, with rules for multi-skill stacking.

- **Skills route on their trigger keywords instead of their prose.** Every
  shipped skill has always carried a `metadata.triggers` list in its frontmatter,
  and the system prompt's routing section told the model to match against it —
  but the parser skipped the nested `metadata:` map, so the catalog shipped the
  full `description` instead and the prompt contradicted the data it was handing
  the model. The parser now reads `metadata.triggers` (quoted list, block scalar,
  or comma list) and the catalog renders it.

  The catalog shrink is the point: **~4,800 → ~2,350 tokens of every turn**, with
  no skill lost and routing *more* accurate, because a keyword list is faster to
  match than a sentence. The system prompt as a whole drops ~12.5k → ~10.1k
  tokens per turn. The `**Location:**` line is gone too — the model can derive
  `~/.a1/skills/<name>/SKILL.md` from the name, and it cost ~1,000 tokens to
  print 41 paths. A third-party skill with no triggers falls back to its
  description, so it is never silently invisible.

- **Read and bash rows are collapsed by default.** A `read` / `grep` row now
  renders as a one-line summary — `✓ read internal/permission/gate.go (3 lines)`
  — instead of a card of file content, and a `bash` row keeps a tail preview
  instead of expanding to the full retained log:

  ```
  $ go test ./... ▶
    === RUN   TestHandler193
    --- PASS: TestHandler193 (0.01s)
    … +392 more lines
  ```

  The preview is capped at the last 8 output lines with a dim
  `… +N more lines` trailer, measured on wrapped rows so one 400-column log line
  cannot blow the budget. File edits still open automatically — a diff is the
  one thing that must not be missed — and a user's own expand/collapse choice on
  any row still wins for the rest of the session.


### Changed
- **Tool surface: friction audit + polish.** All 22 registered tools audited
  against the model-facing surface; seven frictions fixed: `bash` no longer
  schema-requires a dummy `command` for ps/attach/kill (handler validates per
  mode); `context` declares the journal write params (action/file/line/
  outcome) and snapshot params (action/branch) it already forwarded but hid;
  `code` declares its mode-dependent params (questions/state/files/task/
  total/run/text) — judge/token/runtime/error/stack are now drivable from
  the schema, not description-only; `diagnostics` definition/hover labeled
  Go-only; legacy `browser` action gained an enum; `test` no longer reports
  "No test failures detected" for unrecognized runners (vitest/jest/bun) —
  it flags the format and echoes the raw output. Both prompt-ceiling tests
  re-measured and raised with reasons recorded (floor 28.5%→30%, description
  cap 14,000→14,200 bytes). Guard tests added: schema pins + testtool
  format-detection.
- **System prompt: thinking discipline.** The 5-Gate Loop is compressed
  (gates are now a capped checklist, not an elaborate constitution) and a
  "Thinking discipline" section channels deliberation: a budget tied to the
  next action, per-gate sentence caps, a ratio-based escalation signal
  ("deliberation growing while action isn't → reframe or act"), decide-once
  semantics, and a no-mid-turn-narration rule (progress lives in TODO.md and
  tool calls; visible text is results). Q&A-shaped gate residue (chart
  transcription, math recomputation) is cut; the two-strike rule, evidence
  sourcing, done-criteria audit, steelman, and triage survive in compressed
  form. Test-pinned strings preserved; new
  TestBuildIncludesThinkingDiscipline guards the block.
- `~/.a1` stays clean: startup no longer pre-creates the `bin` and
  `extensions` directories (both are created on actual use — tool download,
  extension install — and discovery already treats a missing directory as
  empty), and document rendering no longer creates an empty `fonts` cache
  directory. Fresh installs keep a home directory with only what they use.
- `a1 config` and the TUI `/config` command now start the web app on an
  ephemeral loopback port and open its `/settings` editor, instead of the
  retired standalone editor server. The webserver's `/settings` route serves
  the SPA shell (boot deep-link opens the editor).
- **Tool-surface QoL audit — description and parameter-text corrections**
  (doc/tool-audit.md). Audited every registered tool from the model's seat;
  fixed the descriptions and param texts that could produce a wrong call:
  `code` (build mode was invisible, runtime mis-grouped under text-paste,
  token described as token-count but is a budget allocator, impact/testimpact/
  judge required params unstated), `bash` (foreground 300 s timeout + clamp
  semantics, cwd/env/stdin, mode=run all undocumented), `read` (limit
  "ignored in ls/watch" was false for ls), `edit` (end_line optional,
  defaults to start_line — undocumented), `search` (limit default wrong for
  listing mode), `contract` (how evidence accrues for fixed check families;
  session-scoped spawn inheritance), `agent_spawn` ("depth floor" jargon →
  nesting-depth ceiling), `agent_wait` (12 KB truncation + result_path),
  `agent_cancel` (job_id had no description), `schedule` (cron fires in
  daemon-local time — unstated; role param "full tools" vs "approval denied"
  reconciled), `personal_calendar` (400-day range cap unstated).
- **Inbound JSON on the web API is now strict.** Unknown fields are typos or
  contract drift, not data to ignore: every decoded request body (the shared
  `decodeBody` covering prompt/ask/cancel/regenerate/edit/mode/pin/theme/
  compact/branch/snapshot/settings/personas/mail/kanban/MCP endpoints, plus
  the files-write and kanban decoders) rejects them with the existing
  `400 bad request: json: unknown field "x"` shape. A renamed Go field now
  surfaces old clients immediately instead of silently zeroing them. The
  persona PUT keeps its legacy body-carried `id` contract (promoted into the
  strict schema, not ignored), the form-encoding branch stays lenient (htmx
  `values:` clients may carry extra keys), and user config files parsed off
  disk (MCP registry, session pins/titles) are deliberately untouched —
  those must stay as lenient as the CLI that reads them. (ZCode validates
  19/20 wire domains with zod including unknown keys; this is the Go-side
  equivalent, scoped to endpoints whose clients were audited field-by-field
  against the web UI.)
- **The web UI took its role-color language from ZCode's audit.** ZCode v4.2.0's
  transcript colors every role — amber tool calls, violet reasoning, one soft-green
  waiting chip — and reads by role at a glance in long sessions. a1-web now carries
  the same idea in its own warm palette: new `--tool` / `--think` tokens tint tool
  names and reasoning blocks, the permission prompt's badge became a soft moss
  waiting chip (`.chip`), and a persistent banner dock above the composer replaces
  the silent SSE reconnect with a visible "live stream interrupted" state (toasts
  stay for transient acks). The warm-paper identity, serif headings, and config-file
  theme persistence are kept — they beat ZCode's cool grey.
- **edit and multi_edit now reject malformed payloads identically.** multi_edit
  already refused `old_str` mixed with a line range, and a range with no
  `new_str`; edit silently let the range win (ignoring `old_str`) or DELETED
  the range when `new_str` was missing. Both surfaces share one validator
  now, plus two new checks — `start_line`/`end_line` must be positive, and
  `replace_all` has no meaning on a line range. The two tools can no longer
  drift into accepting what the other rejects. `runEdit` also routes through
  the same pure `applyEdit` core `multi_edit` uses, so matching, diagnostics,
  and the fuzzy fallback exist once, not twice.

- **The system prompt got its overthink block — execution and iteration
  framed as the default bias, aimed at the flash-sized models that
  deliberate instead of acting.** Smaller models read the gate
  apparatus and decide every task deserves it: planning rounds before a
  three-line fix, ceremony after a typo. The intro now leads with the
  aphorism — "Don't overthink it. Execution and iteration based on
  reason always beat trying to get it perfect on the first try" — and
  the operational form a literal model can follow: make the sound first
  move, read the real result, adjust; a cheap action that settles a
  doubt beats another round of thinking about it; correct is reached in
  verified passes, never in a perfect plan (the block licenses speed,
  not sloppiness — verification rides inside the passes). The
  trivial/hard split grew concrete examples on the trivial side ("a
  focused edit, a small fix, a one-file change") because a bare
  "trivial" reads as "everything is hard" to a literal model, and the
  tie now goes to trivial: unsure which it is, treat it as trivial and
  let the first result re-scope you. Placement is the load-bearing
  choice — every engine (parent, sub-agents, the learning fork) builds
  its system prompt from the one template, so the intro is the single
  place the bias reaches every surface, and top-of-prompt is where
  attention sits highest. The other prompts were reviewed and left
  alone on purpose: the learning review, memory consolidation, and
  compaction templates each already carry their own anti-drift guards
  (grounded-only saves, the right to refuse, "Nothing to save."), the
  sub-agent hints are role-tight and inherit the block through the
  shared template, and the verify/contract/evidence system notes are
  mechanical nudges tuned in their own recent passes. A prompt_test
  guard pins the block and both intro changes so the wording cannot
  silently decay.

- **The tool layer got its clarity-and-tokens pass: phantom tool names
  purged from the prompt, an uncomposable mode documented, schema
  duplication trimmed, and the audit now sees the personal trio.** The
  system prompt's Tools section told the model to reach for `grep`,
  `ls`, `find`, and `judge` as if they were registered tools — they are
  modes of `search`/`read`/`code`, and a literal model burned a round on
  `tool 'grep' not found` before mapping the reference itself. The
  section now names only tools that exist: `read` mode=ls for listings,
  `search` for text/symbol/filename, `code` mode=judge for
  classification, and `git` (not bash) for git work — pinned by a new
  prompt test that fails if a phantom name ever returns. The `code`
  tool's judge line pointed at "the judge tool's schema" for the
  questions grammar, but judge is not a registered tool — the mode was
  uncomposable without the grammar it referenced; the description now
  inlines it (questions as a JSON object of name→{type: noul/choice/
  score, criteria}, then state or files) at +85 tokens, the honest price
  of a mode that works. The trims: bash and search schemas no longer
  repeat what their tool descriptions and enums already carry (mode
  semantics, glob syntax — −70 tokens together), and fetch's `body`
  param gained the description it never had. cmd/toolaudit now prices
  the personal trio and session_search too (stub deps, definitions
  only), so the audit's number reflects a personal-enabled session —
  7193 tokens across 25 tools — with the memory/agent/schedule/
  contract/budget sets documented as excluded (their constructors need
  live machinery); its differential oracle mirrors the extension. Net on
  the default set: +25 tokens for two broken references fixed, three
  schemas tightened, one gap filled.

- **Anthropic requests now send the cache-TTL beta header their markers
  require.** The client pins `cache_control {type: ephemeral, ttl: "1h"}`
  on the system block, the request tail, and the last tool — but never
  sent `anthropic-beta: extended-cache-ttl-2025-04-11`, the header that
  gates the ttl field: native Anthropic rejects a request carrying the
  field without it, and Anthropic-compatible gateways (nano-gpt among
  them) document the same pair. The header is now sent exactly when a
  marker actually carries a TTL: a structural walk (`cacheTTL()` over
  system blocks, message content blocks, and tools) decides, so a future
  marker placed anywhere turns the header on by existing, and a TTL-free
  request — compact's one-shot, or a plain 5m ephemeral — stays
  byte-identical to the pre-header era. Pinned three ways: the walk unit
  test (every marker site, the plain-ephemeral negative), a streaming
  positive through a capturing httptest server, and compact's negative.
  doc/models.md's prompt-cache scope section carries the ruling.

- **The file browser's pane now opens and closes as a guided reveal —
  the abrupt unmount is gone.** The pane used to mount with a vertical
  rise that fought its horizontal split (the chat column snapped narrow
  the same frame) and to close by simply vanishing: `filesOpen &&` meant
  unmount, and no element can animate an exit it never gets to run. The
  pane is keep-alive now — mounted from app load with `open` as a pure
  class flip, the session drawer's architecture — and one `.file-pane`
  transition (the drawer's ease-out-quint settle, 280ms) drives both
  viewports: at `lg` the reveal is a WIDTH animation, the pane growing
  from the screen's right edge while the chat reflows around it, with
  the inner column fixed-width and right-anchored inside the clipping
  shell so the content is uncovered by the sweeping edge and no glyph
  ever re-wraps mid-flight; below `lg` the full-screen sheet slides from
  the right, the way drawers slide. Keep-alive settles two behaviors as
  rulings rather than accidents: reopening returns to the folder (and
  file, and edit draft) the pane was left in — a pane you tuck away, not
  a screen you reboot — and the composer's files toggle, which never
  carried the close button's dirty guard, can no longer silently drop a
  draft, because closing no longer destroys anything. While closed the
  shell carries `inert` (out of the tab order and the accessibility
  tree) and the listing fetch is gated on `open`, so a pane nobody opens
  costs nothing; `prefers-reduced-motion` collapses the reveal to a
  frame under the existing global rule.

- **Weather and time/date became fetch subtools — ambient context is now
  empty by default.** Both used to ride the runtime-context rider: a fresh
  clock stamp on every turn and, when configured, a weekly Open-Meteo
  forecast, persisted into history where they stayed at cache-read price
  forever — and the forecast needed `weather:` config (enabled + latitude +
  longitude) nobody wanted to maintain. Both are fetch engines now, first
  in the router's priority order: `"what time is it"` answers from the
  local clock with zero network (weekday spelled out, ISO week, zone named,
  UTC companion line when the offset is non-zero; `"time in Tokyo"`
  geocodes the place through Open-Meteo's free keyless geocoder and answers
  in its zone, degrading to the local answer rather than erroring), and
  `"weather"` / `"weather in Reykjavik"` geocodes the named place — or
  auto-locates via IP geolocation (ipwho.is with an ipapi.co fallback) when
  the query names none, so it works with no configuration at all — then
  renders the same compact 7-day forecast block the rider used to inject,
  TTL-cached 30 minutes per place with stale-degrade on refetch failure.
  Predicates are deliberately tight because a matching engine always
  answers and the router never falls through past it: the time shapes are
  end-anchored or question-headed (`"what time is it"`, `"today's date"`;
  `"what is the time complexity of quicksort"` and `"compile time in go"`
  correctly do not match), and the weather engine carries a dev-signal
  veto so `"open-meteo api docs"` routes to the docs, not the forecast.
  Consequences, in order: the rider is now only the change-gated memory
  bundle and delivered job notices, and a turn with neither appends no
  rider at all (an empty user message would cost a cache-write round for
  zero content); `internal/weather` and the `weather:` config block, its
  config-editor panel, and the `WithWeather` plumbing through session,
  controller, and webserver are gone (yaml parsing is non-strict, so an
  old `weather:` block in config.yaml is simply ignored, and the next
  full-document editor save drops it); and the system prompt + the fetch
  tool description now tell the model no clock is injected and to fetch
  one before date-, time-, or weather-sensitive work. Pinned by engine
  tests (predicates, place extraction, geocode + forecast + IP fixtures
  against httptest servers, cache behavior, stale-degrade, truncated-array
  rendering), updated rider tests (empty-rider skip, change-gate), and the
  cache-stability contract, which now asserts the clock appears in NO
  request message and the cross-turn delta is exactly final assistant +
  new prompt.

- **/context shows the prompt-cache read/write split live.** The breakdown
  ends with a provider-reported section — `last request` (the live number)
  and `session` (every reported request summed) — each rendering
  `read · write · fresh` with the hit-rate percentage, so watching the
  cache work no longer means digging through the Anthropic console. The
  buckets come from the usage that rides assistant messages and are
  disjoint by construction (`llm.Usage` splits providers that fold cache
  into prompt_tokens back apart), so read+write+fresh is the whole prompt
  and the percentage is what caching actually answered. The section only
  appears once some request has reported a cache bucket: providers without
  prompt caching keep /context estimate-only instead of printing a
  permanent misleading `0% hit`. The category table above it is unchanged
  and still labelled as the byte-ratio estimate it is — the new section is
  explicitly marked `provider-reported, exact` so the two claims cannot be
  conflated. Pinned by tests for the hit-rate math, the last-is-newest
  selection, and the absence case.

- **The executor refuses tool calls that arrive with no arguments.** Long
  sessions occasionally put a literally empty argument object on the wire —
  a `read {}` that executes, fails the tool's own "path is required" guard,
  and renders as a `✗ {} ▼` row naming nothing. The empty call comes from
  the model side (a model at the edge of a huge or just-compacted context,
  or a gateway collapsing arguments it could not parse) — every
  harness-internal path was verified to preserve arguments verbatim — but
  the harness answered it badly: a round was burned to rediscover the bare
  tool error, and that error gave the model nothing to correct against, so
  a model that believes it sent the arguments retries identically and the
  error rows accumulate. A guard in the executor now refuses the call
  before permission and execution whenever the arguments are blank, null,
  or `{}` and the tool declares required parameters; the refusal names
  every required parameter and shows the shape to re-issue ("tool 'read'
  was called with empty arguments ({}) and was not executed — it requires
  \"path\". Re-issue the call with its arguments as one JSON object, e.g.
  {\"path\": <value>}"), and the raw arguments land in the debuglog so the
  next report carries wire evidence. Non-empty arguments always pass:
  mode-dispatched tools accept shapes their schema cannot express (`read`
  with `mode=ls` lists the cwd with no path), and a non-object argument
  stays the tool's own parse error to report in its own voice. `ls`
  stopped declaring `path` required alongside this: an empty path
  resolves to the cwd, and a schema the implementation disproves is
  exactly what the new guard would have tripped on. Pinned by executor
  tests (empty object, blank, and null refused without running; a
  non-empty object and a nothing-required tool pass through; every
  required parameter named in the refusal) and an ls test holding both
  halves of that schema honesty.

- **Yolo mode turns the bash sandbox off.** Containment exists to
  substitute for human approval, and yolo withdraws approval wholesale —
  walls standing in for prompts nobody is sending just get in the way
  (writes outside the workspace an inspection workflow needs,
  no_new_privs on the child, network egress cut). Three pieces had to
  agree, or one of them would lie about walls the others never raised:
  - **The gate stops claiming containment.** `sandboxEnforcing` returns
    false for a yolo policy, so checkBash's containment branch never
    answers with a "sandboxed: writes confined" note on a run that
    executes untcontained. The decision is unchanged — yolo folded the
    would-be Ask to Allow anyway — what changes is the gate no longer
    misreports the mechanism. Switching out of yolo re-arms containment
    immediately (every mode switch rebuilds the gate).
  - **The bash tool compiles no profile** for foreground and background
    shells alike; without the background half, a detached command
    launched from a yolo turn would have been the one place the sandbox
    kept enforcing.
  - **The live mode reaches the tool.** The executor attaches the session
    gate's mode to the tool context (`tooldef.WithPermissionMode`, a
    string on purpose — tooldef sits below permission in the import
    graph), so a shift-tab cycle or a web dropdown flip is honored
    mid-session without a config rewrite; the config file's
    `permissions.mode` stays the fallback for engine-less invocations.

  What still fires in yolo is the regex deny list (sudo, rm -rf,
  curl|sh) — yolo is deliberately a mode rather than an allow-all flag,
  and the deny rules live in the gate, not the sandbox. The web mode
  switcher's yolo line now says so ("no prompts, no bash sandbox —
  dangerous, denied tools stay denied"), and the persona editor's mode
  picker matches. Pinned by tests on both sides of the agreement:
  `sandboxEnforcing`/checkBash notes in permission, profile suppression
  (context mode, config mode, interactive still compiles, off stays off)
  in bashtool.

- **Web chat no longer depends on htmx.** The sidebar fragment swap, the prompt
  and permission round-trips, and mode switching all go through `fetch` now.
  htmx's `ajax()` resolves to `undefined` with `swap:"none"` and to an XHR
  otherwise, so it could never return a parsed JSON body — which is why the
  stop button used to 404 and lock the composer until the turn ran to
  completion. htmx is no longer loaded from a CDN, and the live stream was
  already a hand-rolled `EventSource`.

- **Current date and time in every turn's context.** Each LLM request now leads
  with a system message carrying the full date, weekday, clock time, ISO week,
  and timezone zone (e.g. `Friday, 9 October 2026 (20:56:43), 2026-10-09 (ISO
  week 2026-W41, zone CDT)`). The stamp is regenerated per turn, so long-running
  sessions no longer drift from the wall clock, and relative phrasing
  ("yesterday", "next sprint") resolves against a real date instead of the
  model's training cutoff. Applies to the TUI, `a1 run`, and sub-agents.

- **Compaction has three modes and the decision model is the default.**
  `compaction.mode: jev | llm | off`. The LLM summarizer is untouched — it *is* the
  `llm` mode. `jev` replaces the summary with a per-chunk keep/omit decision, so
  compaction stops paying twice (an LLM call to write prose, then context tokens
  for that prose). Safety rules run **before** the model is asked, so no verdict
  can override them: user and system messages are never omission candidates, and an
  uncertain answer keeps the chunk. Falls back `jev` → `llm`, **never** → `off`: a
  config gap must not become a session that silently overflows.

- **Auto-learning is opt-in, and the decision model can skip pointless reviews.**
  It was gated only on "a skills directory is configured", so configuring a
  directory for *reading* was treated as consent to write into it. A `learning:`
  section now exists (`enabled`, nil ⇒ off; plus per-substrate overrides and
  `interval_turns`), with a web panel. Each fire is additionally gated by a
  question over a clipped turn summary, so a confident "no" skips the review.

- **`edit` no longer dead-ends, and `search` covers two everyday queries.** A
  failed edit used to answer "old_string not found", whose only recovery was a
  shell heredoc — so one wrong space became a 700-character Python script in the
  transcript. A miss now names the closest lines, an ambiguous match lists each
  occurrence, and two new hatches remove most of the need: `start_line`/`end_line`
  to replace a known range, and `fuzzy` to match ignoring leading whitespace while
  **keeping the file's own indentation**. `search` gained `exclude` ("where is X,
  but not in tests") and `count` (per-file numbers instead of lines).

- **Tool output is capped for the model, with `readable` tools exempt.** A `read`
  result is the content the model asked for; truncating it is a wrong answer plus a
  second read. Output-producing tools (`bash`, `fetch`, `search`) keep their tail
  behind a marker naming the line count and how to get more.

- **Memory merges no longer concatenate.** `Merge` was purely additive, so "deploy
  target is staging" plus "deploy target is production" produced a note claiming
  both. A correction now replaces. The detection is deliberately narrow — same
  subject, identical prefix, different final token — because a wider rule swallowed
  additive facts, and losing information is worse than carrying a stale value.


### Fixed
- **Allowlist git hole plugged.** The prefix regex `^git (status|diff|log|
  show|branch|rev-parse|describe)\b` matched `git branch -D x` (branch
  deletion) and `git log --output=f` (file write) — a prefix match cannot
  express those constraints. diff/log/show/branch left the prefix allowlist;
  the semantic read-only classifier judges them precisely instead
  (status/rev-parse/describe stay — read-only for any arguments). Edge:
  operators with BashDefault=Deny must re-add an allow entry for those
  subcommands if they want them back.
- **Surgical edits no longer convert line endings.** `edit`/`multi_edit`
  matched on LF-normalised text but wrote the result back as LF, silently
  rewriting whole CRLF files as a side effect of a one-line change. The
  dominant line ending is now detected per file and restored on write
  (sed-level byte fidelity).
- **Force-compact no longer races its own completion flag.** `StartForceCompact`
  fired the done callback before the deferred flag clear, so observers of the
  completion callback could still see the controller reporting "compacting".
  The flag is now cleared before the callback fires.
- **`truncate` can no longer split a UTF-8 rune.** Cutting MCP server/tool
  output at a byte budget could land mid-rune and emit invalid UTF-8 into
  logs and model-visible tool detail; the cut now backs off to a rune
  boundary. (Shaken out by the new property-based test suite.)
- **Session directory names fold control characters.** `ProjectDirName`
  passed NUL and other control runes through into the `~/.a1/session/<name>`
  directory component; they are now folded to `-` like path separators, so
  every encoded name is a legal single path component on all platforms.
  (Shaken out by the new property-based test suite.)
- **`make test` works on hardened distros with a noexec `/tmp`.** When
  `/tmp` is mounted `noexec` (e.g. Artix with a tmpfs `/tmp`), `go test`
  builds each test binary under GOTMPDIR (default `/tmp`) and then cannot
  exec it — `fork/exec /tmp/go-build.../X.test: permission denied` — so the
  whole suite dies before a single test runs. The `test` target now creates
  a scratch dir inside the repo (`.gotmp/`, on an exec-able filesystem),
  points `TMPDIR`/`GOTMPDIR` at it for the duration of the run, and removes
  it afterwards. Removal is `chmod -R u+w` followed by `rm -rf`, because Go
  populates a read-only module cache under the agent tests' throwaway `$HOME`
  (which lives under TMPDIR) that defeats a plain `rm -rf`.
- **Tests that build and run throwaway binaries no longer need an exec-able
  `/tmp`.** The `make test` scratch dir masks the problem suite-wide, but a
  bare `go test` (or any single-package run) still lands `t.TempDir()` on a
  noexec `/tmp`, so every test that materialized and exec'd a binary there —
  the extension loader, the agent extension runner, the cmd bootstrap PATH
  stub, the toolaudit build dir, the bashtool fake-git tree, and the
  toolmanager fake-bun tree — died with `fork/exec ...: permission denied`.
  Added `internal/testutil.ExecDir`, which probes `os.TempDir` → the repo's
  parent → `GOTMPDIR` → the test binary's own tree for a filesystem the kernel
  will exec from, and pointed those six suites at it. The suite is now green
  under a bare `go test ./...` as well as `make test`.
- **Test suite no longer depends on go test's work dir being outside the
  git repo.** Tests asserting outside-repo behavior (git branch detection,
  workspace-root resolution, snapshot/diffreview git errors, project-context
  file ordering, the diffpane non-repo git error, permission workspace
  resolution) used `t.TempDir()`, which lands inside the repo when GOTMPDIR
  is inside the repo — the common case under a noexec `/tmp`. Git detection
  then walks up, finds the repo, and the assertion fails. Added
  `internal/testutil.NonRepoDir` (a directory guaranteed outside the repo
  regardless of GOTMPDIR) and pointed the affected tests at it. Also fixed
  `browsertool`'s screenshot-path test, which hardcoded the `/tmp/` prefix
  though the path follows TMPDIR (now checks the base name), and restored
  the versioned README header (`# A1 v2.0.1`) the parity test enforces —
  the banner redesign had dropped the version, and the test now locates the
  header instead of assuming line 1.
- **YOLO mode no longer dead-ends at the 64-round cap.** `maxRounds`
  (default 64) was applied under every gate, so `a1 run --yolo` hard-failed
  with `ErrMaxRounds` after 64 tool rounds — and the TUI still surfaced a
  "continue?" prompt under yolo. The round cap now honors the same
  unrestricted-gate exemption as the `maxToolCalls` budget: under yolo
  (AllowAll, an armed session-allow override, a yolo/dangerously StaticGate)
  the cap is lifted and the turn runs until the model stops requesting tools.
  Non-yolo behavior is unchanged (cap + continue-ask intact). Regression
  test: `TestLoopMaxRoundsUnlimitedUnderYolo`; the round-cap tests now use a
  permit-but-not-unrestricted test gate so they keep exercising the cap.
- **`write` no longer silently truncates on an omitted `content` key.**
  `{mode:"write", path:"x.go"}` without `content` created/truncated an empty
  file; the handler now checks raw-JSON key presence and errors with the
  `content:""` escape hatch.
- **Memory-loop inlet test made environment-independent.**
  TestLoopMemoryInletInjectsIntoModelRequest failed whenever go test's work
  dir landed inside the repo (GOTMPDIR under a noexec /tmp): the session cwd
  sat under a git root, the inlet flipped to project mode, and project mode's
  scope filter dropped the user-scope memory the test seeds. The test now
  pins a never-git cwd so the inlet runs in companion mode regardless of work
  dir. The agent package is green.
- **Prompt fixed-floor ceiling re-measured** (28% → 28.5%) after the
  contract tool's evidence-accumulation guidance pushed the floor past the
  creep guard; the reason is recorded in the test comment.
- **fuzzy matching tolerates trailing whitespace too.** The whitespace-only
  miss diagnostic compares with `TrimSpace` on both sides, but fuzzy ignored
  leading whitespace only — a trailing-space mismatch was diagnosed as "use
  fuzzy", and then fuzzy failed the very case it had suggested. Miss reports
  also stop suggesting fuzzy when it is already set, instead of sending the
  model in a circle. A fuzzy match no longer consumes the file's newline
  after the matched span, so replacing a line no longer eats the file's
  trailing newline as a side effect.

- **`diagnostics` + `multi_edit` are verified as a loop, not just as tools.** Unit
  tests proved each parses its input; nothing proved the pair forms a working
  workflow. `TestDiagnosticsEditLoop_EndToEnd` now breaks a call site, has
  `diagnostics` name it (`use.go`, `OldName`), fixes it with `multi_edit`, and
  confirms the same tool reports clean — pinning the real `go vet` output shape
  (package header, then `vet: file:line:col: message`) that the parser has to
  survive.

- **The system prompt now names `multi_edit` and `diagnostics`.** Both tools
  shipped and worked, and both went unused — a tool the model has never been told
  about is a schema it will not reach for. The `# Change` section now says to
  refactor across files with `multi_edit` (validates everything first, so a stale
  `old_str` cannot leave the tree half-changed) and to run `diagnostics` after a
  non-trivial edit rather than learning from a failing test several turns later. A
  test pins the guidance so it survives future edits to the template.

- **Tool descriptions trimmed back to 8,555 tokens (26.1% of a 32K window).** The
  two tools added this session cost 570 tokens and pushed the fixed floor from
  8,201 to 8,840 — nearly exhausting the 28% guard that exists to stop exactly
  this. The cut was the *persuasive* half of each description ("use this before
  claiming a change works"), not the operational half: a schema has to say what a
  tool does and what its fields are; arguing for its use is the system prompt's
  job. `script` 1934→1433 bytes, `multi_edit` 351→273, `diagnostics` 292→164. A new
  guard caps total description bytes so the set cannot creep back.

- **The test suite no longer flakes.** Failures were never one test: across five
  full runs, six *different* tests failed once each, which is the signature of
  resource starvation rather than flakiness. `go test ./...` runs up to GOMAXPROCS
  packages at once — 22 on a 22-core box — and the bridge tests (`matrix`, `stoat`)
  spin real HTTP servers whose goroutines then get starved past even a 10s wait.
  `make test` and CI now cap package parallelism at 8, which measured 0 failures
  across 5 runs against roughly 1 per 6 at the default, with no meaningful
  slowdown. Ruled out first: tight Eventually budgets, file-descriptor limits, and
  a data race.

- **`a1 eval history` reads back the golden set.** `eval_runs` had a writer and no
  reader, so the suite was effectively write-only — and because a free-tier key cuts
  a 20-task sweep short, the interesting question is where the *union* of several
  runs stands, not what the last invocation printed. `a1 eval history [--variant X]
  [--json]` reports the latest result per task, so `--only` chunks compose into one
  number. Rounds-to-green averages over green tasks only (a failure contributes 0
  and would understate the passing ones), and a history mixing models is flagged
  rather than silently aggregated.

- **`a1 eval golden` can pace itself and retry rate limits.** A 20-task suite is
  20 conversations back to back, and a free tier returns `429` about two-thirds of
  the way through — the first real run stopped at 13 of 20. `--pace SECONDS` spaces
  the tasks and `--retry-delay SECONDS` re-attempts one that was throttled (capped at
  3, and matching only 429 / rate-limit phrasings so a compile failure is never
  retried out of sight). Pacing buys headroom but does not make a free key finish 20
  tasks; batching with `--only` does.

- **Decision-model confidence floors live in one place.** Four gates had been
  silently dead from the same mistake: the wire sends a bare probability with no
  `confidence` field, so `Certainty()` falls back to `max(p, 1-p)`, and a floor
  written as though confidence were 1.0-scaled discarded every verdict. All six
  sites now name a shared constant (`FloorStandard` 0.55, `FloorLenient` 0.30,
  `FloorConservative` 0.70) instead of a literal at the call site, with the
  measured range documented beside each. Learning admission deliberately uses the
  strictest tier: it *skips* work, so a wrong skip loses a durable lesson while a
  wrong review only costs a fork.

- **New `multi_edit` tool: refactors land atomically, or not at all.** Chaining
  several `edit` calls already worked — the executor runs a turn's calls in order —
  but it was not atomic: when the fourth of five failed to match, the first three
  stayed applied and the tree was left half-rewritten. `multi_edit` resolves every
  edit against in-memory content first and touches disk only if all of them
  succeed, with the error naming which edit failed and why. Successive edits to one
  file compose in order, and it takes the same fields as `edit` (old_str/new_str,
  start_line/end_line, fuzzy) rather than duplicating the matching rules.

- **New `diagnostics` tool: the harness now asks the compiler, not just reads
  text.** Every other tool treated code as strings; a model that broke a signature
  learned about it turns later, from a failing test, if at all. `diagnostics`
  runs `go vet` (default) or `go build` over a path or the whole module and returns
  `file:line:col` problems in one round trip — judgment-free feedback that composes
  with the contract gate. It shells out to the Go toolchain rather than gopls, so
  there is no extra binary to install or version-match; an LSP backend can replace
  the command layer later without changing the tool's contract.

- **`a1 eval golden` reported zero tokens for every task.** The golden set ran
  and scored correctly, but `tokens` was always 0 while the session files held real
  counts (~10.8k each). `llm.Message.Usage` is `json:"-"` — a live-only field, so a
  session written to disk and read back has a zero struct there — and the counts
  ride `SessionMessageEntry.Usage` instead. The scorer read the wrong one. Verified
  end-to-end at 10,860 tokens on a re-run.

- **CI is green again.** 116 files were unformatted (gofmt, and 83 more under the
  project's actual formatter set — gofumpt + goimports + golines), which failed the
  lint job on every run. The nightly `golden` workflow had failed three nights
  running with `ripgrep (rg) not found in PATH`: `searchtool` shells out to it, and
  neither workflow installed it. Both now do.

- **Forgetting a memory returned HTTP 500, so memories could not be deleted from
  the UI.** A persona store runs on the vault's SQLite handle, which sets
  `foreign_keys=1`, and `rehearsals.memory_id` carries `REFERENCES memories(id)`.
  `Forget` deleted the parent row first, so every delete violated the constraint.
  Children now go first. Pinned by `TestForget_WorksWithForeignKeysOn`, which opens
  a handle with foreign keys ON — the configuration the plain path never exercises.
  `OpenIn` also rejects a namespace containing anything outside `[A-Za-z0-9_]`,
  because the namespace is spliced into table names and a `-` surfaced as
  `near "-": syntax error` on the first query.

- **The activity heatmap reported 1.8 billion tokens.** `usage.total_tokens` on a
  message is the size of the *context that produced it*, not what that message
  cost — so a 20-turn session repeats ~9k on every turn, and summing attributed
  ~180k to a conversation that peaked at 9k. Measured against a real vault the
  figure was **274x** the honest one. Both the SQL rollup and the naive scan now
  report the **peak context reached per session**, credited to the day that peak
  landed on. The grid spans the full card again: week columns are fluid (they share
  the row instead of a fixed 12px lattice that left a third of the card empty),
  keeping the 53-week window, and cells are `aspect-square` so the column width
  decides the row height — perfect squares at every card size. The previous fixed
  container height made them rectangles that changed shape as the card resized.
  Tracks are CSS grid `repeat(N, minmax(0, 1fr))` rather than flex: 53 flex-basis
  columns cannot divide a card width exactly, so their sum overflowed by a
  sub-pixel and the scroll container clipped the last column's edge. `minmax(0,…)`
  lets each track shrink below its content, so the total fits by construction. The
  dashboard also widened to `max-w-6xl` — 53 square cells want the room. The widget
  grid moved from 3 columns to 6 so every ratio lands on a whole track instead of
  leaving a third unused: usage 4 + pinned 2, kanban the full row, and the calendar
  and mail card an even 3 + 3.

- **Clicking a message block selected nothing, so Ctrl+Shift+C copied the wrong
  one.** Blocks are laid out with a one-row spacing gap that belongs to no entry
  by the list's own contract — and with one-row blocks that made every OTHER row
  dead. A click landing there resolved to no entry, no selection was recorded,
  and the copy chord fell back to the last block, which is indistinguishable
  from the feature being broken. The list keeps its exact contract (its tests
  pin that a spacing row belongs to no entry); the click is now forgiving by one
  row, because a user aiming at a block should not have to hit its exact row.
  Rows outside the content still select nothing.
- **Ctrl+Shift+C never copied a block.** xui's `CtrlC()` returns true for ANY
  `ModCtrl+c` — shift included — and the stop/quit handler ran before the copy
  handler, so the chord was claimed by "cancel the turn" and a copied block
  never happened. Worse, most terminals without the kitty keyboard protocol send
  the same byte (`0x03`) for both chords, so the modifier never arrives at all.
  Three fixes: the copy chord is now offered *before* the Ctrl+C handler; when
  nothing is running, a plain Ctrl+C with a selection copies it (the fallback for
  terminals that cannot distinguish them); and the copy handler reports
  UNHANDLED when there is nothing to copy, so the fallback cannot eat a plain
  Ctrl+C and make quitting impossible.

- **Mouse clicks never reached the message blocks.** They were used only for
  the wheel and drag-selection, so every block's own click handling — a bash
  block's expand/collapse on its title, an agent block's tree toggle — was dead
  in the TUI. Selecting a long bash command without being able to expand it is
  half a feature. Clicks are now dispatched to the block under the cursor in the
  block's own coordinates; the title toggles, the body stays a selection surface
  so dragging text inside the output never collapses it.

- **Two clipboard-image tests failed for anyone on a real desktop.** They
  asserted the clipboard read reported `ErrUnavailable`, which holds only on a
  bare CI runner — the actual reader shells out to `wl-paste` / `xclip` /
  `pbpaste` and succeeds on any developer machine, so `make test` was red for
  every user while green in CI. The read is now an injectable seam on the
  composer: the tests pin `ErrUnavailable` explicitly and pass on both.

- **The block-selection highlight was invisible on most themes.** It painted a
  hardcoded dark green tuned for one palette; on any other it was a tint you
  could not see, so a working selection looked like no selection at all. It now
  uses the theme's own `SelectionBg` token.

- **Up/Down history browsing cost one press per LINE, so a draft looked lost.**
  The arrows walked the *recalled entry's* wrapped rows before stepping between
  entries, so a three-line command in history took three Ups to leave and three
  Downs to get back — the draft was not destroyed, just several presses away,
  which reads as "my text is gone". While browsing, the arrows now step entry by
  entry, one press each, and the draft returns on the first Down past the newest
  entry. A multi-line *draft* still keeps ordinary caret motion: Up moves the
  caret and only recalls history from the first visual row, so the readline
  contract is intact in both directions.

- **The TUI ignored persona defaults on startup and on switch.** `resolveModel`
  returned the controller's boot-time model without ever consulting the active
  persona, so a TUI started while a persona with its own model was already
  active ran the startup model until the user re-picked that persona to remind
  it. The persona's model now wins at every session open, and `SetPersona`
  refreshes the controller's cached model so the composer label and the
  footer's context-fill denominator describe the model actually in use. A
  persona without an override keeps the previous behavior, and a resolver miss
  (a stale model name) degrades to the startup model rather than bricking the
  session.
- **The first Ctrl+C quit the TUI during a slow first token.** The stop/quit
  split existed and worked, but `IsBusy()` derived everything from the
  transcript — and between submitting and the first streamed token the model is
  thinking, nothing is streaming, and no tool is running, so the first press
  took the quit branch. A submit-to-first-token bridge now covers that gap: one
  tap cancels the turn, two within the window exit. The bridge retires as soon
  as the transcript has something to report, so a later turn can still quit.
- **A long bash command claimed most of the viewport.** Only output had a
  collapse budget; a multi-line heredoc or a flag-heavy one-liner rendered in
  full before a single line of its result appeared. Collapsed rows now bound
  the command to two wrapped rows, keeping the HEAD (a command's identity is
  its verb and first arguments) and disclosing the hidden count. Expanding
  still reveals the whole thing, and the toggle affordance now appears when the
  command alone is truncated — previously that state showed an arrow only if
  the block also had output.

- **Memory consolidation was instructed to emit invalid JSON, so it never
  harvested.** `prompt/memory-consolidation.tmpl` is `go:embed`-ed raw and
  never executed through `text/template`, yet it carried text/template
  escaping: every JSON example showed doubled braces (`{{"ops":...}}`), which
  `json.Unmarshal` rejects at the first `{`. The outlet logged a parse
  failure on every turn and wrote nothing — memory looked wired up and
  silently stayed empty. The template's examples are now single-braced, and a
  test feeds the prompt's own JSON back through the real parser so the two
  cannot drift again.
- **Every "never ask" mode now actually drops the bash sandbox.** Three gaps,
  fixed together under one predicate. (1) The gate side keyed suppression on
  `Mode == yolo` alone, so `dangerously_allow_all` and `allow_all_session` —
  which short-circuit every rule and never prompt — still reported
  `Sandboxed()`. (2) The exec side (`bashtool`) read only the config mode, so
  the same flagged runs compiled a real containment profile. (3) The executor
  attached the live mode from `ModeOf`, which returns "" for the shapes that
  promise the most: `a1 run --yolo` builds a bare `AllowAll`, and an armed
  session override reports its inner gate's mode. The result was walls around
  a door nobody was guarding. Now `Policy.Unrestricted()` is the single
  predicate: `sandboxEnforcing` consults it, `bashtool.sandboxSuppressed`
  consults it, and the executor marks the tool context `yolo` for any
  `permission.Unrestricted` gate — so a switch made from the shift-tab cycle,
  the web footer pill, the settings row, or a persona's permission override
  reaches the exec side on the next tool call. Prompting modes keep their
  containment exactly as before, pinned by control cases.

- **`models[].headers`: per-model extra HTTP headers on every provider
  request.** Gateways like nano-gpt route on headers, not keys — the
  same `api_key` can fan out to different upstreams by
  `X-Provider: munito`, and until now a1 had no way to say that. The
  new `headers:` map on a model entry is stamped onto every request
  that model makes (chat, compaction, all four routers: OpenAI,
  OpenAI Responses, Anthropic, Gemini), applied after the client's own
  defaults so a configured header can add — or, when a gateway demands
  it, override a built-in like `Authorization` or `Anthropic-Version`.
  The config editor grew the matching surface: an "Extra headers"
  field on every model card with `[header] : [value]` rows, an
  "Add header" button, and blank-name rows skipped on save. Header
  names and values are trimmed at parse; the header-free wire stays
  byte-identical to before. The editor save carries the file's
  headers the way it carries api_keys, so a stale page cannot silently
  strip them; an explicit empty map clears.

- **The config screen's empty-stats state no longer renders
  "[object HTMLDivElement]" as literal text.** `renderStats` built its
  "No tool usage recorded yet" placeholder with `el()` — which returns a
  DOM element — and then assigned it to `innerHTML`, which stringifies
  it. The state every fresh setup lands on showed the stringified
  element instead of the message (surfaced by the dark-theme browser
  pass's vision check; the bug was theme-independent). `replaceChildren`
  now takes the element the way the populated path already did.

- **The light/dark choice persists to the config file — and the config
  screen follows it.** The web GUI's theme used to live only in the
  browser's localStorage, and the `/settings` config editor (a separate
  document with its own hardcoded light palette) never followed it at
  all: pick dark in the chat, open the config screen, get paper. The
  choice now lives in `web.dark_mode` in config.yaml — exactly the key
  the user asked for, "toggled on and off in the config file by pressing
  the webui button": `PUT /api/theme` writes it from the sidebar's theme
  button and the Settings picker (`true` dark, `false` light, absent =
  follow the OS; "System" removes the key), guard()ed like every other
  mutating verb but deliberately NOT personal-gated — a UI preference is
  not personal data, and a locked dashboard must still honor a dark
  choice. Both serving paths stamp the key onto their documents'
  `<html>` tag server-side (the chat page via `themedPage`, the config
  screen via its own `applyPageTheme`), so the first paint is right in
  every browser — no flash, no round-trip — while localStorage stays as
  the boot cache and dev-server fallback, synced whenever the server
  stamps. The config screen also gained the chat UI's dark palette
  token-for-token (warm charcoal; the handful of baked values — filled
  button text, placeholders, the save bar's glass, the danger hover —
  were promoted to tokens so the swap covers them), a boot script with
  the same precedence chain (server stamp > stored choice > OS), and
  attribute-selector re-tints for the inline dodecahedron's baked
  strokes. The editor's full-document save cannot wipe the key: the
  configserver carries `web.darkMode` the way it carries `tools` and
  per-model `api_keys` (the editor has no theme form — the chat UI's
  button owns the field), belt-and-braces with the editor JS
  round-tripping it too. A failed persist surfaces as an error toast
  ("Theme not saved to config.yaml — …") via a CustomEvent channel —
  the local apply already happened, so honesty is the toast. Pinned by
  the project trio (parse absent/true/false, surgical set/toggle/
  remove, sibling-key and comment survival, empty-block pruning), the
  configserver trio (dark/light stamps, unstamped-no-choice, malformed
  config degrades, boot + palette markers, the editor-save carry), and
  the webserver trio (persist-and-stamp arc through the real routes,
  empty-means-system, unknown theme 400, cross-origin 403, projectless
  500, unstamped-when-no-choice).

- **A floating DATE-TIME UNTIL is UTC on every machine, not just UTC
  ones.** `parseUntilDateTime` read the Z-less spelling in `time.Local`
  while its own doc comment — and the pinned test — said lenient UTC. On
  a UTC host the two coincide, so every gate passed and the bug shipped;
  on any other zone the series bound slid by the zone offset and the
  recurrence ended an hour early or late (caught by `make test` on a
  machine outside UTC; reproduced under `TZ=Europe/Madrid`). Both
  spellings now parse in `time.UTC` outright, and the test pins the
  parsed bound's Location, not just its instant — a Local parse is
  pointer-distinct from UTC even where the instants coincide, which is
  exactly where this bug hid. The package's other `time.Local` uses are
  deliberate and symmetric (floating DTSTART anchors in the server's
  zone, expectations built in the same zone); this was the one true
  asymmetry.

- **The webserver's hostile-range test no longer anchors in the LMT
  era.** `TestCalendarHostileInputsFallBack_Negative` pinned its
  absurd-span case at `from=1900-01-01` and compared exact instants
  round-tripped through the JSON response — but pre-1972 zone history
  can carry sub-minute LMT offsets (Madrid's was −00:14:44), and
  RFC3339 serializes offsets to minute precision, so the instant came
  back 44 seconds short and the pin flaked on every machine whose zone
  history reaches 1900 (found by the same timezone sweep, under
  `TZ=Europe/Madrid`; the handler was never wrong — only the test's
  anchor was). The case now anchors at 1980, past the last sub-minute
  offset in tzdata (Liberia's, 1972), keeping the exact-instant
  assertion and moving the 400-day-cap expectation to 1981-02-04.

- **An all-day event on the agenda window's first day is in the
  agenda.** The overlap filter compared `end.After(from)` with
  `end == start == from` for a zero-End all-day event — midnight
  against midnight, always false — so "today" windows dropped today's
  all-day events entirely, the opposite of the doc comment's own
  claim ([its day, next midnight)). The filter now spans an all-day
  event to next midnight (calendar-day arithmetic, so DST cannot shave
  it short), and the master filter and the RRULE occurrence filter
  share the one helper — the semantics cannot drift apart again. Pinned
  by the golden windows differential and a dedicated first-day case.

- **Preset JSON goldens carry the personal read/write flags.** Chunk 0's
  `PersonalRead`/`PersonalWrite` on `llm.ModelConfig` changed the struct's
  JSON shape, which broke the byte-exact round-trip goldens in
  `internal/project/model` (the literals pin field order as part of the
  contract). The goldens now include both flags in struct position; the
  round-trip itself was never wrong — only the pinned bytes were.

- **The test-trio audit's found-along-the-way bugs are all fixed (17 finds
  + 4 same-class siblings).** Every bug the W1–W4 trio waves pinned as
  "actual behavior" now has the fix it was pinned for; the pins flipped to
  assert the fixed behavior and the full gate re-ran green (139 ok / 0
  fail, 0 races, trio-coverage gate exits 0).
- **`engineaccess.SetActiveEngine(nil)` clears the registry instead of
  panicking.** `atomic.Value` rejects a nil store, so the documented "pass
  nil to clear" actually panicked — and the production clear path
  (`agent.SetActiveEngine(nil)`, run after every TUI turn teardown)
  forwarded a typed nil that stored a non-nil interface wrapping a nil
  pointer, leaving a zombie registered. The registry stores through a box
  so nil is representable, and the agent layer forwards a literal nil.
- **`graph imported_by` answers file-path queries.** The reverse index is
  keyed by raw import paths (Go module paths), so the tool's own
  documented example (`path: internal/auth/auth.go`) returned nothing. A
  target is now expanded into every key spelling (file path, package dir,
  module-prefixed forms) and the reverse direction unions over all of
  them; the forward direction retries module-path targets through the
  resolver. The no-path overview had the same blindness — its "Top
  imported files" counts were always zero on Go modules — and now counts
  through the same expansion, deduped by importer.
- **An unusable HOME errors the tools instead of crashing the process.**
  `project.GetDefaultProject` panics on discovery failure, so the
  "project config not loaded" guards in snapshot, graph, and batch were
  unreachable — a bad HOME killed the harness. `project.TryDefaultProject`
  returns the error; those three tools use it. `GetDefaultProject` keeps
  its boot-surface fail-loud contract.
- **The composer can no longer panic on hostile cursors.**
  `chat.LineStart`/`LineEnd` clamped only the upper bound (`s[:-1]`
  panics), and `ReplaceRange`'s swap could resurrect a negative bound
  (`Value[:-7]` panics). All three clamp both ends; the composer-side
  caveat that kept its tests on in-range carets is unpinned.
- **`status.Spinner` no longer panics on a negative `Frame`.** Go's `%`
  keeps the dividend's sign, so `Frame = -1` indexed `frames[-1]` in
  `Draw`, `Glyph`, and `ForEachFlowCell`'s highlight head.
- **A nil transcript entry no longer panics when it intersects the
  viewport.** `measure` guarded nil but the Draw viewport loop and both
  `Handle` loops dereferenced unconditionally; nil entries are skipped
  everywhere now.
- **The splash hint wraps at display columns, not UTF-8 bytes.** CJK text
  wrapped at the wrong margin (3 bytes vs 2 columns per rune); widths now
  come from `xui.StringWidth` with the `WidthUnicode` method.
- **`deps` sees grouped `import (...)` blocks.** The line regex only
  matched single-line imports; parsing goes through `go/parser` now (the
  regex remains the fallback for unparseable files), which also sees
  aliased, blank, and dot imports.
- **`deadcode`, `doc`, and `api` stop hallucinating exports from raw
  strings and start seeing grouped declarations.** All three
  `parseExports` are AST-backed (top-level names, grouped var/const
  members included, kind from the group keyword; regex fallback for
  unparseable files). A `func Fake()` line inside a backtick string is
  string content, not an export.
- **`api` no longer counts comment mentions as references.** `// Foo does
  things` read as usage, so commented-out APIs reported as live. Comments
  are stripped via `go/scanner` before matching (a `//` inside a string
  literal is not a comment); per-line counting semantics unchanged.
- **`nplusone` catches idiomatic GORM loops.** Only receivers literally
  named `gorm` matched; `db.Find(&x)` / `db.First` / `db.Where` & friends
  inside loops are hits now.
- **`rank`'s documented `**/*.go` glob actually matches.** Matching was
  base-name only, and `filepath.Match` has no `**` semantics anyway.
  Single-segment globs keep the exact old behavior; path-shaped globs
  match the root-relative slash path with `**` crossing separators.
- **`read` always makes progress past a >50 KiB line.** A first line over
  the byte cap truncated with "Next offset: <the same line>" — a model
  following the hint re-read identically forever. The first over-long line
  is now hard-split with the next offset advancing past it; mid-stream
  over-long lines keep the old notice (the re-read then hard-splits).
- **OpenAI stream deaths are error-typed like every other provider.**
  Mid-stream parse failures (and the Responses API's own `error` /
  `response.failed` events) yielded a zero-value event plus an iter error;
  consumers branching on `ev.Type` — the engine's stream-error switch —
  never saw them. All mid-stream deaths on both OpenAI providers now yield
  the typed Error event, matching Anthropic and Gemini; pre-stream
  failures keep the zero-value shape all providers share.
- **Anthropic no longer pins a cache breakpoint on a whitespace-only
  system message.** A `" \n"` system message emitted a system block with
  `cache_control` on empty content (OpenAI skips them). Whitespace-only
  system messages are skipped and the block is gated on trimmed content;
  requests carrying real system content serialize byte-identically.
- **A sad session's memory bundle keeps its strongest trace.** The
  mood-congruency override replaced the first non-positive slot
  positionally — the raw top scorer was displaced and the injected trace
  rendered at rank 0. The override now costs the weakest non-positive
  slot; the bundle keeps descending-activation order.
- **`token` allocations are deterministic under tied weights.** The weight
  table was ranged as a map (random order) with an unstable, tie-blind
  sort, so tied tools permuted across runs and the remainder attached to
  whichever landed first. Base order is declared, ties break on tool name.

- **`SetDefaultProject` installs the project it is given.** The test seam
  reset the init `Once` without guarding the discovery path, so the first
  `GetDefaultProject` after a `Set` re-discovered a config-less twin and
  silently discarded the installed one — every `Config()`-reading consumer
  saw nil. Downstream, `bashSandboxProfile` compiled no containment
  profile on any host: the nil-asserting yolo/off tests stayed green (a
  broken seam produces nil without exercising any suppression logic), and
  only a Landlock-capable machine — where the interactive guard test
  demands a real profile — could catch it, because a container whose
  syscall filter answers ENOSYS for `landlock_create_ruleset` takes the
  `!Supported()` exit and masks every symptom. The trap was even
  documented as a workaround in browsertool's test helper, without the
  seam itself ever being fixed. The Once body now checks before it
  discovers: an installed project wins, `SetDefaultProject(nil)` still
  restores lazy discovery, and production (which never Sets) behaves
  identically. The bashtool fixture now asserts the seam itself so
  nil-asserting tests can never again pass on a broken one,
  `TestDefaultProjectSeam` pins the contract at the source, and the
  browsertool helper keeps its discover-then-load shape with its comment
  updated to the fixed reality.

- **Long sessions no longer brick behind an unexplained 400.** A gateway
  that swallows the upstream failure reason answers
  `400 {"error":{"message":"Provider returned error"}}` — no overflow
  phrasing, no numbers — so `IsContextOverflow` never matched, overflow
  recovery never fired, and every later turn re-sent the same oversized
  history to the same refusal: the session was permanently stuck.
  `FormatAPIError` now returns a typed `*llm.APIError` (provider, status,
  message; `Error()` renders byte-identically to before), and a new
  `IsSuspectedOverflow` classifies the unexplained refusals: a 413 always
  (a too-large condition by definition), a 400 only when the body
  explains nothing ("Provider returned error", a bare "Bad Request" —
  anchored full matches, so an informative message can never land there).
  The engine runs the same force-compact-and-retry recovery a proven
  overflow gets, gated by a size check (estimate ≥ 8192 tokens, or ≥ half
  the window) so a small session never folds for an unrelated request
  bug, and the first suspected recovery halves the turn-local window
  immediately — the request was built under the engine window and the
  endpoint refused it anyway, so that window is wrong for this endpoint.
  A suspected overflow never teaches the persistent window (an
  unexplained 400 is not ground truth; a transient gateway blip must not
  under-fold every later turn), and when shrinking doesn't help the
  original error surfaces unchanged. Request-size 413 texts ("request
  body too large", "payload too large") are now recognized as proven
  overflows rather than suspicions. Pinned end to end: the classifier
  table, the typed-error unwrapping (wrapped chains resolve), and two
  Loop tests — a 48K-estimate session behind an opaque gateway recovers
  via compaction and answers; a small session surfaces the error after
  one attempt with no fold.

- **The compaction scrollback contract is pinned at the session layer.**
  `Manager.FullBranch` returns the full leaf-to-root branch (header
  excluded, oldest first) with no compaction cut applied — the UI
  scrollback view — while `BuildContext` remains the only view that stops
  at the newest compaction's retained tail, so the model context is cut
  but the transcript never is. `Session.AllEntries` (the web transcript's
  replay source) now delegates to it instead of duplicating the walk, so
  the pinned primitive and the production path are one implementation.
  The tool-result source cards ride the entry as `ToolSources`
  (`"tool_sources"` on the JSONL line — renamed from the mismatched
  `"sources"` the acceptance suite pins as the wire contract) and
  `ReplaySnapshot` restores them onto the replayed `ToolRun` together
  with the name carried from the tool_use block.

- **Concurrent job-meta writes could splice into unreadable JSON.**
  `store.writeMeta` wrote every version to the same fixed `meta.json.tmp`
  path; two truncate+write cycles sharing that path interleave into
  valid-JSON-prefix-plus-stale-tail bytes, and `readMeta` fails with
  "invalid character ... after top-level value" — a corrupted job. Each
  write now gets a unique `CreateTemp` name (O_EXCL, same directory, so
  the rename stays atomic): a reader sees one whole version or another,
  never a splice. The requeue test that exposed it also models process
  death properly now — it releases only the NEW manager's runner, so the
  abandoned manager's goroutine stays parked like a real dead process's
  would instead of waking to race the completion persist.

- **Gate and browser tests are deterministic on every host.** Two
  environment leaks made the suite machine-dependent: on a Wayland
  desktop the browser tests' "no display" simulation cleared only
  `DISPLAY`, so the leaked `WAYLAND_DISPLAY` kept the probe headed and
  the expected headless downgrade landed (and was reported) as a visible
  window — both browser tests now pin both display vars; and on a
  Landlock host the real sandbox probe folded every unpinned Ask
  expectation into a sandboxed Allow ("containment substitutes for
  approval"), flipping the webserver's mode-folding and policy-fallback
  contracts to green-light `pip install` — the webserver package now
  pins the probe via `permission.PinSandboxSupportedForTest` in a
  `TestMain`, mirroring the permission package's own pin, with the
  containment path itself still tested where it belongs.

- **Sandboxed bash died on machines missing a single cache directory —
  the "commands aren't executing" regression.** `sandbox.Compile` listed
  RW anchors without checking they exist, and a Landlock path-beneath
  rule anchors on an `O_PATH` open of its directory: one absent candidate
  (`~/.cargo` on a Rust-free box, `~/.a1/browser-profiles` before the
  first browser spawn, `~/.bun/install/cache` without bun) failed the open
  and killed the whole start — every sandboxed bash call errored with
  ENOENT while the permission gate had already auto-allowed it (the host
  supports Landlock), so commands simply never executed. Compile now
  drops candidates that aren't existing directories (seatbelt renders
  only real subpaths too), and `applyLandlock` skips an RW anchor that
  vanishes between Compile and Start — ENOENT/ENOTDIR are skippable
  because a missing directory grants nothing; EACCES/EPERM/EBADF stay
  fatal so a misbehaving sandbox fails loud instead of silently
  contained. Rule failures now name their anchor ("open rule anchor
  /home/x/.cargo: no such file or directory") instead of a bare errno,
  and bashtool no longer double-prefixes them ("sandbox: sandbox: …").

- **Smart titles ran on the main model.** `memoryConsolidationClient`
  consulted `session.activePersona()`, which reports false for the default
  persona — a MemoryModel configured there never routed. It now reads the
  persona store directly and resolves the model through the catalog (see
  Added above).

- **The TUI browser tool never launched a live browser.** Four stacked
  causes: the fetch tool's BetterWright search fallback cold-spawned the
  shared default-profile daemon HEADLESS, and a warm daemon ignores
  `--headed` — every later `/browser open` landed in an invisible window
  (the fallback now rides a dedicated `a1-bg` lane and profile with its own
  daemon, so background search can neither poison the interactive browser
  nor navigate its page); `browserHeadless` had no config override (added,
  see Added above); kamitool's PDF render still spawns the shared profile
  headless, but the spawn is now tracked and `ensureBrowser` recovers a
  visible window by stopping every daemon and respawning cold-headed; and
  the `/browser` command discarded both its result and its error
  (DispatchSlash swallows them), so success and failure were both invisible
  — it now toasts the outcome, and `open` says which window mode landed and
  how to force the other one.

- **DELETE /api/session left underscore-id sessions on disk.**
  `deleteSessionFiles` matched the id after the LAST underscore while the
  canonical filename parser uses the FIRST — a "successful" delete left the
  file and the sidebar row alive for any session id containing an
  underscore.

- **The webserver test suite deadlocked.** One test's hanging LLM handler
  parked with the request body unread; net/http only arms the
  disconnect-detection that cancels `r.Context()` after the body is
  consumed, so the test server's Close blocked forever and the entire
  package timed out (the long-standing "webserver e2e too heavy to run"
  caveat). The handler now drains the body before parking, the test cancels
  its in-flight turn via /api/cancel, and teardown force-drops connections.
  The full suite runs unfiltered in seconds.

- **Auto-compaction robustness on small windows (the 64K "sometimes
  works or doesn't" pass).** Five structural weaknesses, each capable of
  intermittent compaction failure:
  - **Kept-zone ceiling (INV5).** A giant message (big paste, huge tool
    result) landing inside the kept window survived every compaction —
    the post-compaction context still overflowed, overflow recovery
    found nothing new to shrink, and the turn died on streak exhaustion.
    `SettingsFor` now derives `maxKeptTokens = window − 1.8×T` (clamped
    ≥ keepRecent; INV5: ceiling + summary cap ≤ the safety-valve
    threshold) and the cut moves to NEWER boundaries until the kept zone
    fits, dropping the giant into the summarized zone where the
    serialization truncates and the summary compresses. A huge entry
    after every cut point (the very tail) is documented as
    cut-unreachable — the recovery window halving takes over.
  - **Summarizer input cap.** The summary call sent the full serialized
    conversation, so under overflow recovery the compaction call itself
    could overflow the same window and the turn died with the original
    error anyway — the classic "marginal fit" flake. CompactionPreparation
    now carries ContextWindow and `SerializeConversationCapped` bounds
    the input to window − output-cap − 1/8 overhead: below the cap
    byte-identical to before; over it the OLDEST entries drop behind a
    marked omission (the newest stays — it abuts the kept zone the
    summary must remain continuous with).
  - **Safety valve no longer blind when the provider reports no usage.**
    With `msg.Usage.ContextTokens() == 0` the hard-overflow guard never
    fired and only the bytes/4 growth gate remained — which underestimates
    code and CJK, so a 64K session could walk straight into a hard
    overflow with compaction never having fired. The estimate now stands
    in for the safety check when usage is zero (documented ruler caveat:
    it can fire late, but late beats never).
  - **Ollama-style overflow errors recognized.** `IsContextOverflow` and
    `ParseContextLimit` now match ollama's "input length (N) exceeds
    context length (M)" (and the context-size/limit variants), so
    overflow recovery actually triggers and learns the real window
    instead of the turn dying cold.
  - **Compaction serialized.** The loop's post-turn auto path and a
    surface's ForceCompact (web /compact, TUI :compact) run on different
    goroutines; two preparations against the same leaf could append two
    compaction entries. `runCompact` now holds `compactMu` for its
    duration.

- **Tooling pass: five new search engines and a merged web fallback in
  `fetch`.** General queries no longer see DuckDuckGo Lite alone: the
  router gained keyless JSON domain engines — MDN (web-platform docs),
  npm and crates.io (package registries), Hacker News and Reddit
  (community threads) — and the general fallback became a merged engine
  that runs DDG Lite + Hacker News + Reddit in parallel and interleaves
  results 2:1:1, so one search surfaces web links AND practitioner
  discussions (the sources sidebar gains hacker-news/reddit hosts
  without losing web coverage). Ordering is deliberate: MDN before the
  broad programming predicates, registries before GitHub, and
  Reddit/HN before Stack Exchange (its predicate matches any query that
  names a language; "what do people think of bun" must reach the
  forums). The merged engine propagates its primary's error — a
  captcha-walled DDG still hands off to the BetterWright browser
  fallback — and fetches page bodies once, on the merged survivors
  only. Reddit refuses datacenter IPs; the error is swallowed and the
  merge proceeds (works on residential). `classify` tests extended;
  general queries now classify as `web`.

- **`search` tool overhaul: glob, literal, context, listing mode, and
  honest ripgrep errors.** The grep+ls fusion tool gained the knobs
  that were missing: `pattern` as an alias for `query` (grep/find
  habit), `glob` filtering every plane (rg's full glob syntax for the
  text plane), `literal:true` for plain-text queries, `context=N`
  rendering surrounding lines with a `·` marker while matches keep
  `|`, and an empty query + explicit path now LISTS that directory
  (dirs first, size + relative mtime per entry, truncation notice) —
  search is the one-stop discovery call. ripgrep failures surface
  properly: an invalid regex used to silently render as "no results";
  the stderr now comes back with a "pass literal:true" hint. Hits
  without text matches show size + mtime, ranking adds a
  basename-match boost plus a shallower-path tiebreak, the header
  reports "N of T files" when trimmed, and the zero-hit response
  suggests concrete next steps.

- **`make betterwright-install`.** A standalone target that installs
  the BetterWright CLI at the pinned version (`BETTERWRIGHT_VERSION ?=
  2.9.0`, in sync with internal/toolmanager's `BunTools` pin) and runs
  the explicit `betterwright setup` browser download (~150 MiB — kept
  out of `make install` on purpose). Bun-guarded with a clear error
  when bun is missing, and hints to open a new shell when the freshly
  installed binary isn't on PATH yet. `internal/bw`'s not-installed
  error now points at the target. Also repaired the checked-in
  Makefile's space-indented recipes (GNU make "missing separator") —
  the whole file is tab-indented again, so every target parses.

- **Web transcript density: tool-call clusters and a capped source row.**
  Second live-jank pass; both user-reported with screenshots:
  - **Same-tool runs collapse into cluster rows.** A research turn that
    hammered `fetch` fifteen times across five say-nothing rounds used
    to render a wall of full-width bordered rows. Consecutive PURE-TOOL
    assistant rounds (no text, no reasoning — the heads-down fetch/grep
    phase) now merge into one visual group, and consecutive same-name
    runs — within that group or inside a text bubble's tool list —
    collapse into a single `fetch ×15` header: status icon (spinner
    while any run is live, error wins over done), a seal-tinted ×count
    badge, the newest call's detail as a live ticker while the run
    streams, and a chevron that expands a numbered, sunken list of the
    individual calls. The live status line ("searching arxiv…") renders
    under a still-streaming merged group, and a turn that ends on a
    tool-only round (budget trip, verdict stop) keeps its end-of-turn
    source row and regenerate affordance.
  - **Source pills cap at ten behind a "+N" circle that opens a sources
    sidebar.** A 103-source turn rendered 103 identical chips — a wall
    of `arxiv.org` with cyclically repeating rank badges. The
    end-of-turn row now shows the first ten pills and folds the rest
    behind a dashed `+N` badge that opens a right-hand sidebar
    (Qwen-style): every source as a card with rank badge, favicon,
    host, the search-result title, and the DDG snippet as the
    description — the whole card is the external link — scrollable
    under a sticky header. Escape, backdrop click, and the header X
    close it; the panel resets on session switch; reduced-motion
    collapses the entrance cascades. Pure-render change
    (`web/src/components/ChatArea.tsx` + `styles.css`), no protocol or
    server changes. Verified against a synthetic heavy turn (15+1
    fetches across six rounds, 96 sources) in light + dark themes and
    a 400px viewport.

- **Web GUI polish wave: branches, pills, titles, and the config revamp.**
  The browser chat surface gains the conversation-shaping affordances:
  - **Regenerate** (`POST /api/regenerate`) re-rolls the last assistant
    turn: `Manager.SetLeaf` moves the session cursor to the target user
    message's parent — an append-only cursor move, the abandoned response
    chain survives as an off-path branch — and the normal Loop append
    replays the prompt as a fresh sibling. 409s while a turn streams.
  - **Edit user message → branch** (`POST /api/edit`): any past user
    message can be rewritten; the turn re-runs from the edited text as if
    it had been said then. The client identifies the target by its index
    among user rows (stable across live + replayed transcripts).
  - **Delete session** (`DELETE /api/session`, guarded): removes the vault
    rows (FK cascade) and the jsonl file including pre-migration shadows,
    unpins, evicts the live engine, 404s unknown ids, and refuses (409)
    sessions with a turn in flight. The sidebar asks for an inline
    two-step confirm.
  - **Source pills, end-to-end and durable.** `SessionMessageEntry` gained
    a persisted `sources` field: the engine stashes each search-run's
    ranked Sources by tool_use id and appends tool results through the new
    `AppendToolResult`, so a reloaded session re-renders its pills
    (`ReplaySnapshot` restores them). The browser aggregates all of a
    turn's searches into ONE pill row at the end of the turn, latest
    search first, deduped by URL, rank-badged favicon chips with a
    staggered entrance.
  - **Smart session names.** After a session's first completed exchange
    the server asks the memory-ops model (`Engine.OpsClient` — the
    persona's dedicated MemoryModel, falling back to the main one) for a
    2–6 word title, stored in `titles.json` beside the session data (both
    backings, no vault migration) and overlaid on the sidebar/topbar.
    Opt-out: `web.auto_name_sessions: false` (new `web:` config section,
    default on); one attempt per session per server run.
  - **MCP server registry over HTTP** (`GET/PUT/DELETE /api/mcp`): the
    same `~/.a1/mcp.json` (+ project override) the `a1 mcp` CLI manages,
    for the config editor. Writes touch the user file only; project-
    defined servers are listed read-only with a pointer at the repo file.
  - **Config editor revamp** (`/settings`): "Judge" renamed **JEV** with a
    plain note that it currently does nothing; the embedding model moved
    to its own one-place **Embeddings** panel (semantic search keeps only
    the toggle — YAML keys unchanged); a **Web GUI** panel; a full
    **Personas** section (list/create/edit/delete/activate, memory-ops
    model picker — replacing the TUI's create-default-persona stub, which
    is removed); graceful degradation under standalone `a1 config` where
    the chat-only APIs are absent.
  - **Markdown/LaTeX upgrades in chat**: KaTeX for `$…$` / `$$…$$` with
    raw-text fallback, code blocks with a language header + copy button
    (delegated click wiring), themed task-list checkboxes, external links
    open in new tabs with noopener, copy buttons on every message bubble,
    and reduced-motion collapses for all new animation.
- **`Manager.SetLeaf` / `AppendToolResult`** (internal/session): the
  branch primitive (cursor move, append-only — nothing is deleted) and
  the tool-result append that carries UI metadata (Sources) the
  model-facing `llm.Message` has no field for. `Session.AllEntries`
  exposes the full leaf-to-root branch for transcript rendering.

- **Tool-call clusters: whitespace rounds join the merge, every call gets
  the dropdown.** User's live screenshot of the fetch barrage ("great
  direction, just off execution"): each round rendered its own `fetch ×N`
  dropdown with its own usage line and an orphaned copy button under an
  empty bubble, because several models emit whitespace-only text
  alongside tool_use blocks and the pure-tool merge tested raw
  truthiness — " \n" counted as content. "Said nothing" is now judged
  after trimming text and reasoning, so the barrage merges into ONE
  dropdown with the newest call's detail as the preview and ONE summed
  usage readout above it (tok/s is per-round and dropped). Singles
  render as the dropdown too — no ×1 badge — and mixed-name groups
  summarize per-name (`fetch ×2 · read ×2`) with the name kept on every
  expanded row; expanded details wrap instead of truncating. Also fixed
  the merged group's message-index bookkeeping
  (`last = start + toolCount - 1` broke the moment a round carried two
  parallel calls, mis-keying the end-of-turn sources and regenerate
  lookups). Pure-render (`web/src/components/ChatArea.tsx` + a
  styles.css comment); browser-verified on a synthetic transcript
  mirroring the live screenshot, light + dark.

- **Web settings panel: the memory toggle renders its real state.** First
  find of the live jank hunt. `GET /api/settings` returned the RAW global
  memory knob in its state block, but the toggle writes the active persona
  when it carries an explicit `memory_enabled` (any persona-editor save
  pins one), and the footer badge + SSE state report the persona-folded
  EFFECTIVE value. So a flip on a persona-owned setting wrote the persona,
  turned the badge on, and the panel's re-fetch read the still-off global
  knob — the toggle rendered OFF while memory ran ON. The catalog's state
  block now carries `effectiveMemoryEnabled` (the same resolver
  `stateView` uses), so the panel, the footer, and the engine can never
  disagree about memory.

- **Persona-settings passes no longer revert live engines to their
  boot-time model and mode.** Found in the same screenshot: the footer said
  `llama.cpp` while the settings panel had `dots-3-note-preview` picked.
  Flipping the web memory toggle routes through `applyPersonaToEngines →
  SetPersona → applyPersonaSettings`, whose "persona without an override
  restores the base" branch compares against `baseModelCfg` /
  `basePermissionMode` captured at construction — and surface-driven model
  or mode changes never moved those bases, so the pass silently reverted
  the engine to whatever it booted with. `SetModelWithHooks` now re-bases
  `baseModelCfg` (every caller is a surface intent; the persona path sets
  `modelCfg` directly), and `handleSetMode` (direct pick and cycle)
  re-bases every live engine's `basePermissionMode` via the new
  `updateEngineBaseModes`. Override-free personas now restore the user's
  last surface choice, not the engine's birthday.

- **Toggle knobs are visible in dark mode.** The switch knobs sat at
  `paper-card` (a dark brown) on the near-black `paper-sunk`/`hairline`
  OFF tracks — the OFF state read as an empty pill. Knobs now flip to
  `ink-light` in dark mode on the settings toggles and both persona-editor
  switches; the ON state keeps the on-seal convention (dark knob on the
  light-mode mid-tone seal, dark on the dark-mode light seal). The Tailwind
  config gains `darkMode: ['selector', '[data-theme="dark"]']` keyed off
  the same attribute `theme.ts` already drives.

- **Sandbox enforcement restored: Landlock arg order, gate-fold contracts,
  deterministic tests.** Four fixes, one theme — the sandbox must earn its
  authority instead of assuming it:
  - `landlock_add_rule` was invoked with `LANDLOCK_RULE_PATH_BENEATH` in
    the ruleset-fd slot (a 3-arg `Syscall` against a 4-arg syscall): the
    kernel read fd 1, every rule add failed EBADFD, and sandboxed starts
    died with "file descriptor in bad state". Now a `Syscall6` call with
    the correct (fd, type, attr, flags) order — sandboxed bash actually
    enforces on Linux again.
  - The permission gate's containment fold (sandboxed ⇒ Ask-eligible bash
    becomes Allow) no longer fires for headless-strict sessions or when
    `BashDefault=Deny`. Headless-strict's contract is Ask≡Deny — an
    unattended run must not discover an approval authority in the sandbox
    — and an explicit operator default beats containment. Readonly was
    already excluded for the same reason.
  - The permission package's tests default the host-probe seam to
    "unsupported" (`TestMain`), so gate expectations stay deterministic on
    Landlock-capable dev machines instead of silently flipping to
    sandbox-folded Allows. Containment tests opt in via
    `withSandboxSupport` as before.
  - `TestStartSandboxedContainsWritesOutsideRW` builds a hand-made narrow
    profile instead of `Compile(ws, …)`: Compile grants RW on
    `os.TempDir()`, and the test's "outside" probe (a sibling
    `t.TempDir()`) lived inside the RW set — the write succeeded and the
    containment assertion was vacuous. The narrow profile puts the probe
    genuinely outside.

- **`make build` self-heals stale web deps.** `web-install` no longer
  skips when `web/node_modules` exists — it always runs the
  package-manager install (a no-op sync against a satisfied lockfile,
  well under a second with bun). The skip silently broke `web-build`
  with "Rollup failed to resolve import" whenever the tree was refreshed
  from elsewhere and package.json had gained a dependency (katex being
  the first case) that the local node_modules predated.

- **Vault-backed sessions show text in the sidebar, not hex hashes.**
  `session.ListSessions` filled `Preview` only on the file-scan path; the
  vault branch (Bet 08) built rows without one — and `vault.SessionPath`
  is a synthetic identity path, so there was no file to scan either. The
  label now comes from the stored entry lines themselves (`vaultPreview`:
  newest-first scan of the vault's raw JSONL rows with an early exit, so
  cost tracks the conversation tail, not its length). File-backed
  sessions keep the existing scan.

- **Smart session naming survives its own failures.** The one-attempt
  marker was persisted to `titles.json`, so a single failed call (nil
  ops client, one provider 429) permanently suppressed naming for that
  session — across restarts — for a cosmetic label. Worse, the marker
  was written but never read, so failures actually retried every turn.
  The marker is now in-memory per server run and actually consulted (old
  files' `attempted` keys are ignored and self-clean on the next write);
  a missing `MemoryModel` is treated as a config gap, not an attempt,
  and no longer burns the session's one try.

- **Web transcript survives compaction.** `/api/transcript/messages` now
  renders the full branch (`AllEntries`) instead of the compaction-cut
  context path: messages above a compaction marker stay scrollable in the
  browser; only the model's context stops at the cut.
- **Editor saves can no longer wipe `checks:` / `schedules:`.** ConfigDoc
  declares both sections and the save handler carries the file's existing
  values over when the payload omits them — the same protection
  `tools.max_tool_calls` already had. An explicit empty array clears them.
- **Settings overlay mode buttons now refresh.** Switching the permission
  mode in the in-app Settings panel reloads the catalog like every other
  section, instead of leaving the previous mode highlighted until reopen.
- **`web.auto_name_sessions` config plumbing** (project/config): new
  `web:` section parsed and round-tripped through the config editor.

- **Bet 01: the Clock — durable daemon + scheduler.** `a1 serve` runs the
  harness as a headless daemon: the full web API behind bearer-token auth
  (`Authorization: Bearer` or `?token=` for EventSource; constant-time
  compare; non-loopback binds refuse to start without a token),
  headless-strict by default so unattended prompts deny instead of hanging
  (`--no-strict` opts back into a remote-GUI posture). The durable job
  state machine replaces fail-on-restart: leftover non-terminal jobs park
  as `pending` (attempt bumped) instead of being marked failed, `Resume`
  re-runs them through the runner with the job's own prior session —
  rebuilt from the session store, evidence receipts replaying through the
  same ledger scope — and the daemon auto-resumes every pending job at
  boot, so overnight work survives the process. Job metas now mirror into
  a vault `jobs` table (lazy DDL, the memstore-namespace pattern) for
  cross-process queries; the one-shot vault migration imports pre-vault
  job dirs. The `schedule` tool (one facade with a create/list/cancel
  action enum — the always-on tool count stays put) plus a `schedules:`
  config grammar (cron / fixed_rate / one_time, exactly one trigger per
  entry, malformed triggers fail loud) let the model and the user declare
  durable wake-ups; fires spawn jobs through the fleet's manager —
  backpressure and timeouts reused, prompts entering through the same
  `EmitUserInput` path as any user turn — and scheduled jobs default to
  role=worker (headless-strict) so an unattended wake-up never stalls on
  an approval. Schedules persist as vault rows; config-declared ones are
  synced at boot and win id conflicts. Cron is a hand-rolled 5-field
  parser (names, ranges, steps, lists; vixie dom/dow OR rule) — no new
  dependency.

- **Bet 07: the Mirror — eval harness + cost telemetry.** `a1 eval` joins
  the two files a1 already writes: stored session trees and evidence
  receipts become per-session metrics (rounds-to-green, rollback rate,
  stall rate, token spend by model, compaction count) with a `--json`
  machine mode, and `a1 eval replay` re-runs a stored session's original
  prompt under mutated configs (tool subsets, round caps) then scores the
  new session for before/after. `a1 eval golden` runs the pinned ~20-task
  golden set (go/rust/python fixtures) against the configured model and
  records results in a vault `eval_runs` table — no model configured →
  clear notice, exit 0, so CI without secrets stays green; a nightly
  `golden.yml` workflow and `make eval-golden` drive it. Telemetry
  persists to SQLite: per-tool latency and error rows flow live from the
  executor (a buffered single-writer sink), turn token totals materialize
  from the durable session entries, and a `/stats` dashboard page plus
  `GET /api/telemetry` expose both. Skill routing became a bandit:
  reading a skill records a pick, eval materialization records outcomes,
  and the `list_skills` catalog reorders by Laplace-smoothed win rate —
  skills that keep correlating with failed turns sink to the bottom,
  annotated, instead of being silently invisible.

- **Incremental indexes (deferred from Bet 06).** The code graph no longer
  rebuilds per query: `OpenGraphCached` keys parsed imports by
  (mtime, size) in a vault `graph_files` table, parses only new/changed
  files, deletes vanished ones, and the previously-dead `rescan` input on
  `search`/`graph`/`batch`/`testimpact` now force-rebuilds. The semantic
  index leaves the global `~/.a1/semantic_index.json` (rewritten whole on
  every upsert, shared across projects, stale by default) for a
  project-scoped SQLite store: incremental per-file re-embedding keyed by
  mtime+size+model, and hybrid retrieval — dense cosine over normalized
  BLOBs fused with an FTS5 keyword leg via reciprocal-rank fusion — all
  inside the existing database, no new dependencies.

- **Bet 04: the Fleet — orchestration with a shared finish line.**
  Sub-agent spawns no longer fail when the concurrency slots are full:
  they join a bounded FIFO wait queue (`StatusQueued`) and start as
  slots drain — ownership-transfer retirement keeps FIFO order
  race-free, and only a full queue returns `ErrBusy` (queue overflow
  also cleans up its orphaned job dir). Worker children above depth 1
  can nest (default ceiling 3 generations, tighter nested concurrency,
  `RecoverIgnore` so only the top manager owns restart recovery) while
  explore/review keep the no-nesting default; every generation gets
  cheaper confinement step budgets (20/14/10 for workers, clamped).
  Task contracts: every `contract` declaration also enters a
  session-scoped task contract that survives per-turn resets and is
  forwarded to spawns — worker children are held to the parent's
  finish line by the zero-rank stop, explore/review only arm the
  watches. Structured handoff: children write `handoff.json` (files
  read/modified, current evidence check states) beside `result.md`,
  and `agent_wait` merges it into the parent's context as data.
  Warm worker pool: `agent_spawn warm_from_job` resumes a finished
  worker's session so it skips repo re-reading (file copy, or direct
  vault resume post-Bet-08; warmth is never a hard requirement).

- **Bet 08: the Vault — one durable store.** `~/.a1/a1.db` (package
  `internal/vault`, modernc SQLite, WAL, foreign_keys on) replaces the
  two-and-a-half persistence systems: personas are rows (the JSON
  registry is gone), persona memory banks are rows, per-persona
  semantic stores are namespaced table families (`mem_p_<id>_*`), the
  shared engine bank is `mem_shared_*`, evidence receipts are rows
  keyed by the project scope, and session trees are rows keyed
  `(session, seq, parent)` with byte-faithful payloads — replay is the
  old OpenSession walk minus the file IO, and `bench_test.go` still
  gates context building. Vault sessions report the same
  `<dir>/<ts>_<id>.jsonl` identity path, so evidence scope, resume,
  listings, and screenshot baselines are unchanged; resolution is
  vault-first with the legacy files as degraded fallback (a vault that
  fails to boot logs and the process keeps running on the file
  layout). One-shot migration imports personas.json, bank JSONLs
  (both locations), per-persona semantic SQLite files, the shared
  memories.db, per-project evidence.jsonl, and every session JSONL on
  first open — idempotent by key, stamped in `vault_meta`. Deletability
  end-to-end: deleting a persona cascades registry row, bank rows, and
  semantic family in one transaction (plus the avatar dir); deleting a
  session cascades its entries; the legacy-bank adoption shim is
  bypassed in vault mode. Decision written down in
  `doc/project-layout.md`.

- **Bet 06: the Diary — episodic memory and the wired-in loops.**
  `cool_passes` finally increments: a 24h background decay pass cools
  unrehearsed memories, driving the σ·salience·γ^coolPasses term that
  was dead code. Session valence is computed at every turn's end from
  outcomes (-0.2 per protected regression, +0.3 per certified
  contract) and reaches both the inlet's and the outlet's retrieval
  cues — selectBundle's §3.5 mood-congruency override is reachable.
  `memfsck` runs at session start (once per engine, over
  `<cwd>/memory`, silent no-op without it) as its doc always said.
  The episodic store lands as vault rows: every compaction summary —
  which already embeds the evidence record — becomes a project-scoped
  episode, and the memory inlet injects the most recent ones as a
  "last time this happened" block. Per-persona memory-ops model:
  `MemoryModel` on the persona (web editor + `SetMemoryModel` API)
  routes consolidation traffic to a dedicated client while the
  user-facing assistant stays on `Model`. SOUL wiring: a fenced
  ```soul block in a persona's system prompt parses into
  `memstore.Params` at store open (d/tau/sigma/k/gamma/beta/lambda/
  w_kwd/mu/m/vec_top/fts_top/diversity/tref; golden-pinned parse) —
  a nostalgic persona forgets slowly, an eager one recalls more, and
  an absent block keeps every existing persona byte-identical.

- **Bet 03: OS-level sandbox for bash — containment substitutes for
  approval.** `internal/sandbox` compiles the APPA policy into
  enforcement: read+execute everywhere, writes confined to the workspace
  plus well-known caches (go/npm/cargo/bun, temp, selected ~/.a1
  subdirs), sensitive deny prefixes never widened, network egress denied
  by default (`permissions.sandbox_network: allow` opts out). Backends:
  Landlock on Linux (pure syscalls via the existing x/sys dependency —
  applied on a locked OS thread immediately before fork/exec; the child
  inherits the ruleset and the harness stays unrestricted) and
  sandbox-exec seatbelt profiles on macOS. Config: `permissions.sandbox:
  auto|on|off` (default auto — on when the host supports it). When
  enforcing, `checkBash` auto-allows Ask-eligible commands (the deny list
  still fires first; readonly sessions keep asking — their contract is
  writes-nothing), so autopilot stops being scary and "yolo with walls"
  is a real mode. Foreground and background bash both ride the sandbox;
  the user's own `!cmd` stays untouched. Sandboxed runs that hit
  "Permission denied" get a hint explaining the wall.

- **XLSX / PPTX / CSV in `document` (Bet 03 quick win).** The format
  switch grows three outputs over the same markdown content: xlsx (one
  row per heading/paragraph/bullet; pipe tables become grid rows), pptx
  (title slide plus one slide per section), and csv (tables as rows,
  prose as one row per line). gooxml — already the DOCX dependency —
  covers the first two, so no new module.

- **Bet 09: the browser is now a BetterWright daemon, not an embedded
  engine.** `internal/tools/browsertool` keeps its whole tool surface
  (open/navigate/search/click/type/screenshot/content/close/profile/proxy
  plus the atomic trio) and the user-opened gate, but the playwright-go
  engine underneath is gone — `playwright-go` left go.mod, keeping the
  direct-dependency count lean; BetterWright is an optional external
  runtime, not a Go dependency. The daemon keeps tabs and page state alive
  between calls, profiles keep their cookies on disk after close (the
  "logins stop evaporating" fix), bot challenges surface as handoff events
  routed through the permission ask flow, and `internal/bw` is the shared
  thin CLI client (`betterwright run --session a1 -c "<js>"`, JSON
  envelope). PDF rendering (`document` tool) rides the same daemon. a1's
  browser profiles map onto BetterWright profiles (own identity, own
  cookie jar, own daemon); the default profile maps to the shared one.
  Acquisition is first-class in `internal/toolmanager` (BunTools:
  version-pinned `bun install -g betterwright@2.9.0`; `betterwright setup`
  stays an explicit step). In-browser search uses Mojeek — BetterWright
  deliberately blocks automation of the Google/Bing/DuckDuckGo search UIs
  on its managed browser.

- **Search fallback rides on the daemon.** The fetch tool's search router
  now has real fallback ordering: domain engines (Frankfurter, GitHub,
  Stack Exchange, arxiv, Wikipedia) via Matches(), then DDG Lite (cheap
  HTTP), then the BetterWright browser engine (registered only when the
  CLI resolves) — so a captcha-killed scraper falls through to a real
  browser session instead of failing. `WithCatchAllEngine` is the
  documented injection point for custom final fallbacks.

- **Multimodal tool results: the model can see its own browser (Bet 02).**
  `tooldef.Result` gains `Images []llm.Image`; the executor forwards them on
  the tool message when the active model has `image_enabled` (rebound on
  every model switch) and strips them otherwise, so blind models keep the
  path-only text. `browser_read` mode=screenshot now attaches the capture
  itself — downscaled and re-encoded to stay under ~1 MiB / 1600px wide
  (`internal/util/image.FitForModel`, box-filtered halving with a 320px
  floor so the image never becomes an unusable blur). Anthropic tool_result
  blocks carry text+image content arrays natively; other providers ignore
  tool-message images and keep the text. Tools consult
  `tooldef.ImageEnabledFrom(ctx)` to skip image work for blind models.

- **Evidence kind `screenshot:<name>` — screenshot-diff as a machine-checked
  contract id.** Declare it in a contract, then capture with
  `browser_read` mode=screenshot `name:<same>`: the first observation stores
  the capture as a baseline (decodability-checked — garbage never seeds a
  baseline), later captures diff against it (≤1% of pixels may differ by
  more than 16/255 per channel; size changes fail outright). Baselines live
  beside the session's `evidence.jsonl` under `screenshots/`, so receipts
  and artifacts share one lifecycle. The add-only ratchet, regression notes,
  and the turn-end zero-rank gate all apply unchanged.

- **Human handoff → APPA ask bridge.** `tooldef.Result` gains `Handoff`
  (reason + URL); the executor routes it through the permission ask flow —
  the same gate that asks before a risky bash command asks before a human
  takes the wheel. Approval and denial (with feedback) both become
  model-facing notes on the tool result.

- **`git` tool: governed git/gh operations instead of raw bash.** One
  facade, twelve modes (status/diff/log/show/branch/add/restore/commit/
  push/pull/pr/issue) executed as strict argv — never a shell string. APPA
  gating makes "no commit without explicit request" enforceable instead of
  doctrinal: read modes (status/diff/log/show/branch list/pr+issue list/view)
  map to ActionRead (no prompt), add/restore/branch-create map to ActionWrite
  with paths (workspace-checked), and commit/push/pull/pr-create/issue-
  create map to the bash class — Ask by default in interactive mode, Deny
  under readonly, and an unknown mode fails safe to Ask. Commit messages
  never render into the bash-pattern Command field, so prose can't trip the
  deny list. `gh` modes return an install-hint error when the binary is
  missing. Output is capped (64 KiB head-keep — git orders newest-first).

- **Read elision: identical re-reads of unchanged files collapse to a note
  (compaction-aware).** The executor now intercepts `read` results: when the
  exact same read (same resolved path, same mtime, same offset/limit) was
  already served AND the tool message carrying that content still rides in
  the live context, the model receives a short "unchanged" note instead of
  the content — with the escape hatch taught in the note
  (`{"refresh": true}` forces the content; new `refresh` param on `read`).
  The liveness check walks the post-compaction session path, so a folded-
  away read always re-serves full content — the failure mode of the naive
  (path, mtime) cache (a note pointing at content the model no longer has)
  is impossible by construction. Elided reads keep the original message as
  the liveness anchor, so chains of elisions stay honest through compaction.

- **Three orphaned analysis tools surfaced as `code` modes.** `errortool`,
  `stacktool`, and `errpattern` were tested but unreachable from the agent;
  they are now `code` modes `error` (match error text against known patterns
  for a fix), `stack` (parse a pasted trace into file:line frames with
  source context), and `errpattern` (scan Go source for error-handling
  anti-patterns). All three are read-only, so the existing `code` permission
  classification covers them unchanged. The `code` description was rewritten
  around a failure-diagnosis block that differentiates the four overlapping
  diagnosis modes (error/errtrans/stack/runtime) with a steering rule.

- **Polyglot evidence classifier + watched checks + config-defined checks
  (Bet 05).** `classify` now recognizes js-test (npm/pnpm/yarn/bun test,
  vitest/jest direct and npx/bunx forms, TAP detail lines), playwright-test,
  mypy (incl. `python -m` / `uv run`), ruff check, eslint, cargo clippy, and
  dotnet test, with the build/vet attribution doctrine extended to suite
  segments (a failing `go build && npm test` records nothing — ambiguous
  compound failures attribute nothing). Contract-declared watches add three
  check-id families: `exit:<code>:<command>` (any command's real exit code,
  parsed from bashtool's exit-status marker), `http:<status>:<url>`
  (observed from curl status lines incl. `-w '%{http_code}'`), and
  `port:<host>:<port>` (from `nc -z`) — observation-gated so incidental
  bash calls never grow the ledger. `config.yaml` grows a `checks:` list
  (`{name, command, success, pattern}`) whose exact-command runs record
  `check:<name>` evidence; wired at all three engine construction sites,
  bad patterns fail loud at startup.

- **Background bash shells + per-call stdin/env/cwd.** `bash` mode=start
  runs detached (survives the tool call; process-tree cancel on kill), ps
  lists, attach returns the bounded rolling tail with an optional wait
  (the "wait for server ready" move), kill stops the tree; exited shells
  stay listed until pruned at 20. Background modes never reach the evidence
  ledger — a still-running suite must not read as passing. Foreground runs
  gain `stdin` (pipe text — gpg/ssh/psql/REPL workflows without heredocs),
  `env` (merged over the inherited environment), and `cwd` (relative to the
  session cwd).

- **Budget contracting: budgets the model declares become budgets the
  harness holds (evidence loop Phase 5).** New `budget` tool: the model
  declares "N more tool rounds" and the harness holds the ceiling in engine
  state the model cannot edit — Gate 1's STOPPING RULE doctrine is now the
  human-readable projection of a machine-held budget, the same authority
  split as the `contract` tool. At the ceiling with work still wanted, the
  next round runs on the turn's one re-open and a `[budget]` note lands
  with the spend state; declaration-only rounds (budget/contract) never
  fire, so extending is always available and always visible in the
  transcript; a further work round without a fresh declaration stops the
  turn with a spend report — pending calls rejected (never executed past
  the declared budget), the contract residual surfaced so an out-of-budget
  stop is never mistaken for a certified one. Turns that never declare are
  untouched (chat-safe, pinned by test); budgets reset per prompt.
  `WithBudgetContracts(false)` / `SetBudgetContracts` keeps declarations
  recorded but stops enforcement (default on).

- **Evidence-driven recurrence: verified state survives compaction (evidence
  loop Phase 4).** Compaction summaries now end with a harness-written
  `<evidence-record>` block: protected checks, current regressions, never-
  passed failures, and the turn contract's standing with its residual set.
  After a fold the model's context carries what is *verified* rather than a
  transcript-shaped memory of it — the record is rendered from the evidence
  ledger by the harness (never by the summarizer, whose copy could drift),
  re-appended fresh at every compaction, and stripped from the previous
  summary before the update prompt sees it. Both summary templates now
  instruct the model never to restate a test/build status section. Sessions
  with no observed checks and no contract (plain chat) render no record at
  all — their summaries are byte-identical to before.

- **Receipt pruning: evidence.jsonl stays bounded.** The receipt file now
  rewrites itself to the minimal replay-equivalent record set (last pass +
  last record per check) every 512 appends, and `Load` self-heals an
  overgrown file on session resume. The ratchet is preserved exactly: a
  check that passed and later failed still replays as protected-and-failing
  — its pass receipt is what keeps it protected — and harness rollback
  receipts (`harness:candidate-rollback`) survive pruning verbatim.

- **Zero-rank stop: "done" is certified, not claimed (evidence loop Phase
  3).** New `contract` tool lets the model declare its done-criteria as
  machine-checked check ids (`go-build`, `go-vet`, `go-test:<pkg>`,
  `go-test:<prefix>/...`, `pytest:<nodeid>`, ...). The harness holds the
  contract — declarations accumulate for the turn and can never be removed —
  and when the model stops calling tools it judges every declared check
  against the evidence ledger: failing or never-run checks inject the
  residual set and re-open the turn (bounded extra verification rounds,
  default 2, `WithZeroRankBudget` to tune or disable); a fully green
  contract ends the turn with a "certified complete" note; an exhausted
  budget stops with the residual set surfaced as NOT certified. The 5-Gate
  prompt's DONE_CRITERIA gate is now the human-readable projection of this
  machine contract, and Gate 4 gained the budgeted-verification doctrine
  (targeted `testimpact` runs per change, full suite at commit points).

- **Verdict gate: the loop now disposes of candidates (evidence loop Phase
  2).** Every mutating tool batch that runs classified checks is a
  candidate: the harness diffs the protected evidence ledger before and
  after and, in autopilot/headless-strict, rolls a regressing candidate
  back to the last verified baseline (a cheap git ref snapshot taken before
  the batch; baselines advance on clean candidates, so rollback restores
  the latest verified state and never throws away verified progress). The
  ledger re-admits the regressed checks at their verified status, so
  re-applying the same broken edit reads as a fresh regression. Interactive
  family modes stay advisory — the APPA permission mode is the strictness
  dial. An anti-thrash policy (3 consecutive non-improving verification
  rounds by default, `WithStallLimit`) stops spinning turns with the
  residual failure set instead of burning budget.

- **Web GUI dark mode.** The whole palette moved into CSS variables with a
  `[data-theme="dark"]` charcoal counterpart, so every panel, modal, and
  bubble follows the theme without per-component branching. Toggle with the
  moon/sun button in the sidebar header or the new Appearance section in
  Settings (Light / Dark / System). The choice persists in localStorage and a
  pre-paint boot snippet applies it before first render, so reloads never
  flash the wrong theme. Accent buttons now draw their label from a dedicated
  `on-seal` color to keep contrast above the WCAG floor in both themes.

- **Past sessions render like live ones.** A new JSON endpoint
  (`GET /api/transcript/messages`) hands the GUI the raw markdown source,
  reasoning, tool runs, and per-turn token usage instead of the old rendered
  HTML fragment, which the client scraped with `textContent` — flattening
  markdown paragraphs into one unbroken wall and dropping everything else.
  Replayed sessions now go through the same markdown / reasoning / tool-row
  pipeline as live chat, compaction cuts render as quiet centered dividers,
  and assistant turns show their `in / out / tok/s` readout. The HTML-scrape
  loader stays as a fallback for older server binaries.

- **Persona prompts are actually injected.** The "Personality" textarea was
  stored on the persona but never reached the model — only the one-line
  tagline summary did. The full prompt now rides into `BuildContext` as its
  own system message (ahead of the summary), and a mid-session persona switch
  re-injects the new profile's prompt.

- **Personas can replace the default system prompt.** Each persona has a
  "Replace default system prompt" toggle in the persona manager. When on,
  the persona's prompt becomes THE system prompt — a1's built-in behavioral
  template, project context, and skills/MCP catalogs are dropped so the
  persona truly owns the agent's voice instead of riding alongside the
  default. Runtime context (clock, weather, persona memories) still flows
  as separate system messages. Switching personas (or editing the active
  one's toggle/prompt) rebinds live engines immediately — no new-chat wait.
  The toggle is off by default; an override persona with an empty prompt
  keeps the built-in prompt so a blank toggle can never lobotomize the agent.
  The web UI marks override personas with a "system override" badge and warns
  that built-in discipline (tool routing, coding standards) is gone while
  the override is active.

- **memstore read-your-write race (the parallel-test flake root cause).**
  `doWrite` acknowledged the caller from inside the write function before
  `tx.Commit()` ran, so a reader on another pool connection could miss a
  just-acked write (WAL readers cannot see uncommitted rows). Insert-then-
  retrieve could intermittently come back empty under CPU contention —
  exactly the nondeterministic TestDedupeMerge / TestRehearsalRevival /
  TestLoopMemoryInletInjectsIntoModelRequest failures that passed with
  `-p 1`. Writes now ack only after Commit; fire-and-forget rehearsal ticks
  keep their nil-result behavior.

- **Tests no longer write to the real `~/.a1`.** The agent package's tests
  opened memory banks through the global project singleton in the user's
  real home (measured: 40 leaked JSONL files per run); a TestMain HOME pin
  makes the whole package hermetic. Seven webserver tests required a
  models-configured `~/.a1/config.yaml` and failed on any fresh machine —
  they now run against a fixture config in a temp home (no skips). Two more
  same-pattern leaks fixed in `session/memory` and `project` tests (one of
  which wrote a stub config into the developer's real `~/.a1/config.yaml`).

- **Fresh web engines adopt the active persona's settings.** A brand-new
  engine built while a persona with overrides was already active (switched
  to it yesterday, opened a new chat today) came up on the global model,
  window, and permission mode — only memory was compensated at build time.
  `liveFor` now applies the active persona to a freshly built engine via
  the same `SetPersona` path a manual switch takes, ordered after the
  server lock releases (the permission-mode setter re-enters the lock when
  it installs the new gate on live engines). The new session runs the
  persona's model, window, mode, and memory surface from its very first
  turn.

- **The memory toggle now follows the persona.** The persona's
  `memory_enabled` is the single effective gate: an explicit persona
  setting wins over the surface's global toggle in BOTH directions (opting
  in turns memory on while the knob is off; opting out turns it off while
  the knob is on), a persona without an opinion inherits the knob, and
  "off" silences the automatic injection/consolidation AND the
  remember/recall tools together. Switching personas rebinds every live
  web engine's memory bank against the effective state, the footer chip
  reads the same value the engines gate on, and the TUI palette toggle now
  writes the persona when the persona owns the setting — and rebinds the
  live engine either way (it previously only moved a flag nothing read
  back, so flipping it mid-session changed nothing).

- **Memory consolidation now runs on every completed turn, not just the
  no-tool-call wrap-up.** Turns that ended through the verdict gate's stall
  stop, an executor stop, the tool-call budget trip, or a declared-budget
  terminal stop never reached the consolidation pipeline — the outlet only
  lived on one terminal path. Every completed-turn terminal now
  consolidates; turns aborted by errors, cancellation, or a declined
  continue-ask still do not (no exchange worth keeping). The inlet's
  injected block is framed in the third person ("memories about the user")
  — some models read a generic or second-person header as things they
  themselves said and attributed injected facts to their own past turns.

- **Persona switches re-apply the model's context window in both
  directions.** Switching to a persona with a model override re-seeds the
  runtime window to that model's configured window (the footer's
  denominator and the compaction triggers follow the new provider
  immediately); switching back to the default persona restores the base
  model's window instead of leaking the last persona's forward. Proven at
  the webserver level: the state payload's `contextWindow` equals the
  persona model's configured window right after the switch.

- **Persona switches now actually apply the persona's permission mode.**
  The `permission_mode` override is stored and round-trips through the
  editor, but the mode never flipped when the persona was switched — the
  engine never called the surface's mode setter, and a persona without an
  override (or the default persona) never restored the mode the surface ran
  before. The override now applies on every switch and the pre-persona mode
  is restored on the way back; the rebuilt gate is installed on every live
  engine, so a `readonly` persona denies writes from the very next tool
  call, behaviorally, on both the server's gate and each engine's own.

- **Persona memories were saved to a file the UI never read.** The agent's
  write path opened the persona bank under the personas directory while the
  web manager counted and listed a bank under the shared session-memory
  directory — two different files, so everything a persona remembered
  landed somewhere the manager never looked and the count stayed at zero.
  The bank location is now owned by the persona store itself
  (`<personas root>/memory/persona:<id>.jsonl`) and every reader and writer
  resolves it through that one path; banks stranded at the old location by
  earlier builds are adopted into the canonical dir on first open.

- **Persona memory counts.** The executor logs every successful tool run into
  the memory bank, and the persona manager counted all of it — "N memories"
  that was mostly bash invocations. Successful tool runs are now typed as
  traces and excluded from the count, the bank preview, and the context
  injections (they were also crowding real decisions out of the ten-slot
  memory window); legacy banks' tool-shaped `context` entries are recognized
  by their `name(args) => result` marker. The `remember` tool additionally
  mirrors its fact into the (persona-scoped) bank, so remembered facts now
  appear — and count — where the persona manager reads. Delete handles keep
  pointing at raw bank indices so "forget" on the filtered view still drops
  the right line.

- **Command palette auto-scroll.** The scroll-into-view effect indexed the
  list's per-group wrapper divs with the flattened command index, so arrowing
  down targeted whole group blocks and the viewport could jump to the bottom
  of the palette. Rows are tagged with their index and looked up explicitly
  now; the view also follows filter changes back to the top.

- **`/config` works outside the source tree.** The editor page is embedded in
  the binary, so `a1 config` no longer fails with "config.html not found" when
  run from any directory other than the phi checkout. The slash handler also
  resolves the config path through the session controller and keeps the editor
  server alive after the command returns, instead of tying it to a background
  context that never cancels.

- **APPA prospective evaluation is no longer conditional.** `Gate.Check`
  previously ran the prospective `cτ(L)` computation only after the legacy
  regex/path check had already returned `Ask`, so any call that passed those
  checks with `Allow` skipped prospective evaluation entirely. Release-side
  requirements (trust floors, recipient covers) are now evaluated
  unconditionally, which is what blocks composite read-and-release tools.

- **Effect tokens commit only on reported success.** `Gate.Admit` committed
  `Kτ` unconditionally; failed and indeterminate outcomes now contribute
  nothing, per the paper's effect-log semantics.

- **Unannotated output no longer adopts a declared label.** An output with no
  declared label is recorded as an unresolved source in the partial label
  rather than folding the tool's contribution as if it had been annotated.

- **`Unknown` is no longer on the trust chain.** The zero `Trust` value is now
  off-chain (`Unspecified`), so an unset `Label` can no longer read as
  "trusted", and the trust floor precondition no longer accepts an
  unestablished label. `Label` also lost its `EffectTokens` field, which
  conflated data properties with the effect log.

- **Narrowing requires acceptance.** `IsNarrower` previously used an
  effect-token count comparison as a tie-break, which produced false
  narrowings; narrowing is now decided by the trust rank and reader set alone,
  and acceptances are recorded per call hash instead of resetting on every
  admission.

- **Gate workspace resolves from the session cwd.** Both the TUI controller and
  `a1 run` re-derived the gate's workspace from the process working directory,
  so a session opened in a subdirectory (or from a parent directory) gated
  paths against the wrong root. `NewGateAt` / `WorkspaceRootAt` resolve it from
  the session cwd.

- **Authority rulings name their gap.** `ConsultAuthority` recorded a
  hardcoded `"consult"` pseudo-gap, and the policy's `Authority any` field was
  type-asserted without a comma-ok. A ruling now records the concrete gaps it
  covers and is skipped entirely when it has no target gap, since an unbounded
  override is not a ruling the mandate model permits.

- **Recovery search uses the graph's own path budget** instead of a hardcoded
  `3` that silently overrode `RecoveryGraph.MaxDepth`, and blocked calls now
  report which gaps blocked them.

- **Pre-existing data race fixed** in
  `TestHumanReviewResolver_AsyncCallback`: the test read callback state
  written on the resolver's goroutine with no synchronization, relying on a
  `time.Sleep`. It now joins through a channel.

- **`write` no longer dumps raw content or a stale hash header.** Creating a
  file said only "Created new file." and showed nothing, while overwriting one
  printed an `@file path#TAG` line left over from the hashline-anchor system
  that was removed in 975ca05. A new file now renders its content as `+` lines
  with a line count, and an overwrite shows a real unified diff. The whole
  `internal/util/hash.go` module — `ComputeFileHash`, `FormatFileHeader`,
  `ComputeLineHash`, `ValidateHash`, `NormalizeFileHashText` — was dead once
  write/edit stopped emitting it and is deleted.

- **`grep` no longer overwrites its own transcript identity.** The tool set its
  `Detail` to the match count ("3 matches") on completion, erasing the
  arg-derived phrase ("grep \"cursor\" in .") that identifies the search. The
  count is now only the row's stat.

- **Removed the last traces of the hash-anchor system.** `internal/util/sanitized.go`
  (dead hashline prefix strippers for pasted blocks — zero callers after
  `edit` moved to `old_str` / `new_str`), the `hashline-compatible line hashing`
  line in `internal/util/doc.go`, and the AGENTS.md rule that still said "keep
  hashline `edit`". The system prompt was the live one: it told the model to set
  `edit.hash` to "the 4 hex chars after `#` in `@file path#TAG`", a field that no
  longer exists — so any model following it would call a tool with a nonexistent
  parameter. It now names `old_str` / `new_str`, with a test guarding against
  the regression. Two stale comments in `RelToCwd` / `DiffBlock.displayPath`
  also dropped their hash references.

- **The web server no longer fails open without config.** `Server.policy()`
  fell back to a zero `permission.Policy{}`, whose `BashDefault` is the zero
  value `Allow` — so a Server built without a loaded config allowed every bash
  command. It now falls back to `DefaultPolicy()`, which asks.

- **`watcher` no longer swallows same-scan writes.** The tool recorded
  `lastCheck` *after* walking the tree, so a file written while the walk ran had
  an mtime past the recorded instant and was silently lost until a later scan.
  The instant is now captured before the walk, and a test pins that ordering.
  `TestRunWatcher_WithGlob` also passed an explicit `since` so it no longer
  inherits the package-global `lastCheck` from sibling tests.

- **Settings in the web chat GUI**: `a1 --web` now serves the config editor from
  the same port and origin. A gear icon in the chat topbar opens `/settings`,
  which loads the same editor `a1 config` uses, and a "Back to chat" link
  returns to the chat. The settings page now shares the chat's palette tokens,
  button sizing, and accent-coloured save action. Related fix: `config.html` is
  embedded in the binary, so `a1 config` works from any directory instead of
  failing with "config.html not found" outside a source tree.

- **Permission mode switcher and session pins in the web chat**: the chat
  topbar carries a permission-mode pill (ask / read-only / autopilot / strict)
  that closes over the gate of every running session, so a mode change takes
  effect on the next tool call without restarting anything. Sessions can be
  pinned from the sidebar or from the composer, and pinned chats sort to the
  top of the sidebar. The pin list is stored per project under the session
  directory (`pins.json`), so it never touches the shared config file.

- **Web chat GUI** (`a1 --web` or `a1 web`): a browser chat for the same agent
  engine and session store as the TUI. Serves on http://127.0.0.1:9001 with a
  ChatGPT-style start page and a collapsible sidebar that lists, resumes, and
  starts sessions. Prompts stream over SSE; assistant text, thinking, tool
  calls, and compaction all render live. Permission prompts raised mid-turn
  appear as cards in the transcript with Allow / Deny buttons. Built with htmx
  and Tailwind in a single HTML document embedded in the binary, so there is no
  build step or node toolchain to install.

- **`/api/cancel` now stops the turn.** The browser never learned the session
  id the server assigns on the first prompt, so every cancel request carried an
  empty id and returned "session is not running". The id is adopted from the
  `/api/prompt` response, which also fixes the topbar showing a raw session id
  instead of the conversation's name.

- **The web chat UI no longer wedges on a slow or unresponsive URL.** Two
  separate faults caused it: a handler that re-locked the server mutex while
  already holding it (deadlocking every route at once, recoverable only by a
  restart), and a permission-prompt card that never resolved, leaving the
  composer locked and the status pill stuck on "thinking…" for the whole turn.
  Both are fixed and covered by regression tests.

- **Identity hygiene: the fork's old name stops leaking.** The model env
  overrides are `A1_*` (`A1_MODEL`, `A1_API_KEY`, `A1_BASE_URL`,
  `A1_SKILL_PATH`, `A1_THINK_LEVEL`, `A1_THINK_ENABLED`), with the
  pre-rename `PHI_*` names kept as a one-cycle fallback that warns on
  stderr when it is the one actually consumed — a hard switch would
  silently ignore exported vars in users' shells and CI. `a1 update`
  downloaded assets stamped `phi_<ver>_<os>_<arch>` while GoReleaser
  publishes `a1_…`, so every self-update 404'd; the prefix is fixed and
  pinned by test. Both readme headers carry `# A1 v2.0.1` again (matching
  `version.go`, per the release procedure), the `[Unreleased]` compare
  link points at this repo, the Rust SDK README's dependency URL is
  `damien1141/a1`, the Go extension example calls `a1.New` (it imported
  the `a1` package but called `phi.New`), the extension SDK's
  queue-full error prefix reads `a1:`, and the doc/script comments that
  still said "phi" now say "a1". The released-changelog history and the
  `pli`/`xui` dependency imports are untouched — the first is frozen by
  policy, the second are dependencies, not fork debt.

- **Rate limits no longer end the turn after two seconds of waiting.** The HTTP
  retry policy treated a `429` like a transient `5xx` gateway blip: three
  attempts with delays of 0s / 1s / 2s, then the error surfaced to the user. A
  rate limit is temporary by definition — the provider states when the window
  frees — so waiting nearly always beats failing a turn the user is watching.
  `429` now gets its own budget: five attempts, `Retry-After` honored (capped at
  60s so an absurd header cannot park the loop), exponential backoff with jitter
  when the header is absent, and a 90s ceiling on the whole sequence. Transient
  `5xx` and stale connections keep the tighter three-attempt schedule. Verified
  against a scripted provider: `Retry-After: 1` now waits 1s per attempt (4s
  total across five attempts, against the old 3s), and an absent header backs
  off 1.3s → 2.2s → 4.3s → 8.4s.

- **`scripts/install.sh` and `scripts/install.ps1` could never install a1.** Both
  resolved the fork's default repo (`pulseaiclub/phi`) and looked for release
  assets named `phi_<ver>_<os>_<arch>.tar.gz` — but GoReleaser builds and names
  them `a1_<ver>_<os>_<arch>.tar.gz`. Every download 404'd, and the checksum
  check then aborted. Asset names, repo default, install destinations, PATH
  hints, and log/temp file names now all match the released artifacts. Env
  overrides are renamed to `A1_REPO` / `A1_VERSION` / `A1_INSTALL_DIR`.
  (The model env vars carry `A1_*` names now too — see the identity-hygiene
  entry below; at the time of this fix the loader still read `PHI_*`.)

- **`a1 update` checked the wrong repository.** `internal/util/update` compared
  the running version against `pulseaiclub/phi`'s latest release, so a fork user
  was told to "update" to an upstream version that does not exist on their
  install. It now queries `damien1141/a1`.

- **README header and `internal/version` disagreed.** The readmes advertised
  `# A1 v1.5.1` while the shipped binary reports `v2.0.1`. Both readmes now
  track `version.go`, and the release procedure in `AGENTS.md` states that
  `version.go` is the source of truth.

- **README claimed model env vars are named `A1_*`.** At the time the
  config loader read the pre-rename `PHI_MODEL`, `PHI_API_KEY`,
  `PHI_BASE_URL`, `PHI_THINK_LEVEL`, and `PHI_SKILL_PATH`, so the readme
  was corrected to list those. The identity-hygiene pass has since renamed
  the loader to the `A1_*` names with `PHI_*` kept as a one-cycle
  deprecation fallback — the readme's original claim is true again.

- **Four decision-model gates were silently dead, all from the same mistake.**
  The model answers a bare probability with no confidence field, so
  `Answer.Certainty()` falls back to `max(p, 1-p)` — far below floors written as if
  confidence were a separate signal. Every verdict was discarded as "indecisive":
  the memory dedupe band, the completion judge, compaction's omission classifier
  (a routine tool result scores 0.58 against a 0.70 floor, so compaction kept
  everything it should have dropped), and sub-agent role selection (a clear pick
  scores 0.32 against 0.60, so the selector never chose a model at all). Each one
  looked like a cautious feature declining to act rather than a broken one. Every
  site is now pinned by a test verified to FAIL at the old floor.

- **Both new decision-model questions did not discriminate at first.** A bare "do
  these two statements state the same fact?" scored ~0.01 for *every* pair,
  identical text included. Rewriting it as a situation ("it already stored X, it is
  about to store Y, is Y a duplicate?") moved scores into a usable range and lifted
  the dedupe fixture from 0.50 to 0.70. Ten phrasings were measured; every richer
  enum did worse than the binary verdict.

- **The dedupe band's default was withdrawn after measurement.** It shipped as
  `merge` on a fixture reporting zero wrong merges — from a fixture with no
  near-identical-but-distinct pair, so it could not see the failure it existed to
  rule out. Adding that case surfaced an immediate false positive ("decay probe
  number 5" merged with "number 6", destroying a distinct fact). The default is now
  `log`, with `merge` an opt-in: a wrong merge cannot be undone.

- **Clicking a message block selected nothing, so Ctrl+Shift+C copied the wrong
  one.** Blocks are laid out with a one-row spacing gap that belongs to no entry by
  the list's own contract, and with one-row blocks that made every other row
  select the wrong entry. The click handler now probes the gap above the point
  rather than loosening `IndexAtPoint`, whose exact behaviour is pinned by its own
  tests.

- **`WrapSpans` wrapped per grapheme, not per word.** The two-phase rewrite groups
  styled cells into tokens first, then packs greedily: a space is content at a real
  line start (after a newline) and an artifact at a wrap start, where it is
  consumed and never becomes its own row. The old differential test was a
  reimplementation of the bug it certified; it is now hand-written contract cases
  plus invariants.

- **SearXNG search backend** (`search.searxng_url`, or `A1_SEARXNG_URL`) gives
  `fetch` a dependable general-web path that is not subject to the captcha walls
  making the DuckDuckGo scraper unreliable on datacenter IPs.


### Removed
- **`internal/configserver/config.html`** — the standalone editor page and
  its per-run token-cookie gate are retired; the configserver Handler now
  serves only the JSON API (`/api/config`, `/api/models`, `/api/stats`),
  which the web app consumes.

- Removed hash-based edit anchors (`@file path#TAG` and `LINE#HASH`) from `edit`, `read`, `grep`, `secret`, `stack`, `test`, and `vector_search`. The new `str_replace`-style `edit` tool uses `old_str` / `new_str` instead.

- **The legacy `judge:` config section and its web-panel twin.** The
  config page carried two panels for one idea: "Judge" edited the pre-JEV
  `judge:` section — an Ollama-only fallback that only ever fed the judge
  tool — while "JEV decision model" edits the `jev:` section every
  decision consumer reads: fetch routing, evidence verdicts, compaction
  boundaries, the bash risk guard, and the judge tool itself. The
  duplicate is gone — panel, YAML section, and the tool's fallback path.
  Configure the decision model in one place (`jev:`, or the
  TYPESAFE_API_KEY environment fallback). A leftover `judge:` section in
  config.yaml is ignored, and the next save from the web editor drops it;
  the judge tool answers with the configuration error naming `jev:` when
  nothing resolves.


### Deprecated

- **Post-fork documentation drift is now fixed across the tree.** `AGENTS.md`,
  `doc/*.md`, `CONTRIBUTING.md`, `SECURITY.md`, `.goreleaser.yaml`, and ~50 code
  comments still described the upstream project: module path
  `github.com/pulseaiclub/phi`, clone URLs, `~/.phi/` paths, and `phi update`.
  They now say `github.com/damien1141/a1`, `.a1/`, and `a1 update`, matching the
  binary that actually ships.

- **`auto_expand_tool_output` no longer opens every row.** It now opens
  file-editing rows only. `read` / `grep` rows render as a one-line summary and
  `bash` rows render a tail preview of their output, regardless of the setting.
  The opt-out key keeps its old meaning (`false` = fully collapsed).

<!-- Released section -->
<!-- Everything from here down is frozen history. Only a release PR carrying
the "Unlock Released Changelog" label may edit it, and
verify_released_changelog.sh diffs exactly these lines on every PR. Do not
remove the marker above — without it the script compares an empty region and
the gate silently passes on everything. -->

## [1.5.0] - 2026-10-06

### Added
- Fish-style slash command autocomplete with arg-level completion.
- `/permission` slash command with arg completion for `trajectory`, `recovery`, `authority`.
- `ArgCompleter` support on `Command` with `FilterSlashArgs` in the registry.
- `ActiveSlashArgs` cursor detection in `internal/components/chat/slash.go`.
- Chained tab completion: completing a command with args immediately reopens the arg picker.
- Permission prompt now offers three options: **Allow once**, **Allow forever** (persists to `~/.a1/config.yaml` allowlist), **Reject**.
- `StaticGate.AppendBashAllow` and `project.AppendBashAllow` for runtime allowlist mutation.

### Changed
- `/permission` command executes directly instead of inserting text.

### Fixed
- APPA end-to-end behavior verified; autopilot mode still bypasses checks for allowlist matches.

### Security

[1.5.0]: https://github.com/pulseaiclub/phi/compare/v1.2.1...v1.5.0
[1.5.0]: https://github.com/pulseaiclub/phi/releases/tag/v1.5.0

## [1.2.1] - 2026-10-05

### Added

### Changed

### Deprecated

### Removed

### Fixed

- **Browser tool:** the LLM-facing tool path no longer auto-launches Firefox.
  `runBrowser` only controls an already-open browser, so the model cannot
  spawn the browser on its own. If the browser is closed, the tool returns a
  clear message asking the user to open it with `/browser open <url>` or to
  use `fetch` instead. The slash command still auto-launches the browser as
  before.

### Security

## [1.2.0] - 2026-10-05

### Added

### Changed

- **Version bump to v1.2.0.**

### Deprecated

### Removed

- Removed hash-based edit anchors (`@file path#TAG` and `LINE#HASH`) from `edit`, `read`, `grep`, `secret`, `stack`, `test`, and `vector_search`. The new `str_replace`-style `edit` tool uses `old_str` / `new_str` instead, which is what LLMs are actually good at.

### Fixed

### Security

## [1.1.0] - 2026-10-02

### Added

- **Curated skill library:** 41 pre-built skills ship embedded and install to
  `~/.a1/skills/` on first run. Each is a `SKILL.md` with YAML frontmatter, a
  structured operating loop, and a `references/` directory. The harness loads
  them into the system prompt and routes by keyword trigger. Covers keel skills
  (`rigorous-coding`, `agent-orchestration`, `spec-driven-development`,
  `debugging-wizard`), language skills (Go, Rust, Python, TypeScript, C++, .NET,
  Swift, JVM, PHP, Ruby, Lua), framework skills (React, Astro, Vue, Angular,
  HTMX, Alpine), and domain skills (system architecture, API design, cloud-native,
  SRE, data engineering, LLM engineering, testing, code review).
- **Skill routing guide** in the system prompt: keel → domain → language →
  framework loading order, with rules for multi-skill stacking.

### Changed

- Bump version to v1.1.0.
- `browser.search` now defaults to DuckDuckGo instead of Google.

### Deprecated

### Removed

### Fixed

- **Browser tool:** the Firefox switch left the old `browser playwright.Browser`
  global declared but never assigned (`LaunchPersistentContext` returns a
  context, not a browser). `browserClose` called `browser.Close()` on a nil
  browser, so every `/browser close` (and the close on exit) panicked with a
  nil-pointer dereference. Removed the dead global; close now stops the
  Playwright driver and closes the persistent contexts.
- **Thinking mode switcher:** the on-the-fly Tab cycle and the
  `settings → think` palette only offered `off / minimal / low / medium /
  high / xhigh / max`. The provider-adaptive "default" was missing — it is
  what `buildThinkingConfig` maps to Anthropic's `thinking.type=adaptive`, and
  what the config UI already exposes as `(default)`. Added a `default`
  `ThinkMode` sentinel plus `AllThinkModes()`; the cycle and palette now
  include it, and the controller resolves it to the active model preset's
  thinking config before any request is sent, so providers never see the
  sentinel.
- **Auto-compaction on context overflow:** `runCompact(force=true)` skipped
  both the safety and growth triggers by design, but the guard that no-ops
  when neither trigger fired also applied to the force path — so the
  overflow-recovery branch never compacted and burned its single retry on a
  second overflow. The guard now requires `!force`, so force-compaction runs
  whenever there is history to summarize. Added `TestRunCompact_ForceCompactsWhenHistoryExists`.
- **Default skills directory:** the directory wiring was already correct —
  `Discover` installs the embedded skill library into `~/.a1/skills` and
  `loadConfig` defaults `skill_path` to that dir — but every installed skill
  failed to parse. `parseFrontmatter` rejected any indented frontmatter line
  with `ErrInvalidYAML`, and every shipped skill carries a nested `metadata:`
  map block, so `LoadSkills` silently returned an empty list and the skills
  palette showed "No skills found". Indented continuation lines are now
  skipped (the parser only needs the flat top-level keys) instead of erroring.

### Security

## [0.27.5] - 2026-09-22

### Added

- `/code <path>[:line]`: full-screen source viewer with syntax highlighting, a
  CJK-aware caret (`j`/`k`, `g`/`G`, `h`/`l`), and `v` to select lines then `a`
  to hand them to the chat input. The pane reads files itself, so it answers to
  the same deny list as the tool gate.

### Changed

### Deprecated

### Removed

### Fixed

- Horizontal scrolling no longer drops characters from the middle of a
  wide-glyph (CJK) line in the diff and file views.

### Security

## [0.27.4] - 2026-09-20

### Added

- `/branch`: pick a working branch from the composer — name and last commit
  only, `●` for the current branch, Enter runs `git switch` off the UI goroutine
  and the footer branch label refreshes immediately.
- `/branch <name>`: switch to that branch, or create it from HEAD when nothing
  carries the name yet. Remote rows check out the local branch that tracks them.
- TypeSafe System One client support via `internal/llm/jev`.

### Changed

- `/branch` completes with a trailing space, so typed arguments follow the command
  name instead of gluing onto it.

### Deprecated

### Removed

### Fixed

### Security

## [0.27.3] - 2026-09-17

### Added

### Changed

### Deprecated

### Removed

### Fixed

- Token usage is four disjoint buckets end to end: `prompt` is the input that
  missed the cache, cache reads and writes are counted separately, and the
  context fill comes from the provider's total (or the bucket sum). Earlier the
  context fill was sized from the uncached input alone, so a cache-heavy turn sat
  at 0% of a 1M window, and Gemini, OpenAI Responses and OpenAI-compatible chat
  each split the cache out differently. Compaction now reads the same number the
  composer shows, and `phi run` emits the cache counts alongside `prompt`.

### Security

## [0.27.2] - 2026-09-16

### Added

- Add built-in `gpt-5.5` and `gpt-5.5-pro` presets using the OpenAI Responses API.

### Changed

### Deprecated

### Removed

### Fixed

- Extension RPCs distinguish host requests from replies, bound blocked writes and
  shutdown, and terminate the plugin on in-flight cancellation or timeout.
- Go and Rust SDKs preserve requests received during confirmation dialogs and
  report oversized tool results explicitly. Rust async tools support network IO
  and timers on the SDK runtime.
- Plugin updates use the installed directory independently of the manifest name,
  prepare replacements before moving the working version, and honor explicit
  version pin changes and downgrades.

### Security

## [0.27.1] - 2026-09-15

### Added

### Changed

- Composer pickers: `Tab` completes the highlighted row into the input
  (`/diff`, `@path`, each with a trailing space) instead of moving down, and never runs a command —
  `/clear`-style no-arg commands still run on `Enter` only. The session and
  diff file pickers accept on `Tab` as well. `Shift+Tab` no longer steps back;
  use `Up` / `Ctrl+P`.

### Deprecated

### Removed

### Fixed

- Compaction summaries are capped at a fraction of the headroom they free
  (0.8x `reserveTokens` for history, 0.5x for a turn prefix), and a summary the
  provider stopped at that cap is rejected instead of persisted. A truncated
  summary used to overwrite the session checkpoint and drop every message it
  stood in for, with no way back.
- Compaction now measures the cut budget per message instead of summing the
  provider's reported usage. Each assistant message reports the size of the
  whole conversation up to that turn, so the budget overflowed on the newest
  message: the recent window was never kept, the cut was always mid-turn, and a
  previous summary could be replaced with `No prior history.`
- Compaction no-ops instead of persisting a summary when nothing falls outside
  the recent window.
- Cutting mid-turn (compaction lands inside a turn) now sends a turn-prefix
  summarization prompt with the prefix. The request carried the conversation
  dump and no instruction at all, so the model's continuation — not a summary —
  was what got persisted as the session summary.
- The transcript compaction marker now shows the pre-cut context size
  (`Compacted from 15k tokens`). The count was persisted on every compaction
  entry but nothing ever read it: the marker text was hardcoded in three
  places, and a resumed session dropped the value entirely.
- Resuming a session (`/sessions`) now refreshes the composer token readout
  from the resumed session instead of keeping the previous session's counts;
  sessions without reported usage clear the label.
- Compaction now reads token usage from the persisted entry instead of the
  in-memory message field, which is dropped on load. Resumed sessions were
  seen as having spent zero tokens, so the first auto-compaction summarized
  nothing and context-overflow recovery did not compact at all.

### Security

## [0.27.0] - 2026-09-15

### Added

- OpenAI Responses API route (`api: OpenAIResponses`) via
  `/v1/responses`, for models that no longer speak chat-completions
  (e.g. GPT-5 tool calling).
- Built-in DeepSeek model presets: config entries named `deepseek-flash`
  or `deepseek-v4-pro` auto-fill base_url / context_window /
  image_enabled from the catalog, so only name + api_key is required.
- Built-in Gemini model presets (`gemini-2.5-pro`, `gemini-2.5-flash`,
  `gemini-3-pro`, `gemini-3-flash`) with provider-native thinking
  config (budget for 2.x, level for 3.x).
- Built-in Kimi model presets (`kimi-k3`, `kimi-k2.7-code`) with Moonshot API defaults.
- Built-in GLM presets (`glm-5.3`, `glm-5.3-flash`) on the z.ai coding
  plan, with Preserved Thinking.
- Per-model `think_enabled` / `think_level` config keys and
  `PHI_THINK_LEVEL` env var override.
- Rust SDK (`ext/rust`, crate `phi-ext`): `Context` gains `cwd()`,
  `session_id()`, and `has_ui()` accessors.
- Docs: [Supported models](doc/models.md).

### Changed

- Provider routing uses explicit `models[].api` (`OpenAI` /
  `OpenAIResponses` / `Anthropic` / `Gemini`) instead of guessing from
  model name or base URL.
- Vendor thinking wire shape (DeepSeek `extra_body`, Gemini budget/level)
  lives on model preset request interceptors, not client name matching.
- Rust SDK: PXB messages are built by the declarative `pxb_message!` macro —
  `pxb::Hello::encode()` / `decode()` replace the free `pxb::encode_hello` /
  `decode_hello` functions (and likewise per message type). Wire format
  unchanged.
- `/diff`: an empty overlay names the comparison (`No changes vs <rev>`) and
  reminds that untracked files never show up; git failures collapse to one
  line with the next step (`fetch first`, `open inside the repo`).

### Deprecated

### Removed

- `/resume` slash command — use `/sessions` picker or `phi run --session <id>` instead.

### Fixed

- Windows: `fd` / `rg` installed in `~/.phi/bin` as `fd.exe` / `rg.exe` are
  found again — the bin dir probe now tries the `.exe` suffix, so `find` and
  `grep` no longer report "fd is not available".
- Windows: Git Bash is found for per-user installs
  (`%LocalAppData%\Programs\Git`) and for custom roots reached through the
  Git on PATH (`D:\Git`), instead of falling through to WSL's legacy
  `bash.exe` shim and failing with `execvpe(/bin/bash): No such file or
  directory`.

### Security

## [0.26.0] - 2026-09-10

### Added

- Extensions: `ToolResult.Expanded` opens the TUI tool row by default (e.g. plan
  body). User toggle still wins after the first interaction.
- CI / `make lint-markdown`: markdownlint on `**/*.md`.
- TUI `/diff`: full-screen git diff review (working tree / staged / HEAD),
  line notes in `.phi/review.json`, `a` sends notes to the agent.

### Changed

### Deprecated

### Removed

### Fixed

- Compaction file-op details are a typed `session.CompactionDetails` (not `any`),
  so persist/reload and later compact rounds keep prior read/modified files.
- `/diff`: cursor movement no longer leaves a blue trail on swept rows; help
  overlay no longer fills with selection background. Notes autosave; drop
  unused GitHub-shaped comment fields and the redundant `w` save key.

### Security

## [0.25.1] - 2026-09-10

### Added

### Changed

### Deprecated

### Removed

### Fixed

- MCP HTTP transport: SSE bodies that interleave server notifications
  (e.g. `notifications/message` log frames, no `id`) before the JSON-RPC
  response frame now resolve to the response frame instead of the first
  parseable frame, which previously made `tools/call` return an empty
  result when a server streams log frames before answering.
- Preserve Unicode when copying TUI text to the Windows clipboard.

### Security

## [0.25.0] - 2026-09-09

### Added

- Sub-agents: optional per-role model defaults in `agents.models` (`explore` /
  `review` / `worker`). Palette: settings → agents → models → role → model
  (session-only; `(inherit parent)` clears). Omitted roles inherit the parent
  model. (`project`, `agent`, `tui`)

### Changed

- Sub-agents: child gates use `BashDefault=Allow` (hard deny list still applies), so explore/review/worker can run non-allowlisted shell (`make`, pipelines, tests) without Ask→Deny folding. Role hints and parent spawn guidance emphasize task contracts (recon / review report / scoped implement) rather than allowlisted bash. Hard deny now also blocks piping into `sh`/`bash`.

### Deprecated

### Removed

### Fixed

- Agent: mid-loop context-window overflow (`prompt is too long` and similar
  provider errors) now force-compacts once and retries the stream instead of
  failing the turn cold. A second overflow still fails closed. (`agent`, `llm`)
- Config: `agents.enabled` omitted under an `agents:` block (e.g. only
  `agents.models` set) no longer decodes as false; default stays on. (`project`)

### Security

## [0.24.0] - 2026-09-08

### Added

- Extensions: tools can be marked `Readable` (side-effect-free) via the Go
  SDK `Tool.Readable` or the Rust SDK `Tool::readable()`; the host surfaces
  it as `Definition.Readable`, so a batch of all-readable calls — including
  extension tools — runs concurrently.

### Changed

- Agent: when every tool call in a turn targets a read-only tool
  (`Definition.Readable` — read/grep/ls/find), the calls now execute
  concurrently; results keep call order, and any write-capable call in the
  batch falls back to sequential execution.
- Rust SDK (`ext/rust`): tool `execute` handlers can now be async
  (`Tool::new_async`) — the SDK drives them to completion on a
  single-threaded tokio runtime, so network / IO calls work without blocking
  tricks; sync `Tool::new` handlers are unchanged.
- LLM provider errors now read as one compact line — e.g. `anthropic API error
  (400): prompt is too long` — using the provider's own message instead of a
  raw JSON body, which can no longer flood the terminal or session history.
- TUI: assistant blocks that end in error state render their body in red under
  an `Error:` label, so failures read like tool errors.

### Deprecated

### Removed

### Fixed

### Security

## [0.23.0] - 2026-09-07

### Added

- Gemini endpoints (Google AI Studio / Vertex AI): streaming chat and compaction with tool calling, image input, system prompts, and model thinking surfaced as reasoning. (`llm`)
- `phi plugin list` / `phi plugin update [repo[@ref]] [--check]` / `phi plugin remove <repo>` (alias `rm`): audit and update extensions without manual removal. Install records the GitHub source in `~/.phi/extensions/<repo>/.phi-install.json`; `update` re-resolves that source and swaps the directory atomically (release archive preferred, git clone fallback, pinned tags stay pinned unless overridden). Extensions not installed via `phi plugin install` are left untouched.

### Changed

- Rust SDK (`ext/rust`): tool-schema and confirm-dialog JSON now serializes with `serde`/`serde_json` instead of hand-rolled writers (wire output unchanged; `preserve_order` keeps key order).

### Deprecated

### Removed

### Fixed

- Fix PowerShell installer parsing of checksum mismatch errors.
- Extension footer status (e.g. plan-mode hints) is reset when extensions are reloaded or the model is switched, so stale text no longer outlives the extension subprocess.

### Security

## [0.22.0] - 2026-09-04

### Added

### Changed

- TUI: composer bottom-left status slot now toggles between activity/spinner (busy) and token stats (idle); busy state animates a highlight through the activity text (no block-glyph scan bar); the bottom footer row is reserved for extension status, live jobs, and update hints.
- TUI: chat-input border chrome speaks one ambient voice (path, idle tokens, activity); model Identity remains the sole frame accent; context % escalates to Warning/Destructive only under pressure.
- TUI color dialect: Identity ≠ Success; Title for panel/md structure; ToolName is the sole cool action accent (tools, keybinds, paths, code); Warning/Destructive reserved for risk; default theme is Dark (Terminal stays a compatibility option).

### Deprecated

### Removed

### Fixed

### Security

## [0.21.1] - 2026-09-03

### Added

- Slash commands can declare `NeedsArgs` (Go) / `needs_args` (Rust). Picker accept or bare submit of `/name` leaves `/name` plus a trailing space in the composer so the user can type arguments instead of auto-running and toasting usage. Built-in `/resume` uses this.

### Changed

- Go author SDK nested module now publishes under `github.com/pulseaiclub/phi/ext/go` (imports `…/ext/go/phi`, `…/ext/go/pxb`; tags `ext/go/vX.Y.Z`), matching its repo location `ext/go/` so proxies can resolve it.

### Deprecated

### Removed

### Fixed

- Publish Rust crate workflow: write `exists` to `$GITHUB_OUTPUT` so `cargo publish` actually runs when the version is new (previously the step was always skipped).

### Security

## [0.21.0] - 2026-09-03

### Added

- Extension tools can set `DetailFromArgs` (Go) / `detail_from_args` (Rust) so the TUI shows a one-line summary instead of raw JSON args before execution.
- `phi plugin install` prefers a GitHub Release archive for the current OS/arch (`{repo}_{version}_{goos}_{goarch}.tar.gz`, same layout as `phi update`), with optional checksum verification; falls back to shallow git clone when no matching asset exists.

### Changed

### Deprecated

### Removed

### Fixed

### Security

## [0.20.0] - 2026-09-02

### Added

- Extension tools can set `TimeoutSec` (Go SDK) / `timeout_sec` (Rust SDK) so the host waits longer than the default 30s RPC budget for slow tools (e.g. HTTP fetch). Clamped to 1–3600s.
- Rust SDK: typed `phi::Schema` builder for tool parameters (replaces raw `Vec<u8>`), staying zero-dep instead of Codex-style `schemars`.

### Changed

- TUI chrome consistency: shared glyph/hint dialect (`internal/components/chrome`), unified ask/continue/confirm option rows, `Theme.Identity` for model/user/bash chrome (separate from Success status), and aligned transcript expand indent / status suffixes. Permission/continue/confirm overlays navigate with arrows only (no Alt+N accelerators). Sessions list picker uses a wider panel (~90% / up to 112 cols) so previews truncate less.

### Deprecated

### Removed

- Palette command `clipboard copy last message` (`Ctrl+Shift+C`); the key chord still copies selection / last message via the transcript handler.

### Fixed

### Security

## [0.19.2] - 2026-09-02

### Added

- Rust author SDK: zero-dependency `ext/rust` crate (`phi-ext`) — PXB wire protocol (`pxb`) + `Extension` API (`phi`), byte-compatible with the Go SDK via golden fixtures, plus fake-host end-to-end tests. See [doc/extensions.md](doc/extensions.md).

### Changed

### Deprecated

### Removed

### Fixed

### Security

## [0.19.1] - 2026-09-01

### Added

- Publishable Go author SDK: nested module `github.com/pulseaiclub/phi/ext` (`go get …@vX.Y.Z` via `ext/vX.Y.Z` tags). See [doc/extensions.md](doc/extensions.md).

### Changed

### Deprecated

### Removed

### Fixed

- Extension discovery follows symlinked directories (e.g. `.phi/extensions/foo` → `examples/foo`), so linked installs are no longer skipped.

### Security

## [0.19.0] - 2026-09-01

### Added

- **PXB extensions:** native binary extensions speaking a length-prefixed binary protocol (`ext/pxb`) over stdin/stdout. Author SDK `ext/phi`. Layout: `~/.phi/extensions/<name>/phi.yaml` + `exec`. See [doc/extensions.md](doc/extensions.md). Palette: **extensions → list/reload**. Disable with `PHI_EXTENSIONS=off`.
- `phi plugin install <github-repo[@tag]>`: shallow-clone a GitHub repo into `~/.phi/extensions/<repo>/` (requires `phi.yaml` + compiled binary).
- Extension full chain: `user_input`, `turn_stopping`, `session_compact` intercepts/events; `SubscribeEvent` with payload; `SendUserMessage` host request.
- Extension **Confirm** dialog (blocking RPC).
- `/sessions` opens an opaque filterable session picker (Enter resumes); no longer prints into the transcript.

### Changed

- TUI: `agent_spawn` / `agent_wait` tool rows show role in the detail line (`explore · …`).
- **Breaking:** Shell `plugin.json` hooks (`internal/hooks`, `PHI_HOOKS`, `.phi/hooks`) are removed. Rewrite policy as extensions (migration table in doc/extensions.md).
- **Breaking:** Yaegi-interpreted `.go` extensions are no longer loaded. Migrate to PXB binaries + `phi plugin install`.

### Deprecated

### Removed

- Extension **ShowPane** / **UpdatePane** / **ClosePane** / `OnPaneAction` (and `internal/tui/extpane`). Prefer Ctrl+K-style overlays for list UIs.
- Shell hook plugins (`plugin.json` + `type: "command"`), `doc/hooks.md`, and related TUI **hooks →** commands.
- Yaegi extension loader (`github.com/pulseaiclub/yaegi` dependency).

### Fixed

- `/resume` closes the previous extension runner and rebinds host UI (was leaking subprocesses and dropping Notify/Confirm).
- Controller `Close` and headless `phi run` shut down extension subprocesses; TUI defers `ctrl.Close()` on exit.
- Extension `Notify` / status frames now reach the TUI (`Proc.onNotify` wired in `Runner.Bind`).
- Slash-command `Submit` from PXB `CommandResponse` is delivered to the composer.
- Extension handshake registration respects the handshake timeout (no longer only checked between blocking reads).
- `session_before_switch` toast without cancel is published (previously only on deny).
- SDK command handlers receive a usable `ctx.UI` (maps to `Notify` / `SetStatus`).
- `OnToolResult.Stop` now ends the agent loop (was discarded in the executor).
- Duplicate `turn_end` from the TUI controller removed (engine owns turn indices).
- Session ID / previous / target fields ride on lifecycle `EventNotify`; host pushes `SessionMeta` after `/new` / `/resume`.

### Security

## [0.18.1] - 2026-08-28

### Added

### Changed

- **Breaking:** `plugin.json` hooks use an event-map shape (`PreToolUse`, `PostToolUse`, … + `type: "command"` shell commands). Legacy flat `pre_tool` / `run` manifests are no longer accepted. Phi extensions: `SessionShutdown` (leaving the active session; `SessionEnd` is a deprecated alias), `SessionBeforeSwitch`, `PostTurn`, and `Command` slash hooks. See [doc/hooks.md](doc/hooks.md).
- Hooks: drop unimplemented `plugin.json` fields (`if`, `once`, `statusMessage`, `asyncRewake`) until needed.

### Deprecated

### Removed

### Fixed

- `/resume` and `/clear` now replay tool executions (with their styled rows) instead of dropping them.

### Security

## [0.18.0] - 2026-08-27

### Added

- Composer shortcut help: type `?` at the start of the input (like `/` commands); Esc closes the picker.
- `Ctrl+A` / `Ctrl+E` move the composer cursor to the start/end of the current line.
- `Ctrl+U` clears the composer input, pending images, and pending skills.
- Per-model `image_enabled` config key; the composer blocks clipboard and `@` image attach and shows a warning when the active model does not support images.
- `make check` runs `deadcode -test` against a baseline so new unreachable functions fail CI without blocking on known legacy dead code.

### Changed

- Splash hint now shows `?` for shortcut help instead of the removed `!` shell-command shortcut.

### Deprecated

### Removed

- Dead code: unused layout widgets, `StatusBlock`, `input` package, orphan exported helpers, and unused clipboard read-text path.

### Fixed

- `@` file picker: cancel in-flight `fd` searches on each keystroke / close, surface timeouts as actionable hints, and note when the match list is truncated.

### Security

## [0.17.0] - 2026-08-25

### Added

- `phi run --yolo`: skip all permission checks for one headless run (benchmarks / CI).
- `phi run --tools`: limit a headless run to selected built-in tools.
- Hooks: session lifecycle events now include `usage` — token counts of the latest completed assistant turn.
- Hooks: `post_turn` event fires after each completed assistant stream with per-round `usage` (for audit metrics such as cache hit ratio).
- `util/clipboard` reads and writes the system clipboard (text; images via wl-paste/xclip, osascript/pngpaste, or PowerShell).
- Composer image attachments: Ctrl+V clipboard, `@` image files, pending queue, and LLM `Images` on submit.
- `util/image.Load` reads an image file (raw bytes + content-sniffed MIME type; png/jpeg/gif/webp, up to 10 MiB).

### Changed

- System prompt and `agent_spawn` guidance now state the sub-agent concurrency cap (default 4; spawn beyond it fails, no queue).

### Deprecated

### Removed

### Fixed

- Tool errors no longer duplicate the error text in the TUI (Error and Output shown the same message twice).

### Security

## [0.16.0] - 2026-08-22

### Added

- Hooks: `command` UI intents — `status` (footer), `list` (palette page).
- Hooks: session lifecycle events `session_start`, `session_shutdown`, `session_before_switch`.

### Changed

### Deprecated

### Removed

### Fixed

### Security

## [0.15.0] - 2026-08-20

### Added

### Changed

### Deprecated

### Removed

- `agent_list` `status` filter parameter (always returns the full list; each row still includes `status`).

### Fixed

### Security

## [0.14.0] - 2026-08-20

### Added

- Hook event `command`: `plugin.json` entries register TUI slash commands (`/name` runs `run`). stdout may `submit` a user message or `toast`.

### Changed

- `write` creates or overwrites files (no longer create-only). Use `edit` for surgical changes.
- File tools resolve relative paths against the session cwd and print cwd-relative results (`find`/`ls`/`grep`/`read`/`write`/`edit`). Absolute paths are used internally (including rg/fd) and returned only when the file is outside cwd.
- `find` (formerly `glob`) uses `fd` from `~/.phi/bin` (same as `rg`): respects `.gitignore`, early-stops at limit, optional `limit` arg.
- Renamed directory listing tool `list` → `ls`.

### Deprecated

### Removed

- Built-in `fetch` tool (and `permissions.fetch` config). Use MCP if you still need URL fetching.
- `agent_log` tool (parent agents only get `agent_wait` summaries; job logs remain on disk under `~/.phi/jobs/`).

### Fixed

- `phi update` on Windows: stage the download next to the installed binary (same volume) and fall back to copy when rename still cannot cross drives.
- Assistant fenced code blocks drop the box/`-----` chrome; a muted language caption sits above the highlighted code so mouse selection stays copy-clean.

### Security

## [0.13.0] - 2026-08-18

### Added

- TUI hot-reloads the git branch in the path label: switching branches outside the app (another terminal, an editor) refreshes the label automatically.

### Changed

- TUI activity: tool rows keep a 1-cell braille spinner; the footer uses an
  Knight-Rider scan bar so the two don't share the same glyph.
- Tool routing: bash is no longer described as an inspection tool; grep/glob no
  longer nudge `agent_spawn`; `edit.hash` is the 4 hex chars after `#` in
  `@file path#TAG` (leading `#` / full header copy-paste is accepted).
- **Breaking:** hooks are declared in `plugin.json` (one file, many hooks) instead of
  per-directory `hook.json`. Load `~/.phi/hooks/plugin.json` and
  `~/.phi/hooks/<plugin>/plugin.json` (same under the project `.phi/hooks/`).

### Deprecated

### Removed

- Per-hook `hook.json` directories. Use `plugin.json` instead.

### Fixed

### Security

## [0.12.0] - 2026-08-17

### Added

- Changelog gate: PRs must update `CHANGELOG.md` (with skip labels / `[chore]`), released sections are protected, and GitHub Release notes are taken from this file.

### Changed

- Hashline `edit` now requires a whole-file `@file path#TAG` (`hash` field) from `read`/`grep`; after a successful edit, re-read before another `edit` on that path. Per-line hashes are 3 letters (a-z) and no longer use digits.

### Removed

- Remove the redundant `agent_task` tool; compose `agent_spawn` + `agent_wait` instead.

## [0.11.0] - 2026-08-16

Baseline release when this changelog became the source of truth for user-visible changes.
Earlier releases are available from GitHub tags only.

<!-- Released section ended -->

[Unreleased]: https://github.com/damien1141/a1/compare/v1.5.0...HEAD
[1.2.1]: https://github.com/pulseaiclub/phi/compare/v1.2.0...v1.2.1
[1.2.0]: https://github.com/pulseaiclub/phi/compare/v1.1.0...v1.2.0
[1.1.0]: https://github.com/pulseaiclub/phi/releases/tag/v1.1.0
[0.27.5]: https://github.com/pulseaiclub/phi/compare/v0.27.4...v0.27.5
[0.27.4]: https://github.com/pulseaiclub/phi/releases/tag/v0.27.4
[0.27.3]: https://github.com/pulseaiclub/phi/releases/tag/v0.27.3
[0.27.2]: https://github.com/pulseaiclub/phi/releases/tag/v0.27.2
[0.27.1]: https://github.com/pulseaiclub/phi/releases/tag/v0.27.1
[0.27.0]: https://github.com/pulseaiclub/phi/releases/tag/v0.27.0
[0.26.0]: https://github.com/pulseaiclub/phi/releases/tag/v0.26.0
[0.25.1]: https://github.com/pulseaiclub/phi/releases/tag/v0.25.1
[0.25.0]: https://github.com/pulseaiclub/phi/releases/tag/v0.25.0
[0.24.0]: https://github.com/pulseaiclub/phi/releases/tag/v0.24.0
[0.23.0]: https://github.com/pulseaiclub/phi/releases/tag/v0.23.0
[0.22.0]: https://github.com/pulseaiclub/phi/releases/tag/v0.22.0
[0.21.1]: https://github.com/pulseaiclub/phi/releases/tag/v0.21.1
[0.21.0]: https://github.com/pulseaiclub/phi/releases/tag/v0.21.0
[0.20.0]: https://github.com/pulseaiclub/phi/releases/tag/v0.20.0
[0.19.2]: https://github.com/pulseaiclub/phi/releases/tag/v0.19.2
[0.19.1]: https://github.com/pulseaiclub/phi/releases/tag/v0.19.1
[0.19.0]: https://github.com/pulseaiclub/phi/releases/tag/v0.19.0
[0.18.1]: https://github.com/pulseaiclub/phi/releases/tag/v0.18.1
[0.18.0]: https://github.com/pulseaiclub/phi/releases/tag/v0.18.0
[0.17.0]: https://github.com/pulseaiclub/phi/releases/tag/v0.17.0
[0.16.0]: https://github.com/pulseaiclub/phi/releases/tag/v0.16.0
[0.15.0]: https://github.com/pulseaiclub/phi/releases/tag/v0.15.0
[0.14.0]: https://github.com/pulseaiclub/phi/releases/tag/v0.14.0
[0.13.0]: https://github.com/pulseaiclub/phi/releases/tag/v0.13.0
[0.12.0]: https://github.com/pulseaiclub/phi/releases/tag/v0.12.0
[0.11.0]: https://github.com/pulseaiclub/phi/releases/tag/v0.11.0
