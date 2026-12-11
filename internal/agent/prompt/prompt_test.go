package prompt

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildAgentsEnabledToggle(t *testing.T) {
	with := Build("", true, 4, nil)
	without := Build("", false, 0, nil)

	require.Contains(t, with, "agent_spawn")
	require.Contains(t, with, "Sub-agents:")
	require.Contains(t, with, "At most 4 sub-agents run concurrently")
	require.NotContains(t, without, "agent_spawn")
	require.NotContains(t, without, "sub-agents run concurrently")
	require.Contains(t, without, "`search` / `read` yourself")
}

// The overthink block is flash-model steering, and it is load-bearing on
// every surface at once: parent, sub-agents, and the learning fork all run
// engines built from this same template, so the intro is the one place the
// bias reaches all of them. The aphorism licenses speed, not sloppiness —
// iteration must carry verification — and the trivial-work escape hatch
// must stay concrete, because a literal model reads a bare "trivial" and
// escalates everything to hard.
func TestBuildIncludesOverthinkBlock(t *testing.T) {
	got := Build("", false, 0, nil)
	assert.Contains(t, got, "Don't overthink it")
	assert.Contains(t, got,
		"Execution and iteration based on reason always beat trying to get it perfect on the first try")
	assert.Contains(t, got, "verified passes",
		"the block must tie iteration to verification, not just action")
	assert.Contains(t, got, "a focused edit, a small fix, a one-file change",
		"the trivial/hard split needs concrete examples on the trivial side")
	assert.Contains(t, got, "Treat it as trivial and let the first result re-scope you",
		"the tie goes to trivial — the failure mode is escalation, not underthinking")
}

// The Tools section must name only tools that exist: the old wording sent
// the model to `grep`/`ls`/`find`/`judge` as if they were registered tool
// names, and a literal model burned a round on "tool 'grep' not found".
// They are modes of search/read/code, and the prompt must say so.
func TestBuildToolsSectionNamesRealToolsOnly(t *testing.T) {
	got := Build("", false, 0, nil)
	assert.Contains(t, got, "`read` mode=ls")
	assert.Contains(t, got, "`code` mode=judge")
	assert.Contains(t, got, "`git` (not bash) for git work")
	assert.NotContains(t, got, "→ `grep`")
	assert.NotContains(t, got, "→ `ls`")
	assert.NotContains(t, got, "→ `find`")
	assert.NotContains(t, got, "→ `judge`")
}

func TestBuildEditMatchesOldStrNewStr(t *testing.T) {
	got := Build("", false, 0, nil)
	// The hash-anchor system is gone: the prompt must not tell the model to
	// compute or copy a hash, and must name the fields edit actually matches on.
	require.NotContains(t, got, "4 hex chars after `#`")
	require.NotContains(t, got, "`edit.hash`")
	require.NotContains(t, got, "@file path#TAG")
	require.Contains(t, got, "`old_str` / `new_str`")
	require.NotContains(t, got, "Known path or exact symbol")
	require.NotContains(t, got, "creates a new file only")
	require.NotContains(t, got, "fails if it already exists")
	require.Contains(t, got, "`write` creates or overwrites")
	require.Contains(t, got, "Prefer cwd-relative paths")
}

// The task row is driven entirely by prompt compliance — there is no tool
// holding the state — so the instructions that keep TODO.md honest are
// load-bearing and need a guard.
func TestBuildIncludesTaskInstructions(t *testing.T) {
	got := Build("", false, 0, nil)
	assert.Contains(t, got, "# Tasks")
	assert.Contains(t, got, "TODO.md")
	assert.Contains(t, got, "- [~]", "the in-progress marker the renderer keys on")
	assert.Contains(t, got, "must not go stale")
	assert.Contains(t, got, "3 or more steps", "small work is explicitly out of scope")
}

// The prompt rules are the mechanism for both features — there is no tool state
// behind either — so each needs a guard.
func TestBuildIncludesQuestionInstructions(t *testing.T) {
	got := Build("", false, 0, nil)
	assert.Contains(t, got, "# Questions")
	assert.Contains(t, got, "ask_user")
	assert.Contains(t, got, "(Recommended)", "steering by rank is the documented pattern")
	assert.Contains(t, got, "confirmation", "the 'not a confirm dialog' rule is the one that decays")
	assert.Contains(t, got, "2 to 4 options")
}

func TestBuildMCPCatalog(t *testing.T) {
	none := Build("", false, 0, nil)
	require.NotContains(t, none, "# MCP")
	require.NotContains(t, none, "External docs/URLs")
	got := Build("", false, 0, []string{"browsermcp", "github"})
	require.Contains(t, got, "# MCP")
	require.Contains(t, got, "- browsermcp")
	require.Contains(t, got, "- github")
	require.Contains(t, got, "mcp_list")
	require.Contains(t, got, "mcp_inspect")
	require.Contains(t, got, "mcp_call")
	require.Contains(t, got, "docs/URLs")
	require.NotContains(t, got, `"properties"`)
	require.NotContains(t, got, "inputSchema")
}

// The thinking-discipline block is the channeling half of the anti-overthink
// steering: the gates say WHAT to think about, this says how much thinking is
// enough and what visible text is allowed to say. Without caps the 5-Gate
// Loop legitimizes unlimited deliberation — the structural message would
// stay "thinking is the job" even after the aphorism says otherwise.
func TestBuildIncludesThinkingDiscipline(t *testing.T) {
	got := Build("", false, 0, nil)
	assert.Contains(t, got, "Thinking is a tool for deciding the next action")
	assert.Contains(t, got, "the next thing you do is call the tool",
		"thinking must terminate in action, not more thinking")
	assert.Contains(t, got, "a few sentences and ends in a decision",
		"per-gate cap: the gates are a checklist, not an essay")
	assert.Contains(t, got, "deliberation growing while action isn't",
		"ratio-based escalation signal, compatible with the gates")
	assert.Contains(t, got, "Decide once",
		"no re-litigating settled decisions")
	assert.Contains(t, got, "No narration mid-turn",
		"scoped to mid-turn: the G1 frame line is the one allowed pre-action text")
}
