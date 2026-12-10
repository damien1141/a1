// Package memstore is the persistent semantic-memory store behind the
// agent's memory system — the "soul" that lets a persona recall facts
// across sessions instead of relearning them.
//
// Memories are traces in a pure-Go SQLite database (FTS5 for full-text
// recall), in per-namespace tables. Each trace carries a scope and a kind:
// project-scope traces live or die with a git root, user-scope traces follow
// the person, and companion kinds (identity, beat, affect, bit) ride with the
// user across projects. scopeWhere is the one WHERE clause that enforces that
// isolation and must never leak across modes.
//
// The write path (Insert) merges near-duplicates: a lexical cosine proxy
// proposes a merge, and a JEV decision band confirms or vetoes it, so "uses
// Neovim" and "prefers Neovim" do not pile up as separate facts. The read
// path (Retrieve) scores candidates by base activation, context match, and
// FTS recall, weighted by Params — the temperament knobs (decay tau, salience
// gain, keyword weight, diversity, …) parsed out of a persona's system prompt
// by soul.go. Revise and Forget mutate in place; Forget honours foreign keys
// so no orphan rows survive.
//
// Embeddings are pluggable via the Embedder interface; ollama_adapter.go wires
// the local Ollama embedder. Nothing here talks to the model directly — the
// agent's memory inlet (retrieval) and outlet (consolidation) sit above.
package memstore
