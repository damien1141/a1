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