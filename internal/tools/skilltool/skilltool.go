package skilltool

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/damien1141/a1/internal/llm"
	"github.com/damien1141/a1/internal/llm/skills"
	"github.com/damien1141/a1/internal/session"
	"github.com/damien1141/a1/internal/skillstats"
	"github.com/damien1141/a1/internal/tools/tooldef"
)

// demoteScore and demotePicks are the bandit's demotion thresholds (Bet 07):
// a skill sinks to the bottom of the catalog only when it has been picked
// often enough for the Laplace-smoothed win rate to mean something AND that
// rate has collapsed below 0.35. Fewer picks keeps the catalog order the
// user authored — the bandit earns the right to reorder.
const (
	demoteScore = 0.35
	demotePicks = 5
)

// orderCatalog renders the routed catalog: skills in their on-disk order,
// except demoted skills (per skillstats) sink to the bottom annotated with
// "(recently unhelpful)" so the model can still choose them deliberately.
// db nil (file layout / tests without a vault) keeps the authored order.
func orderCatalog(list []*skills.Skill, db *sql.DB) string {
	if db == nil || len(list) == 0 {
		return skills.ToPromptMarkdown(list)
	}
	stats, err := skillstats.Stats(db)
	if err != nil {
		return skills.ToPromptMarkdown(list) // stats are advisory, never fatal
	}
	bySkill := make(map[string]skillstats.Row, len(stats))
	for _, r := range stats {
		bySkill[r.Skill] = r
	}

	demoted := func(s *skills.Skill) bool {
		r, ok := bySkill[s.Name]
		return ok && r.Picks >= demotePicks && skillScore(r) < demoteScore
	}

	// Partition first, then keep each partition's authored order: a
	// stable demotion instead of a full re-sort the bandit hasn't earned.
	kept := make([]*skills.Skill, 0, len(list))
	var sunk []*skills.Skill
	for _, s := range list {
		if demoted(s) {
			sunk = append(sunk, s)
			continue
		}
		kept = append(kept, s)
	}
	if len(sunk) == 0 {
		return skills.ToPromptMarkdown(kept)
	}

	// Annotate by copying: mutating the loaded skill would leak the
	// annotation into anything else reading the same struct.
	annotated := make([]*skills.Skill, 0, len(sunk))
	for _, s := range sunk {
		c := *s
		c.Name = c.Name + " (recently unhelpful)"
		annotated = append(annotated, &c)
	}
	return skills.ToPromptMarkdown(append(kept, annotated...))
}

// skillScore is the same Laplace formula as skillstats.Score, inlined so
// the catalog path needs no per-skill SQL round-trip once Stats has run.
func skillScore(r skillstats.Row) float64 {
	return float64(r.Wins+1) / float64(r.Picks+2)
}

// vaultDB resolves the durable store the bandit ledger lives in. Nil means
// no vault (file layout): the catalog stays in its authored order.
func vaultDB() *sql.DB {
	if v := session.DefaultVault(); v != nil {
		return v.DB()
	}
	return nil
}

// ListSkillsTool returns the `list_skills` tool definition + handler.
// The tool reads the skill directory, generates the catalog via
// skills.ToPromptMarkdown, and returns it as a tool result. The model
// calls this when it needs to discover available skills and their
// triggers — replacing the old system-prompt catalog injection that
// cost ~3.4K tokens on every request.
//
// Typical usage: the system prompt says "Before any hard task, list
// available skills using the `list_skills` tool." The model calls
// list_skills, sees the catalog (name + triggers per skill), reads
// the relevant SKILL.md files via `read`, then proceeds with the
// skill's operating loop.
//
// The tool is cheap (one directory walk + parse, no network), so the
// model can call it freely. The catalog is NOT persisted in the
// session — each call re-reads from disk so newly installed skills
// appear immediately.
func ListSkillsTool(skillPath string) tooldef.Tool {
	return tooldef.Tool{
		Definition: llm.ToolDefinition{
			Name: "list_skills",
			Description: `List the names of available skills. Cheap local read; call freely.

Returns NAMES ONLY. For what a skill is for, call describe_skill with one or
more names; to load a skill's full instructions, call activate_skill.
Start here when a task looks like it might have a dedicated skill.`,
			Params: &llm.FunctionParameters{
				Type: "object",
				Properties: llm.Object{
					"verbose": llm.Object{
						"type":        "boolean",
						"description": "Include each skill's triggers inline (much larger; prefer describe_skill).",
					},
				},
				Required: []string{},
			},
		},
		DetailFromArgs: func(_ json.RawMessage) string {
			return "list"
		},
		Run: func(ctx context.Context, input json.RawMessage) (tooldef.Result, error) {
			var in struct {
				Verbose tooldef.FlexibleBool `json:"verbose,omitempty"`
			}
			_ = json.Unmarshal(input, &in)

			path := strings.TrimSpace(skillPath)
			if path == "" {
				return tooldef.Result{
					Content: "No skill directory configured.",
					Detail:  "list",
					Summary: "0 skills",
				}, nil
			}
			list, err := skills.LoadSkills(path)
			if err != nil {
				return tooldef.Result{}, fmt.Errorf("list_skills: %w", err)
			}
			if len(list) == 0 {
				return tooldef.Result{
					Content: "No skills found in " + path + ".",
					Detail:  "list",
					Summary: "0 skills",
				}, nil
			}
			if in.Verbose.Value() {
				// The pre-split behaviour, kept reachable: some models
				// plan better with the whole routed menu in front of
				// them. Never the default.
				catalog := orderCatalog(list, vaultDB())
				return tooldef.Result{
					Content: catalog,
					Detail:  "list",
					Summary: fmt.Sprintf("%d skills", len(list)),
					Output:  catalog,
				}, nil
			}
			// NAMES ONLY. The full catalog (name + triggers + routing)
			// measured ~2,462 tokens for this repo's 42 skills — 40% of
			// what every tool schema in the product costs — spent to
			// answer "which of these might be relevant". A name list is
			// ~162 tokens; describe_skill answers the rest on demand.
			names := make([]string, 0, len(list))
			for _, sk := range list {
				names = append(names, sk.Name)
			}
			sort.Strings(names)
			content := fmt.Sprintf("%d skills:\n\n", len(names)) +
				strings.Join(names, "\n") +
				"\n\ndescribe_skill(names: [...]) for what one does; " +
				"activate_skill(name) to load it."
			return tooldef.Result{
				Content: content,
				Detail:  "list",
				Summary: fmt.Sprintf("%d skills", len(names)),
				Output:  content,
			}, nil
		},
	}
}

// skillByName loads the skill directory and resolves one name, case-insensitively.
// A miss lists near matches so a wrong guess costs one more call, not a dead end.
func skillByName(skillPath, name string) (*skills.Skill, []*skills.Skill, error) {
	path := strings.TrimSpace(skillPath)
	if path == "" {
		return nil, nil, errNoSkillDir
	}
	list, err := skills.LoadSkills(path)
	if err != nil {
		return nil, nil, err
	}
	want := strings.ToLower(strings.TrimSpace(name))
	if want == "" {
		return nil, list, fmt.Errorf("skill name is required")
	}
	for _, s := range list {
		if strings.ToLower(s.Name) == want {
			return s, list, nil
		}
	}
	var near []string
	for _, s := range list {
		n := strings.ToLower(s.Name)
		if strings.Contains(n, want) || strings.Contains(want, n) {
			near = append(near, s.Name)
		}
	}
	if len(near) > 0 {
		sort.Strings(near)
		return nil, list, fmt.Errorf("no skill named %q; did you mean: %s", name, strings.Join(near, ", "))
	}
	return nil, list, fmt.Errorf("no skill named %q (call list_skills for the available names)", name)
}

var errNoSkillDir = fmt.Errorf("no skill directory configured")

// DescribeSkillTool returns what skills are FOR, without loading their bodies.
//
// Takes an uncapped list of names: a model weighing several candidates should
// spend one round trip, not one per candidate. The result stays small because
// each entry is triggers + a trimmed description, never the SKILL.md body.
func DescribeSkillTool(skillPath string) tooldef.Tool {
	return tooldef.Tool{
		Definition: llm.ToolDefinition{
			Name: "describe_skill",
			Description: `Show what one or more skills are for: their trigger keywords and a short
description. Does NOT load the skill's instructions — use activate_skill for
that. Pass several names at once to compare candidates in one call.`,
			Params: &llm.FunctionParameters{
				Type: "object",
				Properties: llm.Object{
					"names": llm.Object{
						"type":        "array",
						"description": "Skill names to describe. Example: [\"go-pro\", \"testing-master\"]",
						"items":       llm.Object{"type": "string"},
					},
				},
				Required: []string{"names"},
			},
		},
		DetailFromArgs: func(input json.RawMessage) string {
			var in struct {
				Names []string `json:"names"`
			}
			_ = json.Unmarshal(input, &in)
			if len(in.Names) == 1 {
				return in.Names[0]
			}
			return fmt.Sprintf("%d skills", len(in.Names))
		},
		Run: func(ctx context.Context, input json.RawMessage) (tooldef.Result, error) {
			var in struct {
				Names []string `json:"names"`
			}
			if err := json.Unmarshal(input, &in); err != nil {
				return tooldef.Result{}, fmt.Errorf("describe_skill: %w", err)
			}
			if len(in.Names) == 0 {
				return tooldef.Result{}, fmt.Errorf("names is required: pass at least one skill name")
			}
			if strings.TrimSpace(skillPath) == "" {
				return tooldef.Result{Content: "No skill directory configured.", Detail: "describe"}, nil
			}
			var sb strings.Builder
			found := 0
			for _, name := range in.Names {
				s, _, err := skillByName(skillPath, name)
				if err != nil {
					// One bad name must not lose the good ones.
					sb.WriteString("! ")
					sb.WriteString(err.Error())
					sb.WriteString("\n")
					continue
				}
				found++
				sb.WriteString("## ")
				sb.WriteString(s.Name)
				sb.WriteString("\n")
				if len(s.Triggers) > 0 {
					sb.WriteString("triggers: ")
					sb.WriteString(strings.Join(s.Triggers, ", "))
					sb.WriteString("\n")
				}
				if d := strings.TrimSpace(s.Description); d != "" {
					sb.WriteString(d)
					sb.WriteString("\n")
				}
				sb.WriteString("\n")
			}
			content := strings.TrimRight(sb.String(), "\n")
			if found == 0 {
				content = "None of the requested skills were found.\n" + content
			} else {
				content += "\n\nactivate_skill(name) to load a skill's full instructions."
			}
			return tooldef.Result{
				Content: content,
				Detail:  "describe",
				Summary: fmt.Sprintf("%d skills", found),
				Output:  content,
			}, nil
		},
	}
}

// ActivateSkillTool loads a skill's full SKILL.md body.
//
// Replaces "read the path you saw in the catalog": no path reconstruction, and it
// records the pick for skillstats — the catalog bandit keys off picks, so a new
// activation path that never recorded would silently starve the demotion logic.
func ActivateSkillTool(skillPath string) tooldef.Tool {
	return tooldef.Tool{
		Definition: llm.ToolDefinition{
			Name: "activate_skill",
			Description: `Load a skill's full instructions (its SKILL.md): operating loops, checklists,
and rules that override your defaults. Call this once you have decided a skill
applies — describe_skill tells you whether it does.`,
			Params: &llm.FunctionParameters{
				Type: "object",
				Properties: llm.Object{
					"name": llm.Object{
						"type":        "string",
						"description": "Skill name, as returned by list_skills.",
					},
				},
				Required: []string{"name"},
			},
		},
		DetailFromArgs: func(input json.RawMessage) string {
			var in struct {
				Name string `json:"name"`
			}
			_ = json.Unmarshal(input, &in)
			return strings.TrimSpace(in.Name)
		},
		Run: func(ctx context.Context, input json.RawMessage) (tooldef.Result, error) {
			var in struct {
				Name string `json:"name"`
			}
			if err := json.Unmarshal(input, &in); err != nil {
				return tooldef.Result{}, fmt.Errorf("activate_skill: %w", err)
			}
			if strings.TrimSpace(skillPath) == "" {
				return tooldef.Result{Content: "No skill directory configured.", Detail: strings.TrimSpace(in.Name)}, nil
			}
			s, _, err := skillByName(skillPath, in.Name)
			if err != nil {
				return tooldef.Result{}, fmt.Errorf("activate_skill: %w", err)
			}
			// Record the pick exactly as a `read` of the SKILL.md would.
			// Best-effort: a stats failure must never stop a skill loading.
			if db := vaultDB(); db != nil {
				if pick, ok := skillstats.PickFromReadPath(s.SkillFilePath); ok {
					_ = skillstats.RecordPick(db, pick)
				}
			}
			body := strings.TrimSpace(s.Body)
			if body == "" {
				body = fmt.Sprintf("Skill %q has no body text — only its metadata (triggers: %s).",
					s.Name, strings.Join(s.Triggers, ", "))
			}
			content := "## " + s.Name + "\n\n" + body
			return tooldef.Result{
				Content: content,
				Detail:  s.Name,
				Summary: s.Name,
				Output:  content,
			}, nil
		},
	}
}
