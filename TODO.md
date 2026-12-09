# TODO

**Nothing open.**

---

# ▸ OPEN

## vector_search retrieval upgrade — DONE

Three ideas borrowed from
[cogito-estella](https://github.com/DeliVali/cogito-estella) (Apache-2.0,
v0.20.1). Not adopted as a dependency: it is a Python MCP server (spacy +
onnxruntime, torch for the full profile) and a1 already has `vector_search`
(`internal/tools/vectortool` + `internal/vector`, Ollama embeddings,
vault-backed hybrid dense+FTS5). These are the parts that are pure Go.

- [x] Sentence-level chunking for prose with its heading path
      (`internal/vector/chunk.go`). Markdown/text/RST split on blank lines, each
      chunk tagged `[Title § Section]`; code keeps fixed line windows
      (`ChunkFile` dispatches by extension). Wired into `ChunkFiles` and the
      vault store's reindex. The heading rides the `Chunk` and the rendered
      `@file` block (`// § …`), so a reply cites the section, not an opaque
      line range. The vault schema gains a `heading` column with an
      `ALTER TABLE` migration for old vaults.
- [x] Token-budgeted replies + an honest low-confidence mark
      (`internal/vector/budget.go`). `vector_search` takes a `budget` param;
      the rendered reply is cut on a line boundary and says it was cut. A best
      dense cosine under `LowConfidenceCosine` (0.3) adds a "Low confidence"
      note and keeps the results. Every chunk now carries the cosine it earned
      (`Chunk.Score`), which is what the mark reads.
- [x] Identifier-part matching for code ranking (`internal/vector/ident.go`).
      `IdentifierParts` splits camelCase/snake_case (acronym runs kept whole);
      `BoostByIdentifier` re-orders by a bounded 1–2x multiplier, so
      `timeout` ranks `timeoutSeconds` above `timeouts` without burying a
      stronger semantic match. Wired into `runVectorSearch`.
- [x] Tests: `chunk_test.go`, `budget_test.go`, `ident_test.go`,
      `ident_boost_test.go`, `vaultstore_migrate_test.go` (vector);
      `boost_test.go`, `budget_test.go`, `render_test.go` (tool).
- [x] `go build ./...`, `go vet`, and the touched packages green. Fixed
      floor 8,745/32K = 26.7% (under the 28% guard).

## Yolo tool-call budget — DONE

The bug: switching to yolo from a TUI that booted without `--yolo` did not
apply unlimited tool calls. Root cause was NOT the enforcement predicate —
`permission.Unrestricted` already recognizes every yolo shape. The gap was the
value the surface reads: `MaxToolCalls()` returned the raw stored budget.

- [x] `Engine.MaxToolCalls()` derives unlimited from the live gate.
- [x] `EngineController.MaxToolCalls()` delegates to the live engine.
- [x] Tests: `toolbudget_switch_test.go`, `controller_yolo_test.go`.

## multi_edit TUI parity — DONE

- [x] `isEditTool` admits `multi_edit` → `DiffBlock`.
- [x] `multiEditDetail`: one file → path; more → `"N files"`.
- [x] Phase 3 emits one `Updated <path>.` + diff per file.
- [x] Tests: `mapper_multi_edit_test.go`, `diff_block_multi_test.go`.

## LSP upgrade — when Go-only stops being enough

Closed: `gopls` is optional and deferred. `diagnostics` uses `go vet` /
`go build` (ships with Go). Symbol lookup is AST-based.

## Deliberately not doing

- **Per-request billing** (`X-Request-ID`).
- **Tool-result relevance before injection.**
- **Session replay for debugging.**
- **Adopting cogito-estella as a dependency.** Python + spacy + onnxruntime
  against a single Go binary; the three ideas above are the parts worth taking.

---

# ▸ DONE THIS SESSION

## Build is trustworthy

- **116 files unformatted + 83 more** under the real formatter set.
- **Flakes root-caused: package parallelism.** `-p 8` measured **0 failures
  across 5 runs**.

## Eval produces data

- **`eval_runs` had zero rows — it had never run.**
- **Every run reported `tokens 0`.**
- **`a1 eval history` now reports latest-per-task.**

## Two new tools, and the prompt taught to use them

- **`diagnostics`** — type-checks via `go vet`/`go build`.
- **`multi_edit`** — atomic multi-file refactor.
- **Descriptions trimmed** 8,840 → 8,555 tok.

## Bugs found and fixed (all have tests)

- **4 decision-model gates silently dead.**
- **Forget memory 500** — FK constraint.
- **Heatmap 274× wrong.**
- **6 config settings unreachable.**
- **4 config sections silently deleted by any save.**
- **Sub-agent palette toggle 404'd.**
- **`diagnostics` non-Go-workspace test.**
- **Yolo tool-call budget on a runtime switch.**
- **vector_search: prose chunking, budget/low-confidence, identifier boost.**

---

# Reference — why things are the way they are

### Skills are three tools (A)

**`activate_skill` must record the pick for `skillstats`.**

### The tool-output cap exempts `readable` tools (B)

A `read` result IS the content the model asked for.

### Compaction falls back `jev` → `llm`, never → `off` (D)

`off` must be something the user chose.

### JEV is a filter on spending, never a dependency (C, G, H)

nil/error/indecisive falls through to the existing behaviour.

### The provider is the source of truth for money (H)

Refunds exist and a local model has no concept of them.

### Config sections need carry-on-omit (A, C, D, F, H)

Five separate times, adding a config section without carry protection meant
an unrelated editor save silently wiped it.

### A fixture that measures zero wrong merges can still be missing the case (G)

A green fixture is evidence about the fixture as much as the code.

### A silent no-op looks exactly like a careful feature (G)

A fixture with known answers is what tells the two apart.

### A bare question about two quoted strings is a weak signal (G)

Wrapping it in a situation moved scores into a usable range.

### A guard that fails on day one for being correct gets ignored (E)

The guard asserts 28%, not 25%.
## Tool-surface QoL audit — DONE (2026-12-09)

As the LLM consumer of this harness: audited every registered tool's
description, parameter schema, and error paths. Findings + fixes in
doc/tool-audit.md. 12 fixes applied (5 codetool description lies, bash
timeout/params, write silent-truncate, read/edit/search param texts,
contract evidence guidance, agenttool trio, schedule timezone/role,
calendar range cap, prompt-ceiling re-measure, memory-loop test env fix).
Agent package now green. Gaps (batch-2 P2 + batch-3 unread tools, two
deferred low-priority tweaks) recorded in the audit doc.

## YOLO round-cap bug — FIXED (2026-12-09)

`maxRounds` (default 64) fired under every gate, so `a1 run --yolo`
dead-ended with ErrMaxRounds after 64 tool rounds (and the TUI still
prompted "continue?" under yolo). The round cap now honors the same
unrestricted-gate exemption as the `maxToolCalls` budget — under yolo it is
lifted and the turn runs until the model stops. Non-yolo unchanged. Engine
fix + `TestLoopMaxRoundsUnlimitedUnderYolo`; round-cap tests moved to a
permit-but-not-unrestricted test gate. agent/tui/cmd packages green.

## Test-suite robustness + version parity — DONE (2026-12-09)

Outside-repo tests broke whenever go test's work dir landed inside the repo
(noexec /tmp forces GOTMPDIR inside), so git detection found the repo. Added
`internal/testutil.NonRepoDir` and pointed 7 packages' tests at it
(gitx, pathutil, snapshottool, diffreview, permission, agent/prompt,
diffpane); fixed browsertool's hardcoded /tmp screenshot prefix and restored
the versioned README header (`# A1 v2.0.1`) + made the parity test locate it.
Full `go test ./...` green in the repo work-dir env.

## noexec /tmp test execution — FIXED (2026-12-09)

Hardened Artix mounts /tmp noexec, so every test that builds and runs a
throwaway binary under `t.TempDir()` died with `fork/exec /tmp/...: permission
denied` under a bare `go test` (only `make test`'s in-repo TMPDIR hid it).
Added `internal/testutil.ExecDir` — probes os.TempDir → repo parent → GOTMPDIR
→ the test binary's own tree for a filesystem the kernel will exec from — and
repointed the six affected suites at it: extension loader (6 tests), agent ext
runner, cmd bootstrap PATH stubs, cmd/toolaudit build dir, bashtool fake-git
tree, toolmanager fake-bun tree. Bare `go test ./...` (157 pkgs) and
`make test` (159) both green; gofmt + vet clean.

## Recorded (see CHANGELOG.md for the full entries)

ZCode UI port (batches 1–3: theme, banner dock, session context menu,
selection tooltip, slash picker, file browser, persona chip, sources
pills, status strip, tips row), backend steals B1/B2/B3 (bash gate
segments, artifact store, strict inbound JSON), Turnstone T1–T4 (fetch
SSRF guard, output guard, `a1 doctor`, OpenAPI spec + drift test),
edit usability pass, umask test fix. All shipped and verified; the
detailed per-item records live in CHANGELOG.md. Bash command registry
and tool capability contracts: CUT (E1b verdict stands).
