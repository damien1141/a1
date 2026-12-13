package compaction

// The offloaded-region companion to compaction: when a compaction drops a
// region of the conversation from the model's context, the FULL text of that
// region is rendered to a markdown file next to the session files, and the
// summary carries a pointer to it. Crush's discipline (checkpoint.go's
// transcript_path): "when you need an exact quote, read that file instead of
// guessing." Without it, a compaction is a fait accompli — the model only
// ever has the summary's version of what was said.
//
// Fail-open: a write error leaves the compaction intact, minus the pointer.
// The offload is a convenience, never a gate.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/damien1141/a1/internal/debuglog"
	"github.com/damien1141/a1/internal/llm"
)

// applyRegionOffload writes the region this compaction drops from context to
// <OffloadDir>/compacted-<timestamp>.md and appends a pointer to the summary.
// Returns the summary unchanged when offloading is off (no dir), the region
// is empty, or the write fails.
func applyRegionOffload(preparation CompactionPreparation, summary string) string {
	if preparation.OffloadDir == "" {
		return summary
	}
	messages := preparation.MessagesToSummarize
	if len(preparation.TurnPrefixMessages) > 0 {
		messages = append(messages, preparation.TurnPrefixMessages...)
	}
	if len(messages) == 0 {
		return summary
	}
	path := filepath.Join(preparation.OffloadDir,
		"compacted-"+time.Now().Format("2006-01-02T15-04-05.000000")+".md")
	if err := os.WriteFile(path, []byte(renderOffloadedRegion(messages)), 0o644); err != nil {
		debuglog.Logf("compaction: offload write failed (%v) — continuing without pointer", err)
		return summary
	}
	return summary + fmt.Sprintf(
		"\n\n[Offloaded history: the full text of the %d messages compacted just now is preserved at %s. "+
			"If you need an exact quote or detail from before this compaction, read that file instead of guessing.]",
		len(messages), path)
}

// renderOffloadedRegion renders the dropped messages as searchable markdown:
// role headers, reasoning, tool calls (name + arguments), and tool results
// keyed by call id. Runtime riders are never in the region (PrepareCompact
// strips them), so this renders exactly what the summarizer saw.
func renderOffloadedRegion(messages []llm.Message) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Compacted history\n\n"+
		"Full text of the conversation region dropped from context by compaction, "+
		"offloaded so exact quotes stay reachable. Rendered at %s.\n",
		time.Now().Format(time.RFC3339))
	for _, m := range messages {
		switch m.Role {
		case llm.RoleUser:
			fmt.Fprintf(&b, "\n## User\n\n%s\n", m.Content)
		case llm.RoleAssistant:
			fmt.Fprintf(&b, "\n## Assistant\n\n%s\n", m.Content)
			if strings.TrimSpace(m.ReasoningContent) != "" {
				fmt.Fprintf(&b, "\n### Reasoning\n\n%s\n", m.ReasoningContent)
			}
			for _, tc := range m.ToolCalls {
				fmt.Fprintf(&b, "\n### Tool call: %s\n\n```\n%s\n```\n",
					tc.Function.Name, tc.Function.Arguments)
			}
		case llm.RoleTool:
			fmt.Fprintf(&b, "\n### Tool result [%s]\n\n%s\n", m.ToolCallID, m.Content)
		}
	}
	return b.String()
}
