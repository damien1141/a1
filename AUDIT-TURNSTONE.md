# AUDIT-TURNSTONE.md — Turnstone as a port source for a1

> **Source:** `~/Documents/Code/turnstone` — turnstonelabs/turnstone, self-hosted
> local-first agent orchestration, **Apache-2.0**, Python (~223K LOC) + TS SDK,
> current (last commit 2026-12-07), on PyPI.
> **Method:** five explore passes (formalism+governance / coordinator+parallel
> execution / tools+skills+evals / memory+channels+interfaces / API+SDK+deploy),
> each ~7 tool calls, docs-first. Items an agent could not verify are marked
> **[inferred]** or **[blocked]** with a pointer. Pass reports:
> `~/.a1/jobs/job_20261213T011721_*/result.md`.
> **Date:** 2026-12-13.

## Verdict

Turnstone's contribution is not mechanisms — it's the **governance envelope
around decisions**. a1's three-leg gate is a decision procedure; Turnstone
formalizes the envelope: judge-only-tightens, ledger trichotomy with
journal-before-dispatch, authority attenuation on spawn edges, provenance
closure on compaction, chokepoint purity. It also answered a1's open
scheduler question with a clean verdict: **a gate that enforces parallel
safety instead of a scheduler that hopes for it** (batch-atomic approval —
all-siblings-must-approve-or-human, fail-closed). And it ships the two
things a1's eval story lacks: skill-adherence lift measurement and
mechanically-linted invariants. a1 still leads outright on: semantic memory
(embeddings vs their BM25), full compaction, the gate itself, edit tools,
jobs/handoff, archpolicy, micro-compact.

## Tier 1 — port now (high value, clear landing)

1. **Governance invariant registry + five property tests** —
   `HYPOTHESIS.md` appendix + `PRIMER.md` ("the formal version, used as a
   checklist, has caught real bugs") — the five mechanically checkable claims,
   adapted: (1) replay determinism (pin model/tool outputs → byte-identical
   behavior); (2) gate-never-loosens (judge verdict "approve" against a
   rule-refused action → refusal wins); (3) gate purity (gate path touches no
   I/O); (4) crash-resume trichotomy (kill mid-dispatch → ledger says
   `unknown`, never `none` — journal-before-dispatch); (5) authority
   attenuation (child requests parent-scope → routes up).
   → a1: `internal/governance/` — the smallest artifact that operationalizes
   everything else. **M**. [verified]

2. **Batch-atomic approval gate (`ApprovalCycle` shape)** —
   `docs/judge.md` L340–352 + `turnstone/core/session.py` ~19273 — a whole
   parallel batch is ONE approval unit with a `cycle_id`; a decision targets
   exactly one cycle or member `call_id`; stop/close performs a workstream-wide
   denial sweep; force-cancel successor gets a fresh operation witness so a
   predecessor's late sweep can't deny it; batch auto-approves only when
   *every* gated call passes; immutable per-batch config snapshot (a settings
   reload can't mix generations); stale verdicts persisted as
   `user_decision="superseded"`.
   → a1: `internal/approval` — kills the approval objection without any judge
   cost. **M**. [verified]

3. **Bounded parallel executor + single result funnel** —
   `session.py` ~18377 (`_execute_tools`, `ThreadPoolExecutor(max_workers=min(4,
   len(items)))`, `_CtrlCSafeThreadPool` L669; L1887 comment: results "funnel"
   through one collector so append ordering is deterministic) — execution
   parallel, fold single-writer. Known wart (documented,
   `docs/coordinator-skills.md:163`): reads after writes in the same batch are
   NOT serialised — an ordering caveat the model must respect.
   → a1: bounded pool in the executor + single-writer fold. **M**.
   [verified — composes with #2; dissolves 2 of a1's 3 scheduler red-team
   objections; the third (narrow parallelizable set) survives — Turnstone
   agrees: cap 4 + all-siblings-approve]

4. **Skill-adherence eval harness (two-arm lift)** —
   `turnstone/eval/core.py` (`run_skill_adherence` ~L1628, `score_run` L1047,
   `_match_action` L1017) + `eval_skill_adherence.json` — for each case: N runs
   WITH the skill injected (treatment) + N WITHOUT (control),
   `lift = treatment_rate − control_rate`. Scoring is deterministic tool-log
   matching, no judge: match modes `exact`/`ordered_subset`/`subset`/
   `contains_any`; `args_pattern` = regex per arg key; `expected_actions`;
   cases embed `skill.content` inline.
   → a1: `internal/eval`/`cmd/eval.go` substrate exists — this is the missing
   "does the model FOLLOW the skill?" eval, runnable against a1's 42 skills.
   Scorer **S**; arms + injection **M**. [verified]

5. **Invariant linting (lint_hypothesis mechanism)** —
   `lint_hypothesis.py` (321 lines, standalone) — the transferable checks:
   **residue regexes** ("things fixed in prior rounds must never reappear",
   named-pattern table, `--check` exit-nonzero, pre-commit) and **role-window
   scan** (symbol γ must appear within ±70 chars of "authorize/gate" — flag
   wrong-role usage); also symbol-collision and orphan-declaration scans.
   → a1: `internal/lint` — residue-regex table + window assertions over
   a1's AGENTS.md/docs/invariant comments. Ports almost line-for-line (the
   LaTeX parsing is the only non-portable half). **S**. [verified, whole file]

6. **Compaction provenance closure** — `HYPOTHESIS.md` appendix — "a
   transformation's output is no more trusted than its least-trusted input";
   a summary of an injected page is still injected; **control lines (plans,
   grants) cross compaction verbatim or by owner re-confirmation, never
   through the summarizer**; keep originals content-addressed — deleting the
   transcript is itself an irreversible gate decision.
   → a1: `internal/session/compaction` — verbatim-control-lines +
   keep-originals discipline. **M**. [verified]

7. **Authority attenuation on spawn** — `HYPOTHESIS.md` composition appendix —
   child grants ⊆ parent grants monotonically; a request beyond the parent's
   authority routes *up* to the root principal, never improvised ("a parent
   inventing an approval it never held is the tricked-judge case wearing a
   manager's badge"); fully-autonomous run = authorization frozen at launch.
   → a1: `internal/agent` spawn gate check. **S**. [verified]

8. **Audit calibration flywheel** — `docs/judge.md` L182–229 + `intent_verdicts`
   migration — persist EVERY verdict including benign ones, with a
   `user_decision` column, to mine for future auto-approve policies; the 36
   heuristic rules are priority-ordered with default-unmatched = review,
   calibrated against 25K audits.
   → a1: verdicts table + rule-shape (tiered, default-deny floor) — rules
   themselves tuned to a1's tool set. **S**. [inferred usefulness]

9. **Channel router persistence + notification→reply mapping** —
   `turnstone/channels/_protocol.py` (`runtime_checkable` Protocol:
   start/stop/send/`send_notification(channel_id, content, ws_id)`),
   `_routing.py` (threads→workstreams with DB-persisted mappings, re-subscribe
   on restart, fork via `resume_ws` on stale owner; `send_notification` ties
   outgoing messages to a workstream so replies route back).
   → a1: `internal/{discord,matrix,stoat}` — restart persistence + the
   bidirectional notification loop are the steal. **M**. [verified, both files]

10. **Doctor safety wrapper + install-profile detection** —
    `turnstone/doctor.py` (2453 lines, LLM-backed, diagnose-only, never
    mutates) — `_mask_secrets`, `_scrub_tool_output`, `_resolve_safe` (path
    confinement), `_reject_option`, `_run_readonly` (every diagnostic output
    secret-masked, every command read-only); `detect_install_profile`
    (docker-compose/systemd/pip/git-source by probing config/env/units);
    `check_versions` (installed vs cluster vs upstream drift).
    → a1: augment `internal/doctor/` (diff a1's coverage first). **M**.
    [verified symbols; a1 diff pending]

11. **Memory nudges via metacognition** — `docs/memory.md` "Nudges" +
    `core/metacognition.py` — proactive save-nudges after a correction, task
    wrap-up, or tool-call rejection, with `nudge_cooldown` (300s), gated by a
    persona memory lever. → a1: agent loop. **S**. [inferred — metacognition.py
    unread, budget]

12. **Eval suite hygiene upgrades** — `eval/core.py` `validate_case` L111
    (fails the whole sweep at startup on malformed specs — e.g. bare string
    where a list belongs, which would otherwise match char-by-char),
    `forbidden_actions` scoring (`score_case_run` L1159 — "must NOT call X"),
    `user_prompts` paraphrase lists (n_runs up to 10, fights prompt
    overfitting), `tests.json` (414-line behavioral-sequencing template).
    → a1: `internal/eval` suite loader + scorers. **S**. [verified]

13. **Skill format constraints cross-check** —
    `core/skill_parser.py` — `MAX_SKILL_DESCRIPTION_LEN = 1536` enforced
    identically at every write surface; recovery regex for malformed YAML
    (bare `description:` with unquoted colon).
    → a1: skill loader cross-check. **S**. [verified L1–60]

## Tier 2 — worth it, bigger

14. **Judge-graded Smart Approvals (LLM tier)** — `core/judge.py` (L195
    `JudgeConfig.smart_approvals`, worker pool ~1868) + `docs/judge.md`
    L58–106 — per-call heuristic verdict (instant) + async LLM judge (≤5
    turns, read-only evidence tools, 1–16 workers); auto-approve only when
    EVERY call has a completed LLM `approve` at confidence ≥0.95 (default);
    fail-closed on any review/deny/sub-threshold/error/timeout/missing-id/
    unjudged sibling; auto-approved tagged `smart_approval` in audit.
    → a1: `internal/judge` — **defer the LLM tier**; #2 alone dissolves the
    approval objection at zero judge cost. **L**. [verified]

15. **Heuristic rule table** — `docs/judge.md` L182–229 — 36 priority-ordered
    rules, tiered critical-deny→low-approve, default-unmatched = medium/0.50/
    review. Port the SHAPE (tiered table, default-deny-for-unmatched floor,
    audit-driven calibration), not the rules (tuned to Turnstone's tool
    names). → a1 rules as data. **S–M**. [inferred content mapping]

16. **Body-free memory index + BM25 relevance pointers** —
    `docs/memory.md` L55–135 + `core/memory_index.py`, `memory_relevance.py`,
    `bm25.py` — model sees an immutable body-free `<memory-index>`
    (scope/type/name/description) captured at first admitted turn for
    prompt-cache stability; after each user turn, BM25 over metadata persists
    up to `relevance_k` (default 5) exact `(scope, name)` pointers as
    first-class system turns; body only via explicit `get` (the only
    access-recording action). Complements a1's semantic memstore (deterministic,
    cache-stable, zero-token-per-hit); do NOT replace embeddings.
    → a1: memory — skim `memory_relevance.py`/`bm25.py` bodies first (unread,
    budget). **M**. [verified docs + file presence]

17. **Typed × scoped memory envelope** — `docs/memory.md` — 4 types
    (user/general/feedback/reference) × 5 scopes (global/workstream/user/
    coordinator/project), identity `(name, scope, scope_id)` upsert; inherited-
    target resolution fail-closed; coordinator scope = durable per-user
    namespace with bidirectional isolation ("children cannot plant rows the
    parent reads"). → a1: memstore multi-scope visibility — a real idea for
    sub-agents; bigger design call than #16's isolated pointer mechanism. **M**.
    [verified docs + migration 061]

18. **`a1 optimize` (UCB prompt/tool-description optimizer)** —
    `optimizer.py` (1952 lines) — runs the eval suite, then a multi-agent
    pipeline (analyst, optimizer, observer, diversifier, tool optimizer) edits
    the developer prompt and tool descriptions until more tests pass; search =
    evolution tree with UCB1 selection (`EvolutionNode`: prompt +
    `tool_overrides`, score, visits); prompt diversifier paraphrases eval cases
    preserving intent. → a1: `cmd/optimize.go` + `internal/optimize/` on the
    existing eval substrate. Read optimizer.py ~L80–400 for pipeline prompts. **L**.
    [verified design]

19. **OpenAPI-first generated SDK pipeline** — `turnstone/api/`
    (`console_schemas.py`, `server_spec.py`, `openapi.py` generator) +
    `sdk/typescript/` (generated TS SDK from committed OpenAPI JSON + vitest
    tests). → a1: `internal/sdkgen` — generate a typed client from the
    MCP/web surface instead of hand-writing APIs. **M**. [verified structure;
    SDK src contents blocked]

20. **MCP registry one-click install** — `docs/mcp-registry.md` +
    `core/mcp_registry.py` — official registry search (cursor pagination),
    source-badged server list (CONFIG/MANUAL/REGISTRY), dynamic install modal
    generated from server metadata (required config/secrets), cluster-wide
    notification. → a1: MCP tools — the "dynamic form from server metadata"
    idea is the steal. **M**. [verified docs + file]

21. **`/link` account-linking + policy-gated channel approvals** —
    `docs/channels.md` L108–125, 250+ — Discord modal collects an API token
    (modal-submitted, never in audit logs) → `channel_users` mapping; admin
    force-link/unlink from console; approvals as native buttons with a
    `PolicyVerdict` enum (none/deny/allow/defer; defer falls through to
    interactive). → a1: channels. **M**. [verified]

22. **Chokepoint π rules → gate purity + per-action credentials** —
    `PRIMER.md` "Fail-closed, said precisely" — reads are not free (the gate
    approves calls, not just writes — injected pages, secret-encoding URLs);
    the gate must be pure; **"a gate in front of an omnipotent tool is a
    suggestion"** → the fix is making approval *be* the key: short-lived
    credential scoped to that action/resource/operation, tools hold no
    standing power; TOCTOU actions need check-bound-to-commit (CAS).
    → a1: `internal/permission` purity tests + `internal/sandbox` per-action
    scoped credentials on top of Landlock. **M**. [verified doc rules; code
    mapping inferred]

23. **Deployment pieces** — `deploy/systemd/` unit templates +
    `docker/healthcheck.py` (external health-check script for supervisors) fit
    a1's no-Docker posture. **S**. [verified listings; contents blocked]

24. **Coordinator child-workstreams** — `console/coordinator_client.py`
    (~3300 lines: `spawn_batch` ≤10 children in one approval with
    partial-success shape, `wait_for_workstream`, batch events with
    succeeded/denied/failed/skipped counters) + `coordinator_idle_observer.py`
    (nudges idle coordinators with unfinished children, caps + cooldown,
    escalation can't silence permanently). → a1: only if long-lived named
    children ever emerge (jobs/handoff covers delegation today). **L**.
    [verified]

## Tier 3 — monitor / niche

- JSON tool contracts per tool (`turnstone/tools/*.json`, 28 files) — low value
  for a1 (schemas live in code). [inferred]
- Output guard (`core/output_guard_judge.py`, 1313 lines) — post-execution
  content checks; second-pass candidate.
- `intent_verdicts` mining — after verdicts exist (#8 is the table).
- Slack Socket Mode — a1 has no Slack channel; skip unless planned.
- Drop-not-block SSE backpressure (console fan-out, per-client 2k queues) —
  if a1's web UI ever fans out.
- Daemon/renewal appendix (`V*=∞`, ready sets) — the pass said "a1 has no
  daemon yet"; **wrong — a1 has the schedule daemon**. Revisit now.
- `lowering.py` wire legalization — provider-compat plumbing; the
  fence-marker-neutralization concept is worth a look only if a1 relays
  untrusted content through wire formats.

## Do NOT port

- **The mathematics itself** (stopping times, drift bounds, renewal-reward,
  hazard-rate decay) — classical results, cited as "Borrowed"; quote when
  justifying budgets, don't implement.
- **PRIMER.md as a second artifact** — it's HYPOTHESIS.md lowered; port the
  formal doc, keep plain-language rules inline in a1 docs. Don't maintain two.
- **Console coordinator stack** (coordinator_client/ui/adapter/alias, console
  routes, ~20 test files) — multi-tenant web console feature; drags the
  HTTP-proxy auth model with it; a1's jobs/handoff + schedule daemon cover the
  delegation niche.
- **The 36 heuristic rules verbatim** — tuned to Turnstone's tool names
  (`spawn_workstream`, `use_prompt`, `recall`…); port the shape only.
- **Judge multi-turn evidence loop** with read-only file tools — adds a second
  tool registry for the judge; start single-turn.
- **`eval/nudges.py`** (2370 lines) — deeply coupled to the
  workstream/coordinator domain; a1 has no equivalent state to seed.
- **HeadlessSession/NullUI plumbing** — a1's eval should drive its own loop.
- **HYPOTHESIS.md symbol tables** (Π, D, μ, τ-family, γ/ρ) — port the check
  mechanisms, not the tables.
- **`turnstone/ui/`** — colors/markdown/spinner only; nothing for a1.
- **BM25 as a replacement for a1's memstore** — complement, not substitute;
  a1's embeddings are ahead on fuzzy recall; Turnstone has no
  consolidation/embedding story.
- **Caddy checks, helm, terraform, openshell** — a1's deployment posture.
- **Python SDK** — does not exist (`sdk/` contains only `typescript/`).
- **`admin.py` + console API** — unverified purpose; a1 has `cmd/a1 web`.
- **Skill scanner** — the generalizable bit (scan untrusted prompt-injected
  text pre-load) is already covered by a1's readguard + JEV.

## Meta-ideas (adopt, not port)

- **Formalism as checklist** — write invariants down, lint them (residue
  regexes, role-window scan), property-test the mechanically checkable
  claims. "Most bugs are a violated invariant nobody had written down."
- **Judge-only-tightens + never-clears + fixed reason menu** — the envelope
  around a1's JEV gate (a1's gate is a decision procedure; this is what goes
  around it).
- **Ledger trichotomy with journal-before-dispatch** — none/unknown/decided;
  crash mid-dispatch must say `unknown`, never `none`.
- **Authority attenuation** — child grants ⊆ parent; route-up, never
  improvise.
- **Provenance closure** — a transformation's output is no more trusted than
  its least-trusted input; control lines never through the summarizer; keep
  originals content-addressed (deletion is itself a gate decision).
- **Chokepoint purity** — "a gate in front of an omnipotent tool is a
  suggestion"; approval must BE the key (per-action scoped credentials);
  TOCTOU actions need CAS.
- **A gate that enforces instead of a scheduler that hopes** — batch-atomic
  all-or-human, fail-closed everywhere (worst case = one extra prompt, never a
  wrong auto-execution).
- **Audit calibration flywheel** — persist every verdict including benign
  ones; mine for policy later.
- **Summary is a cache, not an authority** — lowered docs must stay
  re-derivable; on disagreement the formal doc wins.
- **Treatment/control lift** — measure the delta attributable to a skill, not
  absolute behavior.

## Verification status & grep pointers

Unverified/blocked items and where to close them:
- `core/memory_relevance.py`, `bm25.py`, `metacognition.py` bodies (~200–400
  lines total) — skim before #11/#16.
- `HYPOTHESIS.md` formal body (γ decision domain, ρ contract),
  `docs/governance.md` L1–290, `docs/architecture.md` symbol→module map (the
  actual agent loop lives in `session_worker.py`/`admission.py`, not a
  `loop.py`) — before the governance landing plan (#1).
- `eval/core.py` L1411–1530 (`_run_iteration`, treatment/control injection) +
  `tools/skills.json` — before #4.
- `server.py` routes (6870 lines, hand-rolled dispatcher —
  `grep -n '"/' turnstone/server.py | head -50` or read
  `api/server_spec.py`), `docs/api-reference.md` (3353 lines),
  `docs/docker.md`, `admin.py` purpose, SDK src contents, optimizer.py
  pipeline prompts (~L80–400) — before #18/#19.
- a1's `internal/doctor` coverage vs Turnstone's four checks — before #10.
- Coordinator line numbers (~18377, ~19273, 22577) are from grep at report
  time; re-locate before reading.

## Implementation reading list (in order, for the first ports)

1. `lint_hypothesis.py` (whole file) → #5.
2. `docs/judge.md` §Smart Approvals (L58–106) + §Session Integration
   (L295–352), then `session.py` gate machinery (~19273) → #2.
3. `session.py` `_execute_tools` (~18377) + `_CtrlCSafeThreadPool` (L669) → #3.
4. `eval/core.py` scorer (L1017–1216) + `eval_skill_adherence.json` → #4.
5. `HYPOTHESIS.md` composition appendix (authority attenuation, provenance
   closure) → #6/#7.
6. `docs/memory.md` + `core/memory_index.py` → #16.
7. `channels/_protocol.py` + `_routing.py` → #9.
8. `optimizer.py` ~L80–400 → #18.