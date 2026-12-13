# TODO

Session 2026-12-13 shipped 6 ports + 4 audits — see CHANGELOG.md;
reference docs: AUDIT.md, AUDIT-ZCODE.md, AUDIT-TURNSTONE.md, AUDIT-CRUSH.md.

## Decided against / deferred (binding — red-team records)

- Crush #7 permission levers: SKIPPED 2026-12-13 — redundant with what a1
  has. BlockedCommands ≈ BashDeny (config regexes), AllowedCommands ≈
  BashAllow, SafeCommands ≈ the read-only classifier (deterministic,
  flag-aware, chain-composing — shipped this session) + BashAllow for
  explicit allows. A third mechanism adds surface without reach. The one
  genuine delta (AllowedTools, tool-level prompt skip) red-teams as a new
  bypass path — deferred unless a concrete pain appears.
- CC effective-window formula: skipped — a1's valve + INV3/INV5 +
  recovery-halving + summarizer cap already cover it.
- Crush bundle: max-output pre-pay + measured-overhead deferred — valve
  (16384) ≈ typical provider output and backstops the growth gate (see
  engine.go unit-mixing warning). Revisit only with overflow pain.
- Crush #6 background-job registry: verified PRESENT (bgShells + bgPrune).
  DB-schema steals: don't map (a1 is JSONL, no session sqlite).
- Boundary-classifier escalation: deferred — seam lacks per-candidate
  confidence; positional fallback is safe. Revisit if cuts go wrong.
- ZCode #3 superpowers / #7 debug viewer: skipped as redundant (42 bundled
  skills; sessions + web UI + debuglog cover inspection).
- Crush compaction bundle remainder (output budget, provider-usage trigger,
  persisted cut, huge-turn split): verified already present in a1.

## Port queues (active)

### Turnstone (AUDIT-TURNSTONE.md)
- [x] Governance invariant registry + property tests — #1, DONE
  2026-12-13: internal/governance (5-invariant catalog + 4 property
  tests + well-formedness test). INV-G1 replay determinism: enforced,
  property test pending an engine harness with a canned llm.Client.
- [x] Batch-atomic approval gate — #2, DONE 2026-12-13:
  internal/approval (cycles, cycle/member decisions, oldest-first
  resolve, operation sweeps with witnesses, superseded persistence) +
  property + race tests. Follow-up: executor integration (coalesce
  runConcurrent Ask prompts into one cycle) lands with #3.
- [x] Bounded parallel executor + single result funnel — #3, DONE
  2026-12-13: runConcurrent bounded at 8 workers (semaphore) + #2's
  approval cycles LIVE (one prompt per concurrent batch, batch-end
  sweep). Single-funnel reassembly was already a1's (ordered outcomes +
  serialized emit). 4 tests + existing concurrency tests green.
- [x] Skill-adherence eval harness — #4, DONE 2026-12-13 (harness):
  internal/eval/adherence.go (scorer) + arms.go (two-arm lift: RunArms,
  CaseResult/Report, CaseRunner, ScriptedRunner) + `a1 eval adherence`
  (--demo runs built-in cases; --cases validates case files) +
  eval_adherence_cases.json (3 seed cases). REMAINING (M): the engine
  runner — real model + skill injection via the engine's PendingSkills
  option (seam identified: pendingSkillsInstruction tells the model to
  read the skill files; Loop event capture yields the tool log).
- [x] Invariant linting — #5, DONE 2026-12-13: internal/lint (residue
  table seeded with a1's real fix history + exemption mechanism; JEV/
  classifier role scans) + `a1 lint --check` + make lint-docs in the
  check gate. Repo docs pass clean. 4 test suites.
- [x] Authority attenuation on spawn — #7, DONE 2026-12-13:
  permission.AttenuateMode + ForkChildGate clamp — a restrictive parent
  (readonly/headless-strict) propagates to the child regardless of the
  requested role mode; deny/sensitive-path lists were already inherited
  by the fork. Registry INV-G5 mechanism updated; property test
  extended with the fork edge. 2 test files, race-clean.
- [x] Channel router persistence + notification→reply mapping — #9,
  mechanism DONE 2026-12-13: internal/notify (Notifier + process
  registry) + SendNotification on all three bridges + cmd registration
  + tests. Persistence (channel→session resume) was already present in
  all three. REMAINING: producer wiring (schedule wake → notify.Notify)
  pending a process-topology check (scheduler in serve.go:128 vs bridge
  process; cross-process needs a loopback hop).
- [x] Eval hygiene — #12, DONE 2026-12-13: ValidateCase (startup sweep
  halt, wired into --cases) + ForbiddenActions (score-0 on match) +
  ExpectedContent (fraction-scaled) + PromptVariants (cycling +
  provenance) + RunResult. 4 test suites; demo exercises all extras.
- [~] Skill-cap cross-check (1536 cap + YAML recovery) — #13, S.
  DECIDED AGAINST 2026-12-13 (user instinct + code verification): the
  1536 cap is write-time in Turnstone; a1 already guarantees the same
  at read-time (describe_skill returns "triggers + a trimmed
  description, never the SKILL.md body"; list_skills is names-only) —
  and skill bodies stay uncapped by design (length is a feature;
  activate_skill loads on demand). YAML recovery serves ingesting
  arbitrary third-party skills; a1's 42 skills are curated and validated
  by the same parser that loads them. Revisit only if a1 ingests
  arbitrary skill packs.
- Tier 2 (#14–#24): see AUDIT-TURNSTONE.md.

### Crush (AUDIT-CRUSH.md)
- [x] LSP client stack — #1, DONE 2026-12-13: internal/lsp (manager +
  powernap client, didChange version tracking) + 7 tools
  (definition/references/hover/diagnostics/rename — proposal-only,
  applied via gated edit tools/call hierarchy/configure — agent
  self-register of servers, session-only) + post-edit diagnostics
  (apply.go) + gopls end-to-end tests. Remaining follow-ups:
  config-file servers (lsp.servers decode — the persistence layer for
  lsp_configure), engine-lifecycle Close wiring.
- [x] Hook engine — #2, DONE 2026-12-13: internal/hooks (13 events,
  CC-compatible contract) + executor wiring (Pre/PostToolUse). 25 tests.
  Lifecycle events defined, wire-ready. Config: ~/.a1/hooks.yaml.
- [x] ANSI control-char escape — #8, DONE 2026-12-13: util.EscapeControlChars
  + ToolBlock display-time wiring (memoized; copy stays raw). 4 test suites.
- [x] Permission config levers — #7, SKIPPED 2026-12-13 (redundant: see
  decided-against — classifier + BashAllow cover it).
- [x] JSON-schema config generation — #10, DONE 2026-12-13:
  schema.json reflected from the decoder's yaml tags + `a1 gen-schema`
  + drift test + Makefile target. Editor wire-up snippet in CHANGELOG.
- [x] diffdetect + diff rendering — #11, DONE 2026-12-13: bash output
  carrying a unified diff (git diff/show, patches) now renders
  line-styled in ToolBlock (util/diffdetect marker scan + memoized per
  block; + mint / − red / @@ teal / headers bold). Red-team finding:
  edit results were ALREADY diff-rendered via DiffBlock (CC-style card)
  — the gap was bash-routed diffs, which this fills. Interactive review
  stays in the editor diffpane.
- Tier 2 (#13–#30): see AUDIT-CRUSH.md.

## Compaction

- [x] PreviousPreserveData wiring — DONE 2026-12-13: both Compact
  success returns (main + jev-mode) now carry preparation.
  PreviousPreserveData into the new session.Compaction — the collection
  side was wired, the consumer side was missing. 2 tests.

## Tests

- [x] Harden TestBridgeTypingFollowsTurns — DONE 2026-12-13: EndTyping
  window 5s→30s (same load-starvation family as ReplyChunks) + captured
  bridge logs dumped inline on failure. Suite now zero known-flaky.
  Verified 3× consecutive + full suite green.

## Saved for last — NUKED 2026-12-13 (user decision)

The list (11 items) was reviewed and nuked: every entry was saved because
the pain hadn't appeared, the item was superseded, or it was a big bet —
and the user only cared about one. Each item's reasoning lives in its
AUDIT file (AUDIT-ZCODE.md, AUDIT-TURNSTONE.md, AUDIT-CRUSH.md, AUDIT.md).

- [x] Crush memory ledger Entry/Select/Render — #3, L. DONE 2026-12-13:
  internal/ledger (policy: Entry/Select/Render/active/Unobserved; service:
  Append/Ledger/Count/Decay/UndoDecay over sqlite). 11 tests. The one
  saved-for-last item the user cared about. REMAINING (integration):
  observer distillation (per-turn LLM distillation into the ledger) +
  render wiring into the compaction checkpoint path + CoversThrough from
  real transcript progress (v1 derives it from the seq span, documented).

## User-blocked

- [ ] settings editor → preact: click-through verification (`a1 web` on
  :9001). All automated checks green.