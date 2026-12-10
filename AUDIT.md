# AUDIT

Harness-wide audit findings. Listed, not fixed. Severity: **major** (real bug or data-loss risk), **minor** (fragile, surprising, or under-documented), **nit** (cosmetic or stylistic).

> **Status (2026-12-10):** fix pass completed — 18 of 22 findings fixed (1 major, 10 minor, 7 nits), 2 verified false positives, 2 nits deliberately left (see Resolution). Full suite green; gofmt/vet clean. Per-finding outcomes in the Resolution section at the bottom.

---

## internal/agent/engine.go

1. **major** — `engine.go:1822,1851,1864,1879,1974,2007,2028` — Synthetic messages (zero-rank note, verify-stop note, completion nudge, verdict-gate note, budget-grace note, tool-budget note, extension steer) are appended to session history as `RoleUser` without `Runtime: true`. `BuildContext()` replays them as user utterances. `recentUserMessages()` (line 1438) filters on `!msgs[i].Runtime`, so memory-outlet consolidation treats these harness notes as real user messages when resolving pronouns and building conversation context. The consolidation LLM sees fake "user" turns and may extract memories from them.

2. **minor** — `engine.go:1184-1206` — `ContextTokens()` comment says "the template + project context + MCP block" but `systemPrompt()` returns the persona prompt verbatim when `ReplacesSystemPrompt()` is true. The doc/implementation mismatch will surprise anyone tuning the /context footer.

3. **minor** — `engine.go:1628-1682` — Overflow-recovery progress gate is one-sided: when compaction buys ≥5% (`after*20 >= before*19`), it `continue`s without incrementing `overflowStreak`. The streak only resets on a successful stream round (line 1704). A sequence of ≥5%-success compactions that still overflow loops until `runCompact` returns `did=false` — bounded, but the `overflowStreak < max` check is effectively bypassed for the productive-compaction case. Verify this is intended.

4. **minor** — `engine.go:1963` vs `1813` — `EmitTurnEnd(toolRounds - 1)` on the tool-round path vs `EmitTurnEnd(toolRounds)` on the no-tools path. The `-1` is only correct because `toolRounds` was already incremented at line 1904. Fragile asymmetry; off-by-one waiting to happen.

5. **minor** — `engine.go:57,61-80` — Double global registry: `activeEngine` (atomic.Value) mirrors `engineaccess`'s own registry, with a manual nil-vs-typed-nil workaround documented at 63-68. Two sources of truth for "the active engine"; a new contributor will miss one.

6. **minor** — `engine.go:800-810` vs `836-894` — `SetPersona` doc lists 4 applied settings; `applyPersonaSettings` silently ignores resolver miss (864-874, comment admits user "will see the wrong model in use") and returns early when `permissionModeSetter == nil` (884-886) *after* having possibly already applied a model change — partial application with no report.

7. **nit** — `engine.go:2061-2143` — `runCompact` has 5 params and two OR'd trigger rulers; `force` semantics are triple-negated. Correct as written but the densest block in the file.

8. **nit** — `engine.go:942-976` — `defaultEvidenceLedger`: on vault path, `SetChecks`/`Load` errors are logged and dropped; corrupt receipts "start from a clean slate" silently. A one-line note that this *loses the regression ratchet* on resume would help.

9. **nit** — `engine.go:1521-1580` — Loop entry resets 10+ pieces of state (`turnContract`, `turnVerify`, `turnBudget`, `toolRoundsLive`, guardrails, streaks…) with no single `resetTurnState()` helper; easy to add a new counter and forget one reset.

10. **nit** — `engine.go:1607-1611` — Delivered-partial contract: `persistDeliveredPartial` is never called on the no-text path even when the error is transient; combined with `transientRetries` at 1689 the retry ladder has three interacting exit conditions only explainable by reading the whole block.

11. **nit** — `engine.go:90` vs `1757` — `defaultMaxToolRounds = 64` duplicated in prose ("default 64-round cap").

12. **nit** — `engine.go:1245-1264` — `toolsSchemaValueBytes` default case returns 0 for numbers/bools; fine for an estimate but undocumented.

13. **nit** — `engine.go:2168,2226` — Two nanosecond clocks for id generation (`compaction-%d`, `assistant-%d`), no shared id generator. Collision-free in practice.

14. **nit** — `engine.go:568-593` — `personalConfig()` nil-checks `engine == nil` but `personalCalendarDir()`/`personalMailDir()` do not (they'd panic on nil engine; unreachable in practice since callers guard).

---

## internal/configserver/server.go

15. **nit** — `server.go:74` — Duplicated `// ModelDoc describes a single model entry.` comment line (line 74 is a stale duplicate of line 73's first sentence).

16. **minor** — `server.go:844` — `config.yaml` written 0644 with API keys in it. The `//nolint:gosec` comment acknowledges G306, but 0600 would be safer for a file containing credentials. The `.bak` file (line 840) is also 0644.

17. **minor** — `server.go:333-337` — Config server has loopback-only guard (`isLoopbackHost`) but no token/auth. Any local process can reach `127.0.0.1:<port>/api/config` and read/write the full config including API keys. The TUI launches this on a random port per run, which is the only protection.

---

## internal/artifacts/artifacts.go

18. **minor** — `artifacts.go:86-132` — `evict` swallows removal failures (`os.Remove` error is dropped) and returns nothing to `Save`. If removal fails (EACCES, EPERM), the store can silently exceed its cap or lose the "newest survives" guarantee. `Save` has no way to know eviction partially failed.

---

## internal/permission/

19. **minor** — `rules.go:9-26` — `defaultSensitivePaths` covers `~/.ssh`, `~/.a1/config.yaml`, `~/.aws/credentials`, `~/.gnupg`, `/etc/shadow` — but NOT `~/.a1/a1.db` (conversation history, memories, persona data). In `--yolo` mode, `WorkspaceOnlyReads` fires as Ask → folded to Allow, so the model can read all past conversations without asking. Default mode Ask-gates it, so it's not a silent leak, but the deny list is incomplete for the `~/.a1` directory.

---

## internal/components/theme.go

20. **minor** — `theme.go:148,156` — `IdentityOrSuccess` and `TitleOrForeground` use `Fg.Kind != 0` to detect "set" vs "not set". This conflates "explicitly set to DefaultColor (Kind=0)" with "zero-value Theme". Currently safe (no theme uses DefaultColor for Identity), but a future theme could break the fallback silently. `TerminalTheme` intentionally uses DefaultColor for Title (line 112), relying on the fallback — fragile.

---

## internal/memstore/

21. **nit** — `internal/memstore/` lacks a `doc.go` while every sibling package has one. Inconsistent with the repo's documentation convention.

---

## internal/extension/proc.go

22. **nit** — `proc.go:306-320` — `rpcWait` checks `p.closed.Load()` at entry, but there's a TOCTOU window: `closed` could be set between the check and the stdin write. The write would then error on closed stdin, so it's handled — but the race is worth a comment.

---

## Sub-agent audit coverage gaps

The four sub-agents dispatched for this audit hit the step budget before covering all target files. Areas **not fully audited**:

- `internal/agent/executor.go` (1352 lines) — only engine.go was fully read.
- `internal/agent/session.go`, `memory_inlet.go`, `memory_outlet.go`, `runtime_rider.go`, `contract.go`, `evidence_record.go` — partially read or not read.
- `internal/tui/controller/controller.go` (1582 lines) — constructor pattern checked, no deep audit.
- `internal/tui/transcript/mapper.go` (941 lines) — not audited.
- `internal/tools/` individual tool packages — only permission gate and readtool path handling checked.
- `cmd/main.go`, `bootstrap.go`, `doctor.go`, `toolaudit/` — not audited.
- `internal/doctor/`, `internal/persona/`, `internal/memstore/` internals — not audited.
- `ext/go/` SDK — not audited.

A follow-up audit with fresh sub-agents (or a turn where the step budget is known to hold) should cover these.

---

## Resolution (fix pass, 2026-12-10)

Outcome per finding. "Fixed" = code/doc changed + suite green. New regression tests noted where the fix is behavioral.

| # | Sev | Finding | Outcome |
|---|-----|---------|---------|
| 1 | major | Synthetic harness notes leak into memory consolidation as fake user turns | **Fixed** — new `harnessNote()` helper marks all 7 synthetic-note appends `Runtime: true`; consolidation/transcript/compaction/usage now skip them. Regression: `TestHarnessNotesAreRuntimeMarked`. |
| 2 | minor | `ContextTokens()` comment vs persona takeover | **Fixed** — comment now names the persona-takeover path. |
| 3 | minor | Overflow-recovery streak "one-sided" | **False positive** — the audit inverted the progress-gate condition. The streak increments on *every* retry (bought >5%, numberless, or unmeasurable); the only non-incrementing exit surfaces the error and leaves the loop. Bounded by `maxConsecutiveOverflowRecoveries`. No change. |
| 4 | minor | `EmitTurnEnd` toolRounds-1 vs toolRounds asymmetry | **Fixed (doc)** — verified correct (the -1 mirrors the `toolRounds++` so TurnEnd balances the round's TurnStart); added a comment pinning the invariant. |
| 5 | minor | Double active-engine registry | **Fixed (doc)** — mirror is required to break the tools→agent import cycle; documented why both writes must stay in sync. |
| 6 | minor | `SetPersona` partial application, silent | **Fixed** — resolver-miss and setter-nil-with-mode-requested now emit `debuglog` lines. |
| 7 | nit | `runCompact` density | **Left** — correct as written; pure density, no behavior at stake. |
| 8 | nit | Evidence ledger corrupt-receipt silent reset | **Fixed (doc)** — doc now states the cost (resume from corruption loses the ratchet). |
| 9 | nit | Loop-entry reset sprawl | **Fixed** — extracted `resetTurnState()`; one named home for all per-turn engine resets. |
| 10 | nit | Retry-ladder comprehensibility | **Fixed (doc)** — added the ordered ladder comment (partial → overflow → transient → surface). |
| 11 | nit | `defaultMaxToolRounds` hardcoded in prose | **Fixed** — prose now references the constant, not the number. |
| 12 | nit | `toolsSchemaValueBytes` scalar default undocumented | **Fixed (doc)** — comment explains the estimate excludes scalars. |
| 13 | nit | Two nanosecond id clocks | **Left** — collision-free in practice; unifying is churn without a payoff. |
| 14 | nit | `personalCalendarDir`/`MailDir` nil-panic | **False positive** — both delegate to `personalConfig()`, which nil-checks the engine first. |
| 15 | nit | Duplicated `ModelDoc` comment | **Fixed** — stale duplicate line removed. |
| 16 | minor | config.yaml written 0644 with API keys | **Fixed** — 0600 on create *and* `chmod` to enforce it on pre-existing files; `.bak` likewise. |
| 17 | minor | Config server: loopback-only, no auth | **Fixed** — per-run token armed by `Start()`, set as an HttpOnly SameSite=Strict cookie on the editor page, required on every non-page request. Loopback still gates remote; the cookie gates raw local callers. Regression: `TestConfigTokenEnforcement`. |
| 18 | minor | `evict` swallows removal failures | **Fixed** — `evict` now returns the failure; `Save` logs it via debuglog (save itself still succeeds). Regression: `TestEvictReportsRemovalFailure`. |
| 19 | minor | Sensitive-path deny misses `~/.a1/a1.db` | **Fixed** — added a1.db (+ -shm/-wal) and config.yaml.bak to the deny list; it is a hard Deny, so yolo (which folds only Ask) can no longer read the session store. Regressions: `TestReadSessionStoreDenied`, `TestReadSessionStoreDeniedInYolo`. |
| 20 | minor | Theme `Kind != 0` conflates unset/DefaultColor | **Fixed (doc)** — contract documented on both helpers; TerminalTheme's reliance on the fallback is now explicit. |
| 21 | nit | memstore lacks doc.go | **Fixed** — added `doc.go` (package purpose, scope isolation, dedupe band, retrieval Params). |
| 22 | nit | `rpcWait` TOCTOU window | **Fixed (doc)** — comment explains the write is the authoritative guard and failPending drains the pending channel, so the window leaks nothing. |

**Verification:** `go build ./...` and `go vet ./...` clean; `go test ./...` green (all packages); gofmt clean on every touched file.
