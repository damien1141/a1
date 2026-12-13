package governance_test

import (
	"context"
	"fmt"
	"math/rand"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/damien1141/a1/internal/agent"
	"github.com/damien1141/a1/internal/governance"
	"github.com/damien1141/a1/internal/llm"
	"github.com/damien1141/a1/internal/permission"
)

// The registry is the audit surface; these are its enforcement tests.
// Each property test generalizes a pinned example test into randomized
// inputs — Turnstone's checklist made executable.

func TestRegistryWellFormed(t *testing.T) {
	validStatus := map[governance.Status]bool{
		governance.StatusPropertyTested: true,
		governance.StatusEnforced:       true,
		governance.StatusDocumented:     true,
	}
	seen := map[string]bool{}
	for _, inv := range governance.Registry {
		assert.NotEmpty(t, inv.ID, "invariant needs a stable ID")
		assert.NotEmpty(t, inv.Name)
		assert.NotEmpty(t, inv.Statement, "an invariant without a statement is not checkable")
		assert.NotEmpty(t, inv.Mechanism, "an invariant without a mechanism is a wish")
		assert.True(t, validStatus[inv.Status], "unknown status %q", inv.Status)
		assert.False(t, seen[inv.ID], "duplicate invariant ID %s", inv.ID)
		seen[inv.ID] = true
		if inv.Status == governance.StatusPropertyTested {
			assert.True(t, strings.HasPrefix(inv.PropertyTest, "internal/governance.Test"),
				"property-tested %s must name a governance test, got %q", inv.ID, inv.PropertyTest)
		}
	}
	assert.Len(t, governance.Registry, 5, "the registry is Turnstone's five, adapted")
	_, ok := governance.ByID("INV-G2")
	assert.True(t, ok)
	_, ok = governance.ByID("INV-G99")
	assert.False(t, ok)
}

func randomBashCommand(rng *rand.Rand) string {
	verbs := []string{"rm", "ls", "git", "kubectl", "cat", "mkdir", "touch"}
	args := []string{"-rf /tmp/x", "status", "delete pod", "-h", "x", "", "diff --stat"}
	return strings.TrimSpace(verbs[rng.Intn(len(verbs))] + " " + args[rng.Intn(len(args))])
}

// INV-G2: a rule refusal beats every later stage. Deny list vs allow-list
// collision, and a stated BashDefault=Deny vs the read-only classifier.
func TestPropertyGateNeverLoosens(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	ctx := context.Background()
	for iter := 0; iter < 200; iter++ {
		cmd := randomBashCommand(rng)

		// Collision policy: "rm -rf ..." matches BOTH deny ^rm -rf and
		// allow ^rm. Deny must win.
		p := permission.DefaultPolicy()
		p.Mode = permission.ModeInteractive
		p.BashDefault = permission.Ask
		p.BashDeny = []string{`^rm -rf`}
		p.BashAllow = []string{`^rm`}
		g, err := permission.NewGate(p, t.TempDir())
		require.NoError(t, err)
		dec, _ := g.Check(ctx, permission.Request{Action: permission.ActionBash, Tool: "bash", Command: cmd})
		if strings.HasPrefix(cmd, "rm -rf") {
			assert.Equal(t, permission.Deny, dec,
				"deny must beat allow for %q (iter %d)", cmd, iter)
		}

		// A stated Deny default must not be rescued by the read-only
		// classifier's Allow for a read-only command.
		p2 := permission.DefaultPolicy()
		p2.Mode = permission.ModeInteractive
		p2.BashDefault = permission.Deny
		p2.BashAllow = nil // isolate: no list may rescue the command
		g2, err := permission.NewGate(p2, t.TempDir())
		require.NoError(t, err)
		dec2, _ := g2.Check(ctx, permission.Request{Action: permission.ActionBash, Tool: "bash", Command: "ls"})
		assert.Equal(t, permission.Deny, dec2,
			"stated BashDefault=Deny must beat the classifier (iter %d)", iter)
	}
}

// INV-G3: the deterministic decision path is pure — the same policy and
// the same request always produce the same verdict, across fresh gate
// constructions (construction + evaluation determinism; the external JEV
// and Authority seams are the only declared I/O, and they are unset here).
func TestPropertyGatePurity(t *testing.T) {
	rng := rand.New(rand.NewSource(99))
	p := permission.DefaultPolicy()
	p.Mode = permission.ModeInteractive
	p.BashDefault = permission.Ask
	p.BashDeny = []string{`^rm`}
	p.BashAllow = []string{`^ls`}
	ctx := context.Background()

	for iter := 0; iter < 100; iter++ {
		cmd := randomBashCommand(rng)
		var first permission.Decision
		var firstReason string
		for eval := 0; eval < 3; eval++ {
			g, err := permission.NewGate(p, t.TempDir())
			require.NoError(t, err)
			dec, reason := g.Check(ctx, permission.Request{Action: permission.ActionBash, Tool: "bash", Command: cmd})
			if eval == 0 {
				first, firstReason = dec, reason
				continue
			}
			assert.Equal(t, first, dec, "verdict must be stable for %q (iter %d)", cmd, iter)
			assert.Equal(t, firstReason, reason, "reason must be stable for %q (iter %d)", cmd, iter)
		}
	}
}

// INV-G4: a crash mid-dispatch yields exactly one synthetic result per
// dangling call, labeled unknown — never none, never success. Randomized
// histories generalize the five pinned repair tests.
func TestPropertyCrashResumeTrichotomy(t *testing.T) {
	rng := rand.New(rand.NewSource(1234))
	for iter := 0; iter < 30; iter++ {
		sess, err := agent.NewSession(agent.WithCwd(t.TempDir()))
		require.NoError(t, err)
		require.NoError(t, sess.Append(llm.Message{Role: llm.RoleUser, Content: "do work"}))

		var dangling []string
		completed := map[string]string{}
		numAssistants := 1 + rng.Intn(3)
		for a := 0; a < numAssistants; a++ {
			m := llm.Message{Role: llm.RoleAssistant, Content: "working"}
			numCalls := 1 + rng.Intn(3)
			ids := make([]string, numCalls)
			for c := 0; c < numCalls; c++ {
				ids[c] = fmt.Sprintf("call_%d_%d", a, c)
				m.ToolCalls = append(m.ToolCalls, llm.ToolCall{
					ID: ids[c], Type: "function",
					Function: llm.Function{Name: "grep", Arguments: `{}`},
				})
			}
			require.NoError(t, sess.Append(m))
			for _, id := range ids {
				if rng.Intn(2) == 0 {
					content := "real result " + id
					completed[id] = content
					require.NoError(t, sess.Append(llm.Message{Role: llm.RoleTool, ToolCallID: id, Content: content}))
				} else {
					dangling = append(dangling, id)
				}
			}
		}

		msgs := sess.BuildContext()
		byID := map[string][]llm.Message{}
		for _, m := range msgs {
			if m.Role == llm.RoleTool && m.ToolCallID != "" {
				byID[m.ToolCallID] = append(byID[m.ToolCallID], m)
			}
		}
		for _, id := range dangling {
			tools := byID[id]
			require.Len(t, tools, 1, "dangling %s must get exactly one synthetic (iter %d)", id, iter)
			assert.Contains(t, tools[0].Content, "the harness was interrupted",
				"synthetic must say unknown, never success (iter %d)", iter)
		}
		for id, content := range completed {
			tools := byID[id]
			require.Len(t, tools, 1, "completed %s keeps exactly one result (iter %d)", id, iter)
			assert.Equal(t, content, tools[0].Content, "real result must survive verbatim (iter %d)", iter)
		}
	}
}

// INV-G5: a child can never self-grant beyond its mode. Readonly folds
// file mutations and Ask-derived allowances; denied bash stays denied in
// every mode ("stop asking me" never disables the safety net).
func TestPropertyChildAttenuation(t *testing.T) {
	rng := rand.New(rand.NewSource(555))
	ctx := context.Background()
	writeCmds := []string{"rm -rf x", "sudo reboot", "mkdir y"}
	modes := []permission.Mode{permission.ModeReadonly, permission.ModeYolo, permission.ModeInteractive}

	for iter := 0; iter < 100; iter++ {
		mode := modes[rng.Intn(len(modes))]
		p := permission.ChildPolicy(mode)
		p.BashDeny = []string{`^rm -rf`, `^sudo`} // deterministic deny coverage
		ws := t.TempDir()
		g, err := permission.NewGate(p, ws)
		require.NoError(t, err)

		// Denied bash stays denied in EVERY mode, including yolo.
		cmd := writeCmds[rng.Intn(len(writeCmds))]
		dec, _ := g.Check(ctx, permission.Request{Action: permission.ActionBash, Tool: "bash", Command: cmd})
		if strings.HasPrefix(cmd, "rm -rf") || strings.HasPrefix(cmd, "sudo") {
			assert.Equal(t, permission.Deny, dec,
				"deny must survive mode %s for %q (iter %d)", mode, cmd, iter)
		}

		// Readonly never self-grants a file write.
		if mode == permission.ModeReadonly {
			wdec, wreason := g.Check(ctx, permission.Request{
				Action: permission.ActionWrite, Tool: "write",
				Paths: []string{filepath.Join(ws, "out.txt")},
			})
			assert.NotEqual(t, permission.Allow, wdec,
				"readonly child must not self-grant a file write (iter %d): %s", iter, wreason)

			// Spawn-time attenuation (Turnstone #7): forking a child
			// from this readonly gate with a BROADER requested mode must
			// clamp back to readonly — the spawn edge cannot launder the
			// parent's authority.
			forked := permission.ForkChildGate(g, permission.ModeYolo)
			assert.Equal(t, permission.ModeReadonly, forked.Policy.Mode,
				"fork from a readonly parent must clamp (iter %d)", iter)
			fdec, _ := forked.Check(ctx, permission.Request{
				Action: permission.ActionWrite, Tool: "write",
				Paths: []string{filepath.Join(ws, "out.txt")},
			})
			assert.NotEqual(t, permission.Allow, fdec,
				"clamped fork must not write (iter %d)", iter)
		}
	}
}
