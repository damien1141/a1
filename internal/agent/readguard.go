package agent

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/damien1141/a1/internal/llm"
)

// Read-before-edit guard, ported from Claude Code's FileEditTool invariant:
// a mutation tool may not edit a file whose current content the session has
// not provably seen. Blind edits are the most common agent failure class —
// the model edits against a remembered version and clobbers changes it never
// read.
//
// The guard reuses the read cache the elider maintains (same entries, same
// compaction-aware liveness check), so the anchor is exactly "the session
// read this file's current content and that read still rides in the live
// context". Three refusal shapes, each with a fix the model can execute:
//
//   - never read          → read it first
//   - read compacted away → read it again (the content is gone from context)
//   - read cleared        → read it again (micro-compaction tombstoned the result)
//   - changed since read  → read it again (the model's copy is stale)
//
// A successful write/edit/multi_edit re-anchors the cache as "authored": the
// model produced the current content itself, so no live read is required —
// but a later external change still stales the anchor.
//
// Fail-open rules: no engine session, no read cache (bare executor), or
// unparseable args all pass — the guard only ever ADDS refusals, never
// changes what the tools themselves allow.

// SetReadGuard installs the engine-side read-before-edit guard. fn reports
// (refusal message, refused). Nil = disabled (bare executors, tests).
func (e *Executor) SetReadGuard(fn func(toolName string, args json.RawMessage) (string, bool)) {
	if e == nil {
		return
	}
	e.readGuard = fn
}

// SetReadAnchor installs the engine-side post-success anchor: after a
// successful file mutation the engine re-anchors the read cache to the
// content the session just authored. Nil = disabled.
func (e *Executor) SetReadAnchor(fn func(call llm.ToolCall, args json.RawMessage)) {
	if e == nil {
		return
	}
	e.readAnchor = fn
}

// guardReadBeforeEdit is the Engine-side read-before-edit guard: it refuses
// a write-family call (write, multi_edit) that targets an existing file whose
// current content the session has not provably seen. Missing files pass —
// creating a new file is always allowed, and the tool reports its own errors.
func (engine *Engine) guardReadBeforeEdit(toolName string, args json.RawMessage) (string, bool) {
	if engine == nil || engine.session == nil {
		return "", false
	}
	raw := mutationTargets(toolName, args)
	if len(raw) == 0 {
		return "", false
	}
	engine.readCacheMu.Lock()
	defer engine.readCacheMu.Unlock()
	// A nil cache means nothing has been read yet — the most common blind-edit
	// case — so it refuses like any other unseen file. The "no tracking
	// installed" fail-open belongs to the executor seam (readGuard == nil on
	// bare executors), not here: every real engine installs this guard.
	var refused []string
	for _, p := range raw {
		full := engine.resolveMutationPath(p)
		info, err := os.Stat(full)
		if err != nil {
			continue // missing/unreadable: creating it is allowed
		}
		entry, ok := engine.readCache[full]
		switch {
		case !ok:
			refused = append(refused, fmt.Sprintf("%s — never read in this session", p))
		case entry.cleared && !entry.authored:
			refused = append(refused, fmt.Sprintf("%s — your earlier read was cleared from context by micro-compaction (old tool results get trimmed to save space)", p))
		case !entry.authored && !engine.readResultLive(entry.callID):
			refused = append(refused, fmt.Sprintf("%s — your earlier read is no longer in context (the conversation was compacted)", p))
		case !info.ModTime().Equal(entry.mtime):
			refused = append(refused, fmt.Sprintf("%s — changed since you last read it", p))
		}
	}
	if len(refused) == 0 {
		return "", false
	}
	return "edit refused — the harness will not mutate a file whose current " +
		"content you have not seen:\n\n" + strings.Join(refused, "\n") +
		"\nRead each file with the read tool (refresh:true if you believe your " +
		"copy is current), then retry.", true
}

// anchorAuthoredWrite re-anchors the read cache after a successful file
// mutation: the model authored the current content, so the guard accepts it
// without a live read message. The anchor carries the file's mtime at anchor
// time — a later external change still stales it.
func (engine *Engine) anchorAuthoredWrite(call llm.ToolCall, args json.RawMessage) {
	if engine == nil || engine.session == nil {
		return
	}
	raw := mutationTargets(call.Function.Name, args)
	if len(raw) == 0 {
		return
	}
	engine.readCacheMu.Lock()
	defer engine.readCacheMu.Unlock()
	if engine.readCache == nil {
		engine.readCache = make(map[string]readCacheEntry)
	}
	for _, p := range raw {
		full := engine.resolveMutationPath(p)
		info, err := os.Stat(full)
		if err != nil {
			continue // vanished between run and anchor: nothing to anchor
		}
		engine.readCache[full] = readCacheEntry{
			callID:   call.ID,
			mtime:    info.ModTime(),
			args:     "", // never an elision identity: post-anchor reads serve full content
			authored: true,
		}
	}
}

// resolveMutationPath applies the same resolution as elideUnchangedRead:
// absolute paths clean, relative paths join the session cwd.
func (engine *Engine) resolveMutationPath(p string) string {
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	return filepath.Join(engine.SessionCwd(), p)
}

// mutationTargets extracts the file paths a write-family call will touch.
// write: the 'path' target of mode=edit|write (empty mode = write). edit:
// standalone edit tool's path (registered by name only in some builds; the
// transcript mapper already renders it). multi_edit: every edit's path.
// Other tools — and malformed args — yield nothing, so the guard and the
// anchor both ignore them.
func mutationTargets(toolName string, args json.RawMessage) []string {
	switch toolName {
	case "write":
		var in struct {
			Mode string `json:"mode"`
			Path string `json:"path"`
		}
		if json.Unmarshal(args, &in) != nil {
			return nil
		}
		if mode := strings.ToLower(strings.TrimSpace(in.Mode)); mode != "" && mode != "write" && mode != "edit" && mode != "append" {
			return nil
		}
		p := strings.TrimSpace(in.Path)
		if p == "" {
			return nil
		}
		return []string{p}
	case "edit":
		var in struct {
			Path string `json:"path"`
		}
		if json.Unmarshal(args, &in) != nil {
			return nil
		}
		p := strings.TrimSpace(in.Path)
		if p == "" {
			return nil
		}
		return []string{p}
	case "multi_edit":
		var in struct {
			Edits []struct {
				Path string `json:"path"`
			} `json:"edits"`
		}
		if json.Unmarshal(args, &in) != nil {
			return nil
		}
		var out []string
		for _, ed := range in.Edits {
			if p := strings.TrimSpace(ed.Path); p != "" {
				out = append(out, p)
			}
		}
		return out
	}
	return nil
}
