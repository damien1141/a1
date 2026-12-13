package eval

import (
	"fmt"
	"regexp"
	"strings"
)

// Skill-adherence scoring (Turnstone #4, scorer): deterministic
// tool-log matching — no judge, no LLM, pure function of (expected
// actions, actual tool log). This answers "did the model FOLLOW the
// skill?" against a1's skill set; the companion Mirror scorer
// (score.go) answers "is the harness healthy?".
//
// Ported faithfully from turnstone/eval/core.py (_match_action L1017,
// score_run L1047): match modes exact / ordered_subset / subset /
// contains_any; args_pattern is a regex per argument key with
// re.search semantics; unparseable actual args (_raw fallback) can only
// match on tool name.
//
// The two-arm lift (N runs WITH the skill vs N WITHOUT; lift =
// treatment_rate − control_rate) is the arms+injection follow-up (M);
// Rate and Lift below carry the formula so the scorer surface is
// complete.

// MatchMode selects how expected actions are matched against the log.
type MatchMode string

const (
	// MatchExact: positional — tool log and expected actions align
	// index by index, and the lengths must agree.
	MatchExact MatchMode = "exact"
	// MatchOrderedSubset: expected actions appear as an ordered
	// subsequence of the log (extra calls allowed between matches).
	MatchOrderedSubset MatchMode = "ordered_subset"
	// MatchSubset: every expected action appears somewhere in the log,
	// order-free, one-to-one (each log call matches at most one).
	MatchSubset MatchMode = "subset"
	// MatchContainsAny: at least one expected action matches.
	MatchContainsAny MatchMode = "contains_any"
)

// ToolCall is one actual tool execution from a run's log.
type ToolCall struct {
	Tool string         `json:"tool"`
	Args map[string]any `json:"args,omitempty"`
	// Raw is the unparseable-args fallback: when set (and Args is
	// empty), only tool-name matching is possible.
	Raw string `json:"_raw,omitempty"`
}

// ExpectedAction is one action the case expects the run to take.
type ExpectedAction struct {
	Tool string `json:"tool"`
	// Args is partial-key exact matching: each listed key must be
	// present and string-equal in the actual args. Keys not listed are
	// unconstrained.
	Args map[string]any `json:"args,omitempty"`
	// ArgsPattern is a regex per argument key (re.search semantics);
	// a missing actual key matches against the empty string.
	ArgsPattern map[string]string `json:"args_pattern,omitempty"`
}

// RunScore is the outcome of scoring one run.
type RunScore struct {
	Pass       bool     `json:"pass"`
	Score      float64  `json:"score"`
	Matched    []int    `json:"matched"`
	Unmatched  []int    `json:"unmatched"`
	ExtraTools []string `json:"extra_tools"`
	Detail     string   `json:"detail"`
	// Forbidden lists the log indices that matched a forbidden action
	// (any entry forces Score to 0).
	Forbidden []int `json:"forbidden,omitempty"`
	// PromptVariant records which phrasing produced this score.
	PromptVariant string `json:"prompt_variant,omitempty"`
	// Notes carries human-readable scoring notes (forbidden tools,
	// missing content patterns).
	Notes []string `json:"notes,omitempty"`
}

// SkillAdherenceCase is one eval case: a skill, a user prompt, and the
// tool actions a compliant run must take. The arms harness runs the case
// N times with the skill injected (treatment) and N without (control).
//
// Case-level extras (Turnstone #12 hygiene):
//
//   - ForbiddenActions: action specs the model must NEVER take — any
//     match fails the run with score 0, whatever else it did.
//   - ExpectedContent: case-insensitive regexes the final answer must
//     match (for cases whose answer depends on input-only information);
//     the score scales by the fraction found.
//   - PromptVariants: alternative phrasings of the task; the harness
//     cycles variants across runs (robustness sampling) and records
//     which variant produced each score.
type SkillAdherenceCase struct {
	ID               string           `json:"id"`
	Skill            CaseSkill        `json:"skill"`
	UserPrompt       string           `json:"user_prompt"`
	ExpectedActions  []ExpectedAction `json:"expected_actions"`
	ForbiddenActions []ExpectedAction `json:"forbidden_actions,omitempty"`
	ExpectedContent  []string         `json:"expected_content,omitempty"`
	PromptVariants   []string         `json:"prompt_variants,omitempty"`
	MatchMode        MatchMode        `json:"match_mode"`
	MaxTurns         int              `json:"max_turns,omitempty"`
}

// PromptVariant returns the prompt for run i: the first variant, or the
// base prompt when none are declared.
func (c SkillAdherenceCase) PromptVariant(i int) string {
	if len(c.PromptVariants) == 0 {
		return c.UserPrompt
	}
	return c.PromptVariants[i%len(c.PromptVariants)]
}

// ValidateCase checks a case's scoring fields before any run: a bad spec
// stops the sweep at startup instead of scoring every run as an error
// (Turnstone's validate_case, a1-shaped). Invalid regexes, empty
// forbidden tools, and empty variants are refused.
func ValidateCase(c SkillAdherenceCase) error {
	if c.ID == "" {
		return fmt.Errorf("case missing id")
	}
	if c.UserPrompt == "" && len(c.PromptVariants) == 0 {
		return fmt.Errorf("case %q: missing user_prompt and prompt_variants", c.ID)
	}
	checkSpecs := func(label string, specs []ExpectedAction) error {
		for _, spec := range specs {
			if spec.Tool == "" {
				return fmt.Errorf("case %q: %s entry missing tool", c.ID, label)
			}
			for key, pattern := range spec.ArgsPattern {
				if _, err := regexp.Compile(pattern); err != nil {
					return fmt.Errorf("case %q: %s args_pattern[%q] invalid: %w", c.ID, label, key, err)
				}
			}
		}
		return nil
	}
	if err := checkSpecs("expected_actions", c.ExpectedActions); err != nil {
		return err
	}
	if err := checkSpecs("forbidden_actions", c.ForbiddenActions); err != nil {
		return err
	}
	for _, pattern := range c.ExpectedContent {
		if _, err := regexp.Compile(pattern); err != nil {
			return fmt.Errorf("case %q: expected_content pattern %q invalid: %w", c.ID, pattern, err)
		}
	}
	for i, v := range c.PromptVariants {
		if v == "" {
			return fmt.Errorf("case %q: prompt_variants[%d] is empty", c.ID, i)
		}
	}
	return nil
}

// CaseSkill carries the skill inline, as Turnstone's case files do.
type CaseSkill struct {
	Name    string `json:"name"`
	Content string `json:"content"`
}

// MatchAction reports whether one actual tool call satisfies one
// expected action spec.
func MatchAction(actual ToolCall, expected ExpectedAction) bool {
	if actual.Tool != expected.Tool {
		return false
	}
	// Unparseable args: name-only matching, and only when the case
	// makes no arg demands.
	if actual.Raw != "" && len(actual.Args) == 0 {
		return len(expected.Args) == 0 && len(expected.ArgsPattern) == 0
	}
	// Exact args: partial key matching, stringified comparison.
	for key, want := range expected.Args {
		got, ok := actual.Args[key]
		if !ok {
			return false
		}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			return false
		}
	}
	// Regex args_pattern: re.search semantics; missing key → "".
	for key, pattern := range expected.ArgsPattern {
		got, ok := actual.Args[key]
		val := ""
		if ok {
			val = fmt.Sprint(got)
		}
		matched, err := regexp.MatchString(pattern, val)
		if err != nil || !matched {
			return false
		}
	}
	return true
}

// ScoreRun scores one run's tool log against the expected actions.
// An empty expectation set passes at 1.0 ("no expected actions
// defined"), mirroring Turnstone.
func ScoreRun(toolLog []ToolCall, expected []ExpectedAction, mode MatchMode) RunScore {
	if len(expected) == 0 {
		return RunScore{
			Pass: true, Score: 1.0,
			Detail: "No expected actions defined",
		}
	}
	n := len(expected)
	switch mode {
	case MatchExact:
		matched := []int{}
		for i := range toolLog {
			if i >= n {
				break
			}
			if MatchAction(toolLog[i], expected[i]) {
				matched = append(matched, i)
			}
		}
		lengthOK := len(toolLog) == n
		unmatched := missingIndices(n, matched)
		detail := fmt.Sprintf("Exact: %d/%d matched", len(matched), n)
		if !lengthOK {
			detail += fmt.Sprintf(" (length %d vs %d)", len(toolLog), n)
		}
		return RunScore{
			Pass:       lengthOK && len(matched) == n,
			Score:      float64(len(matched)) / float64(n),
			Matched:    matched,
			Unmatched:  unmatched,
			ExtraTools: toolNames(toolLog[n:]),
			Detail:     detail,
		}

	case MatchOrderedSubset:
		matched := []int{}
		searchFrom := 0
		for ei, exp := range expected {
			for ai := searchFrom; ai < len(toolLog); ai++ {
				if MatchAction(toolLog[ai], exp) {
					matched = append(matched, ei)
					searchFrom = ai + 1
					break
				}
			}
		}
		return RunScore{
			Pass:      len(matched) == n,
			Score:     float64(len(matched)) / float64(n),
			Matched:   matched,
			Unmatched: missingIndices(n, matched),
			Detail:    fmt.Sprintf("Ordered subset: %d/%d", len(matched), n),
		}

	case MatchSubset:
		// One-to-one: each log call may satisfy at most one expected
		// action (the `used` set in Turnstone's scorer).
		matched := []int{}
		used := map[int]bool{}
		for ei, exp := range expected {
			for ai, actual := range toolLog {
				if used[ai] {
					continue
				}
				if MatchAction(actual, exp) {
					matched = append(matched, ei)
					used[ai] = true
					break
				}
			}
		}
		return RunScore{
			Pass:      len(matched) == n,
			Score:     float64(len(matched)) / float64(n),
			Matched:   matched,
			Unmatched: missingIndices(n, matched),
			Detail:    fmt.Sprintf("Subset: %d/%d", len(matched), n),
		}

	case MatchContainsAny:
		for ei, exp := range expected {
			for _, actual := range toolLog {
				if MatchAction(actual, exp) {
					return RunScore{
						Pass: true, Score: 1.0,
						Matched: []int{ei},
						Detail:  "Contains at least one match",
					}
				}
			}
		}
		return RunScore{
			Pass:   false,
			Detail: "Contains no expected action",
		}

	default:
		return RunScore{Detail: fmt.Sprintf("unknown match mode %q", mode)}
	}
}

// RunResult is one run's observable outcome: its tool log plus the
// final answer content (for expected_content checks).
type RunResult struct {
	Log          []ToolCall
	FinalContent string
}

// ScoreCaseRun scores one run against a case: the tool-log score, then
// the case-level extras — forbidden actions force the score to 0, and
// expected_content scales it by the fraction of patterns found in the
// final answer (Turnstone's score_case_run, a1-shaped).
func ScoreCaseRun(result RunResult, c SkillAdherenceCase) RunScore {
	out := ScoreRun(result.Log, c.ExpectedActions, c.MatchMode)
	if len(c.ForbiddenActions) == 0 && len(c.ExpectedContent) == 0 {
		return out
	}
	if len(c.ForbiddenActions) > 0 {
		for i, tc := range result.Log {
			for _, spec := range c.ForbiddenActions {
				if MatchAction(tc, spec) {
					out.Forbidden = append(out.Forbidden, i)
					break
				}
			}
		}
		if len(out.Forbidden) > 0 {
			out.Score = 0
			out.Notes = append(out.Notes,
				fmt.Sprintf("forbidden: %s", strings.Join(toolNames(indices(result.Log, out.Forbidden)), ", ")))
		}
	}
	if len(c.ExpectedContent) > 0 {
		found := 0
		var missing []string
		for _, pattern := range c.ExpectedContent {
			re, err := regexp.Compile(pattern)
			if err != nil {
				// Validation caught bad patterns upstream; defensively
				// treat an invalid pattern as missing.
				missing = append(missing, pattern)
				continue
			}
			if re.MatchString(strings.ToLower(result.FinalContent)) ||
				re.MatchString(result.FinalContent) {
				found++
			} else {
				missing = append(missing, pattern)
			}
		}
		fraction := float64(found) / float64(len(c.ExpectedContent))
		out.Score *= fraction
		if len(missing) > 0 {
			out.Notes = append(out.Notes,
				fmt.Sprintf("expected_content missing: %s", strings.Join(missing, ", ")))
		}
	}
	out.Pass = out.Score >= 1.0 && len(out.Forbidden) == 0
	out.Detail += fmt.Sprintf(" (score %.2f)", out.Score)
	return out
}

func indices(log []ToolCall, idxs []int) []ToolCall {
	out := make([]ToolCall, 0, len(idxs))
	for _, i := range idxs {
		if i >= 0 && i < len(log) {
			out = append(out, log[i])
		}
	}
	return out
}

// Rate is the pass rate of a set of run scores.
func Rate(scores []RunScore) float64 {
	if len(scores) == 0 {
		return 0
	}
	passed := 0
	for _, s := range scores {
		if s.Pass {
			passed++
		}
	}
	return float64(passed) / float64(len(scores))
}

// Lift is the two-arm lift: treatment pass rate minus control pass rate.
func Lift(treatment, control []RunScore) float64 {
	return Rate(treatment) - Rate(control)
}

func missingIndices(n int, matched []int) []int {
	in := map[int]bool{}
	for _, m := range matched {
		in[m] = true
	}
	out := []int{}
	for i := 0; i < n; i++ {
		if !in[i] {
			out = append(out, i)
		}
	}
	return out
}

func toolNames(calls []ToolCall) []string {
	out := make([]string, 0, len(calls))
	for _, c := range calls {
		out = append(out, c.Tool)
	}
	return out
}
