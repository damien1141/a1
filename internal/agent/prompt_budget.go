package agent

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"

	"github.com/damien1141/a1/internal/contextbreakdown"
	"github.com/damien1141/a1/internal/debuglog"
	"github.com/damien1141/a1/internal/llm"
)

// Request-budget reporting.
//
// Every token the harness spends before the model says anything is fixed cost:
// the system prompt, the tool schemas, and the conversation carried forward.
// That floor is invisible until it becomes a problem — a small model starts
// compacting on its first real turn and nothing explains why.
//
// A1_DEBUG_PROMPT=1 dumps one line per assembled request with the split, so the
// cost of a change is measurable instead of argued about. It is deliberately
// separate from A1_DEBUG (which is chatty and on during development): this is a
// focused instrument you turn on to answer "what does a request cost".

// debugPromptEnabled reports whether the request-budget report is on. Read per
// call rather than cached so a long-lived process can be probed without a
// restart.
func debugPromptEnabled() bool {
	if v := strings.TrimSpace(os.Getenv("A1_DEBUG_PROMPT")); v != "" {
		return v == "1" || strings.EqualFold(v, "true")
	}
	return false
}

// toolSchemaSizes returns each registered tool's serialized schema size, largest
// first. The per-tool split is the actionable half: "tools cost 6,000 tokens" is
// a fact, "`script` costs 2,940 bytes" is a decision.
func (engine *Engine) toolSchemaSizes() []toolSchemaSize {
	if engine == nil || engine.executor == nil {
		return nil
	}
	out := make([]toolSchemaSize, 0, len(engine.executor.registry))
	for _, t := range engine.executor.registry {
		out = append(out, toolSchemaSize{
			Name:  t.Definition.Name,
			Bytes: toolDefinitionBytes(t.Definition),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Bytes > out[j].Bytes })
	return out
}

type toolSchemaSize struct {
	Name  string
	Bytes int
}

// toolDefinitionBytes is the serialized size of one tool definition as the model
// receives it.
func toolDefinitionBytes(d llm.ToolDefinition) int {
	n := len(d.Name) + len(d.Description)
	if d.Params == nil {
		return n
	}
	n += len(d.Params.Type)
	for k, v := range d.Params.Properties {
		n += len(k) + toolsSchemaValueBytes(v)
	}
	for _, r := range d.Params.Required {
		n += len(r)
	}
	return n
}

// reportRequestBudget writes the request-budget line for one assembled request.
//
// Called from the loop right before the model call, so it measures what is
// actually sent rather than what the harness believes it built. Disabled by
// default and zero-cost when off.
func (engine *Engine) reportRequestBudget(messages []llm.Message) {
	if !debugPromptEnabled() || engine == nil {
		return
	}

	sysPrompt := engine.systemPrompt()
	toolBytes, toolCount := engine.ToolSchemaBytes()
	historyBytes := 0
	for _, m := range messages {
		historyBytes += len(m.Content) + len(m.ReasoningContent)
		for _, tc := range m.ToolCalls {
			historyBytes += len(tc.Function.Name) + len(tc.Function.Arguments)
		}
	}

	tok := func(b int) int { return (b + contextbreakdown.BytesPerToken - 1) / contextbreakdown.BytesPerToken }
	sysTok, toolTok, histTok := tok(len(sysPrompt)), tok(toolBytes), tok(historyBytes)
	total := sysTok + toolTok + histTok

	window := engine.ContextWindow()
	pct := ""
	if window > 0 {
		pct = fmt.Sprintf(" | %.1f%% of %s window", float64(total)*100/float64(window), humanTokens(window))
	}

	debuglog.Logf("prompt-budget: total=%s (system=%s tools=%s history=%s) | %d tool schemas, %d messages%s",
		humanTokens(total), humanTokens(sysTok), humanTokens(toolTok), humanTokens(histTok),
		toolCount, len(messages), pct)

	// The per-tool split, once per process — it changes only when the tool set
	// does, and repeating it every request would bury the one line that moves.
	if reportPromptBreakdownOnce() {
		for _, t := range engine.toolSchemaSizes() {
			debuglog.Logf("prompt-budget:   tool %-24s %5d bytes (~%d tok)", t.Name, t.Bytes, tok(t.Bytes))
		}
	}
}

// breakdownOnce guards the per-tool dump: it is printed for the first request
// only, so a log stays readable while still telling you the schema split.
var breakdownOnce sync.Once

// reportPromptBreakdownOnce reports true exactly once per process.
func reportPromptBreakdownOnce() bool {
	first := false
	breakdownOnce.Do(func() { first = true })
	return first
}

// humanTokens renders a token count compactly.
func humanTokens(n int) string {
	switch {
	case n >= 1000000:
		return fmt.Sprintf("%.1fM", float64(n)/1000000)
	case n >= 1000:
		return fmt.Sprintf("%.1fk", float64(n)/1000)
	default:
		return fmt.Sprintf("%d", n)
	}
}
