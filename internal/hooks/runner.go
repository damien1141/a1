package hooks

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"
)

// abandonGrace is how long runOne waits after ctx cancellation for the
// shell goroutine to yield before returning control to the caller and
// letting the goroutine finish on its own.
const abandonGrace = time.Second

// Source returns the current hook configuration keyed by event name.
// The runner calls it on every event, so a file-backed source picks up
// reloads with no extra wiring.
type Source func() map[string][]HookConfig

// Static returns a Source that always yields the same hooks.
func Static(hooks map[string][]HookConfig) Source {
	return func() map[string][]HookConfig { return hooks }
}

// Runner executes hook commands and aggregates their results. One
// Runner serves every event for the application. A nil Runner is valid
// and runs nothing, so callers never have to guard against it.
type Runner struct {
	source     Source
	cwd        string
	projectDir string

	matchersMu sync.Mutex
	matchers   map[string]*regexp.Regexp // nil value: pattern did not compile
}

// NewRunner creates a Runner that reads hook configs from source.
// Matchers are compiled lazily and cached by pattern; one that fails to
// compile is skipped with a warning rather than treated as
// match-everything.
func NewRunner(source Source, cwd, projectDir string) *Runner {
	return &Runner{
		source:     source,
		cwd:        cwd,
		projectDir: projectDir,
		matchers:   make(map[string]*regexp.Regexp),
	}
}

// Run executes every configured hook for the event in parallel and
// returns their aggregated result. Hooks with a matcher only run when
// it matches the event's tool name. Execution failures are logged and
// treated as "no opinion", so the result is always usable.
func (r *Runner) Run(ctx context.Context, ev Event) AggregateResult {
	if r == nil {
		return AggregateResult{}
	}
	matched := r.matchingHooks(ev)
	if len(matched) == 0 {
		return AggregateResult{}
	}

	envVars := BuildEnv(ev, r.cwd, r.projectDir)
	payload := BuildPayload(ev, r.cwd)

	results := make([]HookResult, len(matched))
	var wg sync.WaitGroup
	for i, h := range matched {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i] = r.runOne(ctx, h, envVars, payload)
		}()
	}
	wg.Wait()

	var toolInput string
	if ev.Tool != nil {
		toolInput = ev.Tool.Input
	}
	agg := aggregate(results, toolInput)
	agg.Hooks = make([]HookInfo, len(matched))
	for i, h := range matched {
		agg.Hooks[i] = HookInfo{
			Name:          h.DisplayName(),
			Event:         ev.Name,
			Matcher:       h.Matcher,
			Decision:      results[i].Decision.String(),
			Halt:          results[i].Halt,
			Reason:        results[i].Reason,
			InputRewrite:  results[i].UpdatedInput != "",
			OutputRewrite: results[i].UpdatedOutput != "",
		}
	}
	slog.Info("hooks: event completed",
		"event", ev.Name,
		"tool", ev.toolName(),
		"hooks", agg.HookCount,
		"decision", agg.Decision.String())
	return agg
}

// matchingHooks returns the hooks configured for the event,
// deduplicated by command, keeping only those whose matcher accepts the
// tool name. A matcher on an event without a tool name is ignored.
func (r *Runner) matchingHooks(ev Event) []HookConfig {
	seen := make(map[string]bool)
	var matched []HookConfig
	for _, h := range r.source()[ev.Name] {
		if seen[h.Command] {
			continue
		}
		if h.Matcher != "" && ev.Tool != nil {
			re := r.matcher(h)
			if re == nil || !re.MatchString(ev.Tool.Name) {
				continue
			}
		}
		seen[h.Command] = true
		matched = append(matched, h)
	}
	return matched
}

// matcher returns the compiled regex for the hook's matcher, or nil when
// it does not compile.
func (r *Runner) matcher(h HookConfig) *regexp.Regexp {
	r.matchersMu.Lock()
	defer r.matchersMu.Unlock()
	if re, ok := r.matchers[h.Matcher]; ok {
		return re
	}
	re, err := regexp.Compile(h.Matcher)
	if err != nil {
		slog.Warn("hook matcher failed to compile; skipping hook",
			"matcher", h.Matcher, "command", h.Command, "error", err)
		re = nil
	}
	r.matchers[h.Matcher] = re
	return re
}

// runOne executes a single hook command and returns its result.
//
// Commands run through `sh -c` with the event payload on stdin and the
// A1_* environment markers. A hook that fails to yield after its
// deadline has passed is abandoned after abandonGrace so the caller
// never blocks longer than timeout + abandonGrace. Ownership of the
// stdout/stderr buffers is strictly single-goroutine: before receiving
// from done only the goroutine writes them; on the abandon path the
// goroutine may still be writing and the buffers must not be read.
func (r *Runner) runOne(parentCtx context.Context, hook HookConfig, envVars []string, payload []byte) HookResult {
	timeout := hook.TimeoutDuration()
	ctx, cancel := context.WithTimeout(parentCtx, timeout)
	defer cancel()

	var stdout, stderr bytes.Buffer
	done := make(chan error, 1)
	go func() {
		cmd := exec.CommandContext(ctx, "sh", "-c", hook.Command)
		cmd.Dir = r.cwd
		cmd.Env = envVars
		cmd.Stdin = bytes.NewReader(payload)
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		done <- cmd.Run()
	}()

	var err error
	select {
	case err = <-done:
		// Normal path: goroutine finished, buffers safe to read.
	case <-ctx.Done():
		select {
		case err = <-done:
			// Yielded within the grace period; safe to read.
		case <-time.After(abandonGrace):
			slog.Warn("hook did not yield after cancel; abandoning",
				"command", hook.Command, "timeout", timeout)
			return HookResult{Decision: DecisionNone}
		}
	}

	if ctx.Err() != nil && parentCtx.Err() == nil {
		// Deadline expired: distinguish timeout from parent cancellation.
		slog.Warn("hook timed out", "command", hook.Command, "timeout", timeout)
		return HookResult{Decision: DecisionNone}
	}

	result, hasJSON := parseStdout(stdout.String())

	var exitCode int
	var hasExit bool
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			exitCode, hasExit = exitErr.ExitCode(), true
		}
	}

	if err == nil {
		slog.Debug("hook executed", "command", hook.Command, "decision", result.Decision.String())
		return result
	}

	// Exit 2 blocks the action and 49 halts the turn; stderr is the
	// reason, falling back to any reason the JSON carried. Any other
	// non-zero exit is a non-blocking error, except that — as in Claude
	// Code — a valid JSON object on stdout still counts and the exit
	// code is ignored.
	reason := strings.TrimSpace(stderr.String())
	if reason == "" {
		reason = result.Reason
	}
	if hasExit {
		switch exitCode {
		case 2:
			if reason == "" {
				reason = "blocked by hook"
			}
			return HookResult{Decision: DecisionDeny, Reason: reason}
		case HaltExitCode:
			if reason == "" {
				reason = "turn halted by hook"
			}
			return HookResult{Decision: DecisionDeny, Halt: true, Reason: reason}
		}
	}
	if hasJSON {
		return result
	}
	slog.Warn("hook failed with non-blocking error",
		"command", hook.Command, "exit_code", exitCode,
		"stderr", strings.TrimSpace(stderr.String()), "error", err)
	return HookResult{Decision: DecisionNone}
}
