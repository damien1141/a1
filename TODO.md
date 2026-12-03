# TODO

**Nothing urgent. Four items left, all deliberately deferred with a reason.**

Closed this session: build trustworthy, eval producing data, `diagnostics` +
`multi_edit` shipped, and the system prompt taught to reach for them.

---

# ▸ OPEN

## LSP upgrade — when Go-only stops being enough

`diagnostics` shells out to `go vet` / `go build`. That works because both ship
with Go — no extra binary, no version to match. `gopls` would give two things the
current tool cannot:

- **Diagnostics without a full rebuild.** `go vet ./...` re-checks the world; gopls
  keeps an index and answers in milliseconds. Matters on a large tree.
- **Hover and goto-definition.** The model could ask "what type is this?" instead of
  reading the file.

Deferred because it is not free: `gopls` is a versioned binary the harness would have
to install and keep in step with the Go toolchain. The tool contract does not change
when it lands — `DiagnosticsTool` swaps its command layer.

- [ ] Install/vendor `gopls`, add a mode that talks LSP instead of shelling out.
- [ ] Add `hover` / `definition` modes to the same tool.
- [ ] Keep the `go vet` path as the fallback when gopls is absent — the tool must
      never depend on a binary the user may not have.

## Deliberately not doing

- **Per-request billing** (`X-Request-ID`). One round trip per request, and it
  excludes refunds — so it would disagree with the aggregate the footer already
  shows. Two numbers that disagree is worse than one that is a day old.
- **Tool-result relevance before injection.** Chunk B's byte cap bounds the damage.
  Replacing it means a model call per chunk of every large tool result — on a path
  that costs nothing today. Deleting content is the irreversible direction, and the
  dedupe near-identical false positive is direct evidence this classifier is not
  reliable enough for it.
- **Session replay for debugging.** `a1 eval replay` half-does this. Finish it only
  when there is a debugging session that actually needs it.

---

# ▸ DONE THIS SESSION

Detail in [CHANGELOG.md](CHANGELOG.md) and git history.

## Build is trustworthy

- **116 files unformatted + 83 more** under the real formatter set (gofumpt +
  goimports + golines — gofmt alone was not enough, which is why lint kept failing).
- **Both workflows installed nothing** `searchtool` needs → nightly red 3 nights
  with `ripgrep (rg) not found in PATH`.
- **Flakes root-caused: package parallelism, not timing.** Six *different* tests
  failed once each. `go test ./...` runs up to GOMAXPROCS *packages* at once (22
  here); the bridge tests spin real HTTP servers whose goroutines get starved past
  even a 10s wait. `-p 8` measured **0 failures across 5 runs** vs ~1 per 6.
  Ruled out first: tight budgets, file descriptors, a data race.

## Eval produces data

- **`eval_runs` had zero rows — it had never run.** First real run: 13/14 green.
- **Every run reported `tokens 0`.** `llm.Message.Usage` is `json:"-"` (blank after
  reload); the counts ride `SessionMessageEntry.Usage`. Verified 191,767 end-to-end.
- **`eval_runs` had a writer and no reader** — data was write-only. `a1 eval history`
  now reports latest-per-task, so `--only` chunks compose:
  **9/14 green, avg 1.2 rounds, 301k tokens.**
- `--pace` / `--retry-delay` for rate-limited keys.

## Two new tools, and the prompt taught to use them

- **`diagnostics`** — type-checks via `go vet`/`go build`, returns `file:line:col`.
  Verified: catches a broken symbol in one round trip.
- **`multi_edit`** — atomic multi-file refactor. Every edit resolves in memory
  first; if any fails, *nothing* is written. Chaining `edit` calls already worked
  but was not atomic: edit 3 of 5 failing left the tree half-rewritten.
- **Both were invisible** — shipped, tested, registered, and never named in the
  system prompt. A tool the model is not told about is a schema it will not reach
  for. `# Change` now says when to prefer each, pinned by a test.
- **Descriptions trimmed** 8,840 → 8,555 tok (27.0% → 26.1% of 32K). Two tools cost
  570 tokens and nearly exhausted the 28% guard. Cut the persuasive half, kept the
  operational half. New guard caps total description bytes.

## Bugs found and fixed (all have tests)

- **4 decision-model gates silently dead** — floors above the wire's real range.
  `Certainty()` is `max(p,1-p)`, not 1.0-scaled. Now centralised in
  `jev.FloorStandard` / `FloorLenient` / `FloorConservative`.
- **Forget memory 500** — FK constraint; deleted the parent row before children.
- **Heatmap 274× wrong** — summed context size per message instead of peak per session.
- **6 config settings unreachable** — including the whole sub-agent routing block.
- **4 config sections silently deleted by any save** — 5th occurrence of that bug.
- **Sub-agent palette toggle 404'd** — handler existed, route never registered.

---

# Reference — why things are the way they are

Skip unless you are about to change one of these. Full design prose is in
[CHANGELOG.md](CHANGELOG.md) and git history.

### Skills are three tools (A)

The single tool returned name + triggers + routing for all 42 skills on every
call (2,462 tok). Splitting means the model pays for depth it asks for. The
non-obvious part: **`activate_skill` must record the pick for `skillstats`** — the
catalog bandit keys off picks, so a new activation path that never recorded would
have silently starved the demotion logic and unhelpful skills would stop sinking.

### The tool-output cap exempts `readable` tools (B)

A `read` result IS the content the model asked for; cutting it to a tail is a
wrong answer, not a saving, because the model re-reads and pays twice.
Output-producing tools (bash, fetch, search) are the ones whose tail is
representative. This was the bug in the first attempt — capping everything broke
an overflow-recovery test whose fixture used a `Readable` tool.

### Compaction falls back `jev` → `llm`, never → `off` (D)

`off` must be something the user chose. Falling into it from a config gap or an
unavailable decision model would turn a missing key into a session that silently
overflows. Safety rules (user/system messages never omission candidates) run
**before** the model is asked, so no verdict can override them.

### JEV is a filter on spending, never a dependency (C, G, H)

Every site follows the same shape: nil/error/indecisive falls through to the
existing behaviour. A decision model that is down must never change how memories
merge, whether a turn is nudged, or which model a spawn uses. The one thing it can
do is *skip* spend it is confident about.

### The provider is the source of truth for money (H)

Not local token×price arithmetic: refunds exist and a local model has no concept
of them; reasoning tokens are billed but reported outside `totalTokens` so any sum
diverges; cached reads are priced far lower than input. Month-to-date reads the
reported total, never a sum of `byModel`, because the provider floors net cost per
bucket.

### Config sections need carry-on-omit (A, C, D, F, H)

Five separate times, adding a config section without carry protection meant an
unrelated editor save silently wiped it — a SearXNG URL, the learning block, the
usage API key, the agents candidate pool, and then four sections at once (memory,
matrix, stoat, discord) that had no editor counterpart at all. Any new section
needs a `ConfigDoc` type plus an entry in the carry block **and** in the two
coverage tests, or it is a data-loss bug waiting for the first save.

### A fixture that measures zero wrong merges can still be missing the case (G)

The dedupe band defaulted to `merge` because the fixture measured **zero** wrong
merges. The fixture had no near-identical-but-distinct pair, so it could not see
the failure it was asked to rule out — and the live path was merging "decay probe
number 5" with "number 6" the whole time. **A green fixture is evidence about the
fixture as much as the code.** The fix was a new case, not a new threshold; the
wrong merge then appeared immediately and the default was withdrawn.

### A silent no-op looks exactly like a careful feature (G)

Both JEV sites shipped measuring **zero verdicts** and neither raised an error:
dedupe's question returned ~0.01 for every pair (including identical text), and
completion's certainty gate discarded everything because a `Score` answer carries
no confidence. From the outside, both looked like a cautious system declining to
act. **A fixture with known answers is what tells the two apart** — logging alone
would have shown "no decisions" indefinitely without saying why.

### A bare question about two quoted strings is a weak signal (G)

Probing ten phrasings: "do these state the same fact?" scored ~0.01 regardless of
the answer. Wrapping it in a **situation** ("it already stored X, it is about to
store Y, is Y a duplicate?") moved scores into a usable 0.2–0.8 range. The same
fix worked for completion. And every **richer** enum measured worse than the
binary verdict — a four-way classification fragmented into noise. When a decision
model underperforms, suspect the framing before the threshold.

### A guard that fails on day one for being correct gets ignored (E)

The fixed floor measured 8,201 tokens against a 32K window — 9 tokens over the
exact quarter. The guard asserts 28%, not 25%: headroom for one ordinary addition,
still tight enough to catch a real regression.
