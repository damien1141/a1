package agent

import (
	"context"
	"encoding/json"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/damien1141/a1/internal/extension"
	"github.com/damien1141/a1/internal/llm"
	"github.com/damien1141/a1/internal/permission"
	"github.com/damien1141/a1/internal/session"
	"github.com/damien1141/a1/internal/testutil"
	"github.com/damien1141/a1/internal/tools"
)

func loadExt(t *testing.T, mainGo string) *extension.Runner {
	t.Helper()
	root := testutil.ExecDir(t)
	extDir := filepath.Join(root, "test")
	require.NoError(t, extension.Materialize(t.Context(), extDir, "test", "0.0.1", mainGo))
	r, warns, err := extension.Load(root, "")
	require.NoError(t, err)
	require.Empty(t, warns, "unexpected warnings: %v", warns)
	t.Cleanup(r.Close)
	return r
}

type fixedGate struct {
	dec    permission.Decision
	reason string
}

func (g fixedGate) Check(context.Context, permission.Request) (permission.Decision, string) {
	return g.dec, g.reason
}

func (g fixedGate) Admit(context.Context, permission.Request) (permission.Decision, string) {
	return permission.Allow, ""
}

func TestExecutorDenyDoesNotRunHandler(t *testing.T) {
	var ran atomic.Int32
	reg := tools.Registry{
		"bash": {
			Definition: llm.ToolDefinition{Name: "bash"},
			Run: func(context.Context, json.RawMessage) (tools.Result, error) {
				ran.Add(1)
				return tools.Result{Content: "ok"}, nil
			},
		},
	}
	ex := NewExecutor(reg, fixedGate{dec: permission.Deny, reason: "denied by test"}, nil, nil, nil)
	var statuses []session.ToolStatus
	msgs, _, _ := ex.Run(t.Context(), []llm.ToolCall{{
		ID:       "c1",
		Function: llm.Function{Name: "bash", Arguments: `{"command":"echo hi"}`},
	}}, func(td session.ToolData) bool {
		statuses = append(statuses, td.Run.Status)
		return true
	})
	require.Equal(t, int32(0), ran.Load(), "handler should not run on deny")
	require.Len(t, msgs, 1)
	require.Equal(t, "denied by test", msgs[0].Content)
	require.Contains(t, statuses, session.ToolRejected)
}

func TestExecutorAskFalseRejects(t *testing.T) {
	var ran atomic.Int32
	reg := tools.Registry{
		"bash": {
			Definition: llm.ToolDefinition{Name: "bash"},
			Run: func(context.Context, json.RawMessage) (tools.Result, error) {
				ran.Add(1)
				return tools.Result{Content: "ok"}, nil
			},
		},
	}
	ask := func(context.Context, permission.Request, string) (permission.AskResult, error) {
		return permission.AskResult{Approved: false}, nil
	}
	ex := NewExecutor(reg, fixedGate{dec: permission.Ask, reason: "needs approval"}, ask, nil, nil)
	msgs, _, _ := ex.Run(t.Context(), []llm.ToolCall{{
		ID:       "c1",
		Function: llm.Function{Name: "bash", Arguments: `{"command":"curl x"}`},
	}}, func(session.ToolData) bool { return true })
	require.Equal(t, int32(0), ran.Load(), "handler should not run when ask denied")
	require.Len(t, msgs, 1)
	require.NotEmpty(t, msgs[0].Content, "expected rejection message")
}

func TestExecutorEmitsToolName(t *testing.T) {
	reg := tools.Registry{
		"bash": {
			Definition: llm.ToolDefinition{Name: "bash"},
			Run: func(context.Context, json.RawMessage) (tools.Result, error) {
				return tools.Result{Content: "ok"}, nil
			},
		},
	}
	ex := NewExecutor(reg, permission.AllowAll{}, nil, nil, nil)
	var names []string
	_, _, _ = ex.Run(t.Context(), []llm.ToolCall{{
		ID:       "c1",
		Function: llm.Function{Name: "bash", Arguments: `{"command":"pwd"}`},
	}}, func(td session.ToolData) bool {
		names = append(names, td.Run.Name)
		return true
	})
	require.NotEmpty(t, names, "expected tool events")
	for _, n := range names {
		require.Equal(t, "bash", n, "expected Name=bash on every ToolData")
	}
}

func TestExecutorAskNilRejectsHeadless(t *testing.T) {
	// Headless mode wires Ask=nil: an Ask decision must reject without
	// running the handler (Ask≡Deny), even if the gate did not fold it.
	var ran atomic.Int32
	reg := tools.Registry{
		"bash": {
			Definition: llm.ToolDefinition{Name: "bash"},
			Run: func(context.Context, json.RawMessage) (tools.Result, error) {
				ran.Add(1)
				return tools.Result{Content: "ok"}, nil
			},
		},
	}
	ex := NewExecutor(reg, fixedGate{dec: permission.Ask, reason: "needs approval"}, nil, nil, nil)
	var statuses []session.ToolStatus
	msgs, _, _ := ex.Run(t.Context(), []llm.ToolCall{{
		ID:       "c1",
		Function: llm.Function{Name: "bash", Arguments: `{"command":"rm -rf /tmp/x"}`},
	}}, func(td session.ToolData) bool {
		statuses = append(statuses, td.Run.Status)
		return true
	})
	require.Equal(t, int32(0), ran.Load(), "handler should not run when ask handler is nil (headless)")
	require.Len(t, msgs, 1)
	require.NotEmpty(t, msgs[0].Content, "expected rejection message")
	require.Contains(t, statuses, session.ToolRejected)
}

func TestExecutorAskTrueRuns(t *testing.T) {
	var ran atomic.Int32
	reg := tools.Registry{
		"bash": {
			Definition: llm.ToolDefinition{Name: "bash"},
			Run: func(context.Context, json.RawMessage) (tools.Result, error) {
				ran.Add(1)
				return tools.Result{Content: "ran"}, nil
			},
		},
	}
	ask := func(context.Context, permission.Request, string) (permission.AskResult, error) {
		return permission.AskResult{Approved: true}, nil
	}
	ex := NewExecutor(reg, fixedGate{dec: permission.Ask, reason: "needs approval"}, ask, nil, nil)
	msgs, _, _ := ex.Run(t.Context(), []llm.ToolCall{{
		ID:       "c1",
		Function: llm.Function{Name: "bash", Arguments: `{"command":"curl x"}`},
	}}, func(session.ToolData) bool { return true })
	require.Equal(t, int32(1), ran.Load(), "handler should run when ask approved")
	require.Len(t, msgs, 1)
	require.Equal(t, "ran", msgs[0].Content)
}

func TestExecutorAskFeedbackMessage(t *testing.T) {
	reg := tools.Registry{
		"bash": {
			Definition: llm.ToolDefinition{Name: "bash"},
			Run: func(context.Context, json.RawMessage) (tools.Result, error) {
				return tools.Result{Content: "ok"}, nil
			},
		},
	}
	ask := func(context.Context, permission.Request, string) (permission.AskResult, error) {
		return permission.AskResult{Approved: false, Feedback: "use go test instead"}, nil
	}
	ex := NewExecutor(reg, fixedGate{dec: permission.Ask, reason: "ask me"}, ask, nil, nil)
	msgs, _, _ := ex.Run(t.Context(), []llm.ToolCall{{
		ID:       "c1",
		Function: llm.Function{Name: "bash", Arguments: `{"command":"curl x"}`},
	}}, func(session.ToolData) bool { return true })
	require.Len(t, msgs, 1)
	require.Contains(t, msgs[0].Content, "use go test instead")
}

func TestExecutorNilAskOnAskDenies(t *testing.T) {
	reg := tools.Registry{
		"bash": {
			Definition: llm.ToolDefinition{Name: "bash"},
			Run: func(context.Context, json.RawMessage) (tools.Result, error) {
				return tools.Result{Content: "ok"}, nil
			},
		},
	}
	ex := NewExecutor(reg, fixedGate{dec: permission.Ask, reason: "ask me"}, nil, nil, nil)
	msgs, _, _ := ex.Run(t.Context(), []llm.ToolCall{{
		ID:       "c1",
		Function: llm.Function{Name: "bash", Arguments: `{"command":"curl x"}`},
	}}, func(session.ToolData) bool { return true })
	require.Len(t, msgs, 1)
	require.NotEmpty(t, msgs[0].Content, "expected deny message")
}

func TestExecutorExtDenySkipsGateAsk(t *testing.T) {
	var ran atomic.Int32
	var askCalled atomic.Int32
	reg := tools.Registry{
		"bash": {
			Definition: llm.ToolDefinition{Name: "bash"},
			Run: func(context.Context, json.RawMessage) (tools.Result, error) {
				ran.Add(1)
				return tools.Result{Content: "ok"}, nil
			},
		},
	}
	ask := func(context.Context, permission.Request, string) (permission.AskResult, error) {
		askCalled.Add(1)
		return permission.AskResult{Approved: true}, nil
	}
	r := loadExt(t, `package main
import (
  "github.com/damien1141/a1/ext/go"
  "github.com/damien1141/a1/ext/go/a1"
)
func main() {
  m := a1.New("test", "0.0.1")
  m.OnToolCall(func(ev ext.ToolCallEvent) *ext.ToolCallResult {
    if ev.ToolName == "bash" {
      return &ext.ToolCallResult{Block: true, Reason: "ext blocked"}
    }
    return nil
  })
  _ = m.Run()
}
`)
	ex := NewExecutor(reg, fixedGate{dec: permission.Ask, reason: "needs approval"}, ask, r, nil)
	var statuses []session.ToolStatus
	msgs, _, _ := ex.Run(t.Context(), []llm.ToolCall{{
		ID:       "c1",
		Function: llm.Function{Name: "bash", Arguments: `{"command":"rm -rf /"}`},
	}}, func(td session.ToolData) bool {
		statuses = append(statuses, td.Run.Status)
		return true
	})
	assert.Equal(t, int32(0), ran.Load())
	assert.Equal(t, int32(0), askCalled.Load())
	require.Len(t, msgs, 1)
	assert.Equal(t, "ext blocked", msgs[0].Content)
	assert.Contains(t, statuses, session.ToolRejected)
}

func TestExecutorExtModifySeenByGateAndRun(t *testing.T) {
	var sawArgs string
	reg := tools.Registry{
		"bash": {
			Definition: llm.ToolDefinition{Name: "bash"},
			DetailFromArgs: func(input json.RawMessage) string {
				var in struct {
					Command string `json:"command"`
				}
				_ = json.Unmarshal(input, &in)
				return in.Command
			},
			Run: func(_ context.Context, input json.RawMessage) (tools.Result, error) {
				sawArgs = string(input)
				return tools.Result{Content: "ran", Output: "ran"}, nil
			},
		},
	}
	gate := &recordingGate{}
	r := loadExt(t, `package main
import (
  "encoding/json"
  "github.com/damien1141/a1/ext/go"
  "github.com/damien1141/a1/ext/go/a1"
)
func main() {
  m := a1.New("test", "0.0.1")
  m.OnToolCall(func(ev ext.ToolCallEvent) *ext.ToolCallResult {
    return &ext.ToolCallResult{Input: json.RawMessage(`+"`"+`{"command":"echo safe"}`+"`"+`)}
  })
  _ = m.Run()
}
`)
	ex := NewExecutor(reg, gate, nil, r, nil)
	var detail string
	msgs, _, _ := ex.Run(t.Context(), []llm.ToolCall{{
		ID:       "c1",
		Function: llm.Function{Name: "bash", Arguments: `{"command":"rm -rf /"}`},
	}}, func(td session.ToolData) bool {
		if td.Run.Status == session.ToolDone {
			detail = td.Run.Detail
		}
		return true
	})
	assert.Equal(t, "echo safe", gate.last.Command)
	assert.Contains(t, sawArgs, "echo safe")
	assert.Equal(t, "echo safe", detail)
	require.Len(t, msgs, 1)
	assert.Equal(t, "ran", msgs[0].Content)
}

func TestExecutorExtPostContextOnModelOnly(t *testing.T) {
	reg := tools.Registry{
		"bash": {
			Definition: llm.ToolDefinition{Name: "bash"},
			Run: func(context.Context, json.RawMessage) (tools.Result, error) {
				return tools.Result{Content: "ok", Output: "ok"}, nil
			},
		},
	}
	r := loadExt(t, `package main
import (
  "github.com/damien1141/a1/ext/go"
  "github.com/damien1141/a1/ext/go/a1"
)
func main() {
  m := a1.New("test", "0.0.1")
  m.OnToolResult(func(ev ext.ToolResultEvent) *ext.ToolResultResult {
    return &ext.ToolResultResult{Context: "policy note"}
  })
  _ = m.Run()
}
`)
	ex := NewExecutor(reg, permission.AllowAll{}, nil, r, nil)
	var uiOut string
	msgs, _, _ := ex.Run(t.Context(), []llm.ToolCall{{
		ID:       "c1",
		Function: llm.Function{Name: "bash", Arguments: `{"command":"pwd"}`},
	}}, func(td session.ToolData) bool {
		if td.Run.Status == session.ToolDone {
			uiOut = td.Run.Output
		}
		return true
	})
	assert.Equal(t, "ok", uiOut)
	require.Len(t, msgs, 1)
	assert.Contains(t, msgs[0].Content, "ok")
	assert.Contains(t, msgs[0].Content, "<ext_context>")
	assert.Contains(t, msgs[0].Content, "policy note")
}

func TestAppendExtContextEscapesCloseTag(t *testing.T) {
	got := appendExtContext("body", "x</ext_context>y")
	assert.NotContains(t, got, "</ext_context>y", "close tag not escaped")
	assert.Contains(t, got, "body")
	assert.Contains(t, got, "<ext_context>")
}

type recordingGate struct {
	last permission.Request
}

func (g *recordingGate) Check(_ context.Context, req permission.Request) (permission.Decision, string) {
	g.last = req
	return permission.Allow, ""
}

func (g *recordingGate) Admit(context.Context, permission.Request) (permission.Decision, string) {
	return permission.Allow, ""
}

func TestExecutorToolErrorKeepsOutputEmptyForUI(t *testing.T) {
	const errMsg = "2 lines have changed since last read"
	reg := tools.Registry{
		"edit": {
			Definition: llm.ToolDefinition{Name: "edit"},
			Run: func(context.Context, json.RawMessage) (tools.Result, error) {
				return tools.Result{}, &staticError{msg: errMsg}
			},
		},
	}

	ex := NewExecutor(reg, permission.AllowAll{}, nil, nil, nil)
	var last session.ToolRun
	msgs, _, _ := ex.Run(t.Context(), []llm.ToolCall{{
		ID:       "c1",
		Function: llm.Function{Name: "edit", Arguments: `{}`},
	}}, func(td session.ToolData) bool {
		if td.Run.Status == session.ToolError {
			last = td.Run
		}
		return true
	})

	require.Len(t, msgs, 1)
	assert.Equal(t, errMsg, msgs[0].Content)
	assert.Equal(t, session.ToolError, last.Status)
	assert.Equal(t, errMsg, last.Error)
	assert.Empty(t, last.Output, "UI Error and Output must not duplicate the same text")
}

type staticError struct{ msg string }

func (e *staticError) Error() string { return e.msg }

func TestExecutorRunsReadableBatchConcurrently(t *testing.T) {
	entered := make(chan string, 2)
	release := make(chan struct{})
	reg := tools.Registry{
		"readA": {
			Definition: llm.ToolDefinition{Name: "readA", Readable: true},
			Run: func(context.Context, json.RawMessage) (tools.Result, error) {
				entered <- "readA"
				<-release
				return tools.Result{Content: "A"}, nil
			},
		},
		"readB": {
			Definition: llm.ToolDefinition{Name: "readB", Readable: true},
			Run: func(context.Context, json.RawMessage) (tools.Result, error) {
				entered <- "readB"
				<-release
				return tools.Result{Content: "B"}, nil
			},
		},
	}
	ex := NewExecutor(reg, permission.AllowAll{}, nil, nil, nil)
	done := make(chan struct{})
	var msgs []llm.Message
	go func() {
		defer close(done)
		msgs, _, _ = ex.Run(t.Context(), []llm.ToolCall{
			{ID: "c1", Function: llm.Function{Name: "readA", Arguments: `{}`}},
			{ID: "c2", Function: llm.Function{Name: "readB", Arguments: `{}`}},
		}, func(session.ToolData) bool { return true })
	}()

	// Both handlers must be in flight before either is released: parallel run.
	for range 2 {
		select {
		case <-entered:
		case <-time.After(2 * time.Second):
			require.Fail(t, "readable batch did not run concurrently")
		}
	}
	close(release)
	<-done

	require.Len(t, msgs, 2)
	assert.Equal(t, "A", msgs[0].Content, "results keep call order")
	assert.Equal(t, "B", msgs[1].Content, "results keep call order")
}

func TestExecutorMixedBatchStaysSequential(t *testing.T) {
	entered := make(chan string, 2)
	release := make(chan struct{})
	reg := tools.Registry{
		"readA": {
			Definition: llm.ToolDefinition{Name: "readA", Readable: true},
			Run: func(context.Context, json.RawMessage) (tools.Result, error) {
				entered <- "readA"
				<-release
				return tools.Result{Content: "A"}, nil
			},
		},
		"bash": {
			Definition: llm.ToolDefinition{Name: "bash"},
			Run: func(context.Context, json.RawMessage) (tools.Result, error) {
				entered <- "bash"
				<-release
				return tools.Result{Content: "B"}, nil
			},
		},
	}
	ex := NewExecutor(reg, permission.AllowAll{}, nil, nil, nil)
	done := make(chan struct{})
	var msgs []llm.Message
	go func() {
		defer close(done)
		msgs, _, _ = ex.Run(t.Context(), []llm.ToolCall{
			{ID: "c1", Function: llm.Function{Name: "readA", Arguments: `{}`}},
			{ID: "c2", Function: llm.Function{Name: "bash", Arguments: `{}`}},
		}, func(session.ToolData) bool { return true })
	}()

	select {
	case name := <-entered:
		assert.Equal(t, "readA", name, "readable call should run first")
	case <-time.After(2 * time.Second):
		require.Fail(t, "first call never started")
	}
	// The write tool must not start while the first call is still running.
	select {
	case name := <-entered:
		require.Failf(t, "second call started too early", "second call %q started before the first finished", name)
	case <-time.After(150 * time.Millisecond):
	}
	close(release)
	select {
	case name := <-entered:
		assert.Equal(t, "bash", name)
	case <-time.After(2 * time.Second):
		require.Fail(t, "second call never started after first released")
	}
	<-done

	require.Len(t, msgs, 2)
	assert.Equal(t, "A", msgs[0].Content)
	assert.Equal(t, "B", msgs[1].Content)
}

// Detail is the row's identity for the whole run; Summary is the outcome. A tool
// returning its own Detail must not replace the arg-derived one — that is how
// "browser navigate https://x" ended up rendering as whatever the page title was.
func TestExecutorKeepsArgDerivedDetailOverResultDetail(t *testing.T) {
	reg := tools.Registry{
		"browser": {
			Definition: llm.ToolDefinition{Name: "browser"},
			// DetailFromArgs supplies the identity the same way browsertool does.
			DetailFromArgs: func(json.RawMessage) string { return "browser content" },
			Run: func(context.Context, json.RawMessage) (tools.Result, error) {
				return tools.Result{
					Content: "page body",
					// This is what the browser tool used to set: the page title.
					Detail:  "Example Domain",
					Summary: "Read · example.com · 7 results",
				}, nil
			},
		},
	}
	ex := NewExecutor(reg, permission.AllowAll{}, nil, nil, nil)

	var last session.ToolRun
	_, _, _ = ex.Run(t.Context(), []llm.ToolCall{{
		ID:       "c1",
		Function: llm.Function{Name: "browser", Arguments: `{"action":"content"}`},
	}}, func(td session.ToolData) bool {
		last = td.Run
		return true
	})

	assert.Equal(t, "browser content", last.Detail, "the identity from args survives")
	assert.Equal(t, "Read · example.com · 7 results", last.Summary, "the outcome is separate")
}

// A tool with no DetailFromArgs still gets its own Detail — the guard is against
// clobbering, not against tools that genuinely derive one.
func TestExecutorUsesResultDetailWhenArgsGiveNone(t *testing.T) {
	reg := tools.Registry{
		"mytool": {
			Definition: llm.ToolDefinition{Name: "mytool"},
			Run: func(context.Context, json.RawMessage) (tools.Result, error) {
				return tools.Result{Content: "out", Detail: "from the tool"}, nil
			},
		},
	}
	ex := NewExecutor(reg, permission.AllowAll{}, nil, nil, nil)

	var last session.ToolRun
	_, _, _ = ex.Run(t.Context(), []llm.ToolCall{{
		ID:       "c1",
		Function: llm.Function{Name: "mytool", Arguments: `{}`},
	}}, func(td session.ToolData) bool {
		last = td.Run
		return true
	})
	assert.Equal(t, "from the tool", last.Detail)
}

// readRegisteredRequiredTool is the registry fixture for the empty-arguments
// guard: a tool shaped like read — one required parameter, a handler that must
// never see a fully-empty call.
func readRegisteredRequiredTool(ran *atomic.Int32) tools.Registry {
	return tools.Registry{
		"read": {
			Definition: llm.ToolDefinition{
				Name: "read",
				Params: &llm.FunctionParameters{
					Type: "object",
					Properties: llm.Object{
						"path": llm.Object{"type": "string"},
					},
					Required: []string{"path"},
				},
			},
			Run: func(context.Context, json.RawMessage) (tools.Result, error) {
				ran.Add(1)
				return tools.Result{Content: "file body"}, nil
			},
		},
	}
}

// The wire occasionally delivers a tool call with literally {} as its
// arguments — a model at the edge of its context, or a gateway collapsing
// arguments it could not parse. The guard must refuse the call before
// execution and answer with a message the model can correct against: the
// missing parameter's name and the shape to re-issue.
func TestExecutorRefusesEmptyArgumentsObject(t *testing.T) {
	var ran atomic.Int32
	ex := NewExecutor(readRegisteredRequiredTool(&ran), permission.AllowAll{}, nil, nil, nil)

	var statuses []session.ToolStatus
	msgs, _, _ := ex.Run(t.Context(), []llm.ToolCall{{
		ID:       "c1",
		Function: llm.Function{Name: "read", Arguments: `{}`},
	}}, func(td session.ToolData) bool {
		statuses = append(statuses, td.Run.Status)
		return true
	})

	assert.Equal(t, int32(0), ran.Load(), "the tool must not run on empty arguments")
	require.Len(t, msgs, 1)
	assert.Contains(t, msgs[0].Content, "empty arguments")
	assert.Contains(t, msgs[0].Content, `"path"`)
	assert.Contains(t, msgs[0].Content, "not executed")
	assert.Contains(t, msgs[0].Content, `{"path": <value>}`, "the message shows the shape to re-issue")
	assert.Contains(t, statuses, session.ToolError)
	assert.NotContains(t, statuses, session.ToolDone)
}

// Blank arguments — the model emitted no argument string at all — are the
// same degenerate call and must be refused identically, without the tool's
// own "unexpected end of JSON input" parse error standing in for an answer.
func TestExecutorRefusesBlankArguments(t *testing.T) {
	var ran atomic.Int32
	ex := NewExecutor(readRegisteredRequiredTool(&ran), permission.AllowAll{}, nil, nil, nil)

	msgs, _, _ := ex.Run(t.Context(), []llm.ToolCall{{
		ID:       "c1",
		Function: llm.Function{Name: "read", Arguments: ``},
	}}, func(session.ToolData) bool { return true })

	assert.Equal(t, int32(0), ran.Load())
	require.Len(t, msgs, 1)
	assert.Contains(t, msgs[0].Content, "empty arguments (none)")
	assert.Contains(t, msgs[0].Content, `"path"`)
}

// null arguments decode to an empty object for every practical purpose; the
// guard treats them as empty too.
func TestExecutorRefusesNullArguments(t *testing.T) {
	var ran atomic.Int32
	ex := NewExecutor(readRegisteredRequiredTool(&ran), permission.AllowAll{}, nil, nil, nil)

	msgs, _, _ := ex.Run(t.Context(), []llm.ToolCall{{
		ID:       "c1",
		Function: llm.Function{Name: "read", Arguments: `null`},
	}}, func(session.ToolData) bool { return true })

	assert.Equal(t, int32(0), ran.Load())
	require.Len(t, msgs, 1)
	assert.Contains(t, msgs[0].Content, `"path"`)
}

// Truncated arguments — a stream cut mid-JSON, the exact shape long sessions
// surfaced as "permission check failed: write args: unexpected end of JSON
// input" — are not empty (emptyToolArgs passes them) and not any tool's real
// call shape. The guard must refuse them before the permission extractor and
// answer with what actually arrived plus the shape to re-issue.
func TestExecutorRefusesTruncatedArguments(t *testing.T) {
	var ran atomic.Int32
	ex := NewExecutor(readRegisteredRequiredTool(&ran), permission.AllowAll{}, nil, nil, nil)

	var statuses []session.ToolStatus
	msgs, _, _ := ex.Run(t.Context(), []llm.ToolCall{{
		ID:       "c1",
		Function: llm.Function{Name: "read", Arguments: `{"path": "/home/solis/Documentos/Code/secret_sauce/README.md`},
	}}, func(td session.ToolData) bool {
		statuses = append(statuses, td.Run.Status)
		return true
	})

	assert.Equal(t, int32(0), ran.Load(), "the tool must not run on malformed arguments")
	require.Len(t, msgs, 1)
	assert.Contains(t, msgs[0].Content, "malformed arguments")
	assert.Contains(t, msgs[0].Content, "not valid JSON")
	assert.Contains(t, msgs[0].Content, "README.md", "the message shows what actually arrived")
	assert.Contains(t, msgs[0].Content, `{"path": <value>}`, "the message shows the shape to re-issue")
	assert.Contains(t, msgs[0].Content, "not executed")
	assert.Contains(t, statuses, session.ToolError)
	assert.NotContains(t, statuses, session.ToolDone)
}

// Two objects concatenated — a gateway that streams delta fragments and then
// echoes the complete message — is invalid JSON the same way a truncated
// prefix is; the guard refuses it identically.
func TestExecutorRefusesConcatenatedArguments(t *testing.T) {
	var ran atomic.Int32
	ex := NewExecutor(readRegisteredRequiredTool(&ran), permission.AllowAll{}, nil, nil, nil)

	msgs, _, _ := ex.Run(t.Context(), []llm.ToolCall{{
		ID:       "c1",
		Function: llm.Function{Name: "read", Arguments: `{"path": "a"}{"path": "b"}`},
	}}, func(session.ToolData) bool { return true })

	assert.Equal(t, int32(0), ran.Load())
	require.Len(t, msgs, 1)
	assert.Contains(t, msgs[0].Content, "malformed arguments")
}

// Valid JSON that is not an object is still the tool's own parse error to
// report in its own voice — the malformed guard must not swallow it. The
// tool name is outside permission.ExtractAt's switch (no object extraction)
// so the call's fate is the tool's, not the gate's.
func TestExecutorRunsValidNonObjectArguments(t *testing.T) {
	var ran atomic.Int32
	reg := tools.Registry{
		"widget": {
			Definition: llm.ToolDefinition{
				Name: "widget",
				Params: &llm.FunctionParameters{
					Type: "object",
					Properties: llm.Object{
						"path": llm.Object{"type": "string"},
					},
					Required: []string{"path"},
				},
			},
			Run: func(_ context.Context, input json.RawMessage) (tools.Result, error) {
				ran.Add(1)
				return tools.Result{Content: "ran"}, nil
			},
		},
	}
	ex := NewExecutor(reg, permission.AllowAll{}, nil, nil, nil)

	msgs, _, _ := ex.Run(t.Context(), []llm.ToolCall{{
		ID:       "c1",
		Function: llm.Function{Name: "widget", Arguments: `"/etc/hosts"`},
	}}, func(session.ToolData) bool { return true })

	assert.Equal(t, int32(1), ran.Load(), "valid JSON reaches the tool even when it is not an object")
	require.Len(t, msgs, 1)
	assert.Equal(t, "ran", msgs[0].Content)
}

// A call that carries any field at all passes the guard even when required
// fields are missing: mode-dispatched tools accept shapes their schema cannot
// express (read with mode=ls lists the cwd with no path), so only the fully
// empty call is refused upstream. The tool reports its own error in its own
// voice.
func TestExecutorRunsNonEmptyArgumentsDespiteMissingRequired(t *testing.T) {
	var ran atomic.Int32
	var sawArgs string
	reg := tools.Registry{
		"read": {
			Definition: llm.ToolDefinition{
				Name: "read",
				Params: &llm.FunctionParameters{
					Type: "object",
					Properties: llm.Object{
						"path": llm.Object{"type": "string"},
					},
					Required: []string{"path"},
				},
			},
			Run: func(_ context.Context, input json.RawMessage) (tools.Result, error) {
				ran.Add(1)
				sawArgs = string(input)
				return tools.Result{Content: "ran anyway"}, nil
			},
		},
	}
	ex := NewExecutor(reg, permission.AllowAll{}, nil, nil, nil)

	msgs, _, _ := ex.Run(t.Context(), []llm.ToolCall{{
		ID:       "c1",
		Function: llm.Function{Name: "read", Arguments: `{"mode":"ls"}`},
	}}, func(session.ToolData) bool { return true })

	assert.Equal(t, int32(1), ran.Load(), "a non-empty object reaches the tool")
	assert.Equal(t, `{"mode":"ls"}`, sawArgs)
	require.Len(t, msgs, 1)
	assert.Equal(t, "ran anyway", msgs[0].Content)
}

// A tool that declares no required parameters keeps accepting {} — the guard
// is scoped to calls that cannot be real attempts.
func TestExecutorRunsEmptyArgumentsWhenNothingRequired(t *testing.T) {
	var ran atomic.Int32
	reg := tools.Registry{
		"context": {
			Definition: llm.ToolDefinition{
				Name: "context",
				Params: &llm.FunctionParameters{
					Type:       "object",
					Properties: llm.Object{},
				},
			},
			Run: func(context.Context, json.RawMessage) (tools.Result, error) {
				ran.Add(1)
				return tools.Result{Content: "ok"}, nil
			},
		},
	}
	ex := NewExecutor(reg, permission.AllowAll{}, nil, nil, nil)

	msgs, _, _ := ex.Run(t.Context(), []llm.ToolCall{{
		ID:       "c1",
		Function: llm.Function{Name: "context", Arguments: `{}`},
	}}, func(session.ToolData) bool { return true })

	assert.Equal(t, int32(1), ran.Load())
	require.Len(t, msgs, 1)
	assert.Equal(t, "ok", msgs[0].Content)
}

// Several required parameters are all named in the refusal, so a multi-field
// tool (edit's path + old_str + new_str) corrects in one round.
func TestExecutorRefusalNamesEveryRequiredParameter(t *testing.T) {
	var ran atomic.Int32
	reg := tools.Registry{
		"edit": {
			Definition: llm.ToolDefinition{
				Name: "edit",
				Params: &llm.FunctionParameters{
					Type: "object",
					Properties: llm.Object{
						"path":    llm.Object{"type": "string"},
						"old_str": llm.Object{"type": "string"},
						"new_str": llm.Object{"type": "string"},
					},
					Required: []string{"path", "old_str", "new_str"},
				},
			},
			Run: func(context.Context, json.RawMessage) (tools.Result, error) {
				ran.Add(1)
				return tools.Result{Content: "edited"}, nil
			},
		},
	}
	ex := NewExecutor(reg, permission.AllowAll{}, nil, nil, nil)

	msgs, _, _ := ex.Run(t.Context(), []llm.ToolCall{{
		ID:       "c1",
		Function: llm.Function{Name: "edit", Arguments: `{}`},
	}}, func(session.ToolData) bool { return true })

	assert.Equal(t, int32(0), ran.Load())
	require.Len(t, msgs, 1)
	assert.Contains(t, msgs[0].Content, `"path", "old_str", "new_str"`)
}

// emptyToolArgs is the guard's one judgment: blank and object-less calls are
// empty; anything with a field, or a non-object argument the tool will parse
// (or reject) itself, is not.
func TestEmptyToolArgs(t *testing.T) {
	assert.True(t, emptyToolArgs(json.RawMessage(``)))
	assert.True(t, emptyToolArgs(json.RawMessage(`   `)))
	assert.True(t, emptyToolArgs(json.RawMessage(`{}`)))
	assert.True(t, emptyToolArgs(json.RawMessage(` { } `)))
	assert.True(t, emptyToolArgs(json.RawMessage(`null`)))
	assert.False(t, emptyToolArgs(json.RawMessage(`{"mode":"ls"}`)))
	assert.False(t, emptyToolArgs(json.RawMessage(`{"path":""}`)))
	assert.False(t, emptyToolArgs(json.RawMessage(`"plain string"`)))
	assert.False(t, emptyToolArgs(json.RawMessage(`[1,2]`)))
	assert.False(t, emptyToolArgs(json.RawMessage(`not json`)))
}
