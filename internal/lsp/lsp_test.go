package lsp

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// lsptoolFormatForTest renders a WorkspaceEdit the same way the rename
// tool does, so the e2e assertion checks the user-visible output. It
// duplicates the minimal extraction rather than importing the tool
// package (which would create an lsp→tools import cycle in tests).
func lsptoolFormatForTest(edit any) string {
	b, _ := json.Marshal(edit)
	type textEdit struct {
		Range struct {
			Start struct {
				Line      int `json:"Line"`
				Character int `json:"Character"`
			} `json:"Start"`
		} `json:"Range"`
		NewText string `json:"NewText"`
	}
	var parsed struct {
		Changes map[string][]textEdit `json:"Changes"`
		// documentChanges is a union (LSP 3.16+): entries are either
		// {kind, edit} annotations or {textDocument, edits} direct
		// changes — gopls answers with the latter.
		DocumentChanges []struct {
			Kind string `json:"Kind"`
			Edit *struct {
				Changes map[string][]textEdit `json:"Changes"`
			} `json:"Edit"`
			TextDocument *struct {
				URI string `json:"URI"`
			} `json:"TextDocument"`
			Edits []textEdit `json:"Edits"`
		} `json:"DocumentChanges"`
	}
	if json.Unmarshal(b, &parsed) != nil {
		return "the server proposed no changes"
	}
	changes := parsed.Changes
	if changes == nil {
		changes = map[string][]textEdit{}
	}
	for _, dc := range parsed.DocumentChanges {
		if dc.Edit != nil {
			for uri, edits := range dc.Edit.Changes {
				changes[uri] = append(changes[uri], edits...)
			}
			continue
		}
		if dc.TextDocument != nil && dc.TextDocument.URI != "" {
			changes[dc.TextDocument.URI] = append(changes[dc.TextDocument.URI], dc.Edits...)
		}
	}

	total := 0
	for _, chs := range changes {
		total += len(chs)
	}
	var b2 strings.Builder
	fmt.Fprintf(&b2, "%d change(s)", total)
	for _, chs := range changes {
		for _, ch := range chs {
			fmt.Fprintf(&b2, " %s", ch.NewText)
		}
	}
	return b2.String()
}

// ---- manager unit tests (no server needed) ----

func TestFindRootWalksUpToMarker(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module x\n"), 0o600))
	nested := filepath.Join(dir, "a", "b", "c.go")
	require.NoError(t, os.MkdirAll(filepath.Dir(nested), 0o755))
	require.NoError(t, os.WriteFile(nested, []byte("package b\n"), 0o600))

	m := NewManager("/fallback", []ServerConfig{{Name: "s", Command: "x", RootMarkers: []string{"go.mod"}}})
	assert.Equal(t, dir, m.findRoot(ServerConfig{RootMarkers: []string{"go.mod"}}, nested))
}

func TestFindRootFallsBackToCwd(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir, []ServerConfig{{Name: "s", Command: "x"}})
	assert.Equal(t, dir, m.findRoot(ServerConfig{RootMarkers: []string{"no-such-marker"}}, filepath.Join(dir, "f.go")))
}

func TestClientForFileUnknownExtension(t *testing.T) {
	m := NewManager(t.TempDir(), []ServerConfig{
		{Name: "go", Command: "true", FileTypes: []string{"go"}},
	})
	c, err := m.ClientForFile(context.Background(), "/x/readme.txt")
	require.NoError(t, err)
	assert.Nil(t, c, "no server for .txt means no client, not an error")
}

func TestClientForFileBadServerReportsBackoff(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "f.go"), []byte("package f\n"), 0o600))
	m := NewManager(dir, []ServerConfig{
		{Name: "broken", Command: filepath.Join(dir, "definitely-not-a-server"), FileTypes: []string{"go"}},
	})
	_, err := m.ClientForFile(context.Background(), filepath.Join(dir, "f.go"))
	require.Error(t, err, "a spawn failure must surface")
	assert.Contains(t, err.Error(), "failed to start")

	// Second call inside the cooldown window: the error says when it
	// retries and the server is NOT respawned (same message, no new spawn).
	_, err2 := m.ClientForFile(context.Background(), filepath.Join(dir, "f.go"))
	require.Error(t, err2)
	assert.Contains(t, err2.Error(), "retrying in")
}

func TestDefaultServersGoOnly(t *testing.T) {
	// Whatever the machine, the built-in list only ever claims .go.
	for _, s := range DefaultServers() {
		assert.Equal(t, []string{"go"}, s.FileTypes)
	}
}

// ---- gopls end-to-end smoke ----

func goplsAvailable() string {
	if p, err := exec.LookPath("gopls"); err == nil {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	candidate := filepath.Join(home, "go", "bin", "gopls")
	if _, err := os.Stat(candidate); err != nil {
		return ""
	}
	return candidate
}

// TestGoplsDefinitionEndToEnd is the proof the whole stack works: spawn
// gopls on a tiny module, ask for the definition of a called symbol, and
// verify the location points at its declaration. Skipped when gopls is
// not installed.
func TestGoplsDefinitionEndToEnd(t *testing.T) {
	gopls := goplsAvailable()
	if gopls == "" {
		t.Skip("gopls not installed")
	}
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module smoke\n\ngo 1.21\n"), 0o600))
	// main.go: func widget() is declared on line 5 (1-based); the call
	// site `fmt.Println(widget())` is line 10, and "widget" starts at
	// column 14 (1-based) — 'd' is column 16.
	src := "package main\n\nimport \"fmt\"\n\nfunc widget() int {\n\treturn 42\n}\n\nfunc main() {\n\tfmt.Println(widget())\n}\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "main.go"), []byte(src), 0o600))

	m := NewManager(dir, []ServerConfig{
		{Name: "gopls", Command: gopls, FileTypes: []string{"go"}, RootMarkers: []string{"go.mod"}, Timeout: 60},
	})
	defer m.Close(context.Background())

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	client, err := m.ClientForFile(ctx, filepath.Join(dir, "main.go"))
	require.NoError(t, err)
	require.NotNil(t, client)
	assert.Equal(t, "gopls", client.Name())

	// The call site: line 10, character 16 (inside the "widget" identifier).
	locations, err := client.Definition(ctx, filepath.Join(dir, "main.go"), 10, 16)
	require.NoError(t, err)
	require.NotEmpty(t, locations, "gopls must find the definition of widget()")

	loc := locations[0]
	assert.Equal(t, uint32(4), loc.Range.Start.Line, "zero-based line 4 = the func widget() declaration")
}

// TestGoplsPostEditDiagnostics is the apply.go proof: a clean file
// publishes no diagnostics; after the content changes on disk and is
// re-synced (didChange), gopls publishes the new error.
func TestGoplsPostEditDiagnostics(t *testing.T) {
	gopls := goplsAvailable()
	if gopls == "" {
		t.Skip("gopls not installed")
	}
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module smoke\n\ngo 1.21\n"), 0o600))
	main := filepath.Join(dir, "main.go")
	clean := "package main\n\nfunc main() {\n\tprintln(\"ok\")\n}\n"
	require.NoError(t, os.WriteFile(main, []byte(clean), 0o600))

	m := NewManager(dir, []ServerConfig{
		{Name: "gopls", Command: gopls, FileTypes: []string{"go"}, RootMarkers: []string{"go.mod"}, Timeout: 60},
	})
	defer m.Close(context.Background())

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	client, err := m.ClientForFile(ctx, main)
	require.NoError(t, err)

	// Clean file: no diagnostics (or none published yet — both fine).
	first := client.AwaitDiagnostics(ctx, main)
	assert.Empty(t, first, "a clean file must not publish errors")

	// Break it on disk, re-sync, and the error must arrive.
	broken := "package main\n\nfunc main() {\n\tprecision(\"undefined\")\n}\n"
	require.NoError(t, os.WriteFile(main, []byte(broken), 0o600))
	second := client.AwaitDiagnostics(ctx, main)
	require.NotEmpty(t, second, "gopls must publish the new error after didChange")
	joined := ""
	for _, d := range second {
		joined += d.Message + "\n"
	}
	assert.Contains(t, joined, "precision", "the diagnostic must name the undefined call")
}

// TestGoplsRenameProposal is the rename proof: renaming a symbol at its
// call site must propose changes at BOTH the call site and the
// declaration, carrying the new name.
func TestGoplsRenameProposal(t *testing.T) {
	gopls := goplsAvailable()
	if gopls == "" {
		t.Skip("gopls not installed")
	}
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module smoke\n\ngo 1.21\n"), 0o600))
	main := filepath.Join(dir, "main.go")
	src := "package main\n\nimport \"fmt\"\n\nfunc widget() int {\n\treturn 42\n}\n\nfunc main() {\n\tfmt.Println(widget())\n}\n"
	require.NoError(t, os.WriteFile(main, []byte(src), 0o600))

	m := NewManager(dir, []ServerConfig{
		{Name: "gopls", Command: gopls, FileTypes: []string{"go"}, RootMarkers: []string{"go.mod"}, Timeout: 60},
	})
	defer m.Close(context.Background())

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	client, err := m.ClientForFile(ctx, main)
	require.NoError(t, err)

	// Rename at the call site (line 10, col 16 — inside "widget").
	edit, err := client.Rename(ctx, main, 10, 16, "gadget")
	require.NoError(t, err)
	require.NotNil(t, edit)

	rendered := lsptoolFormatForTest(edit)
	assert.Contains(t, rendered, "gadget")
	assert.Contains(t, rendered, "2 change(s)", "the declaration AND the call site must both be proposed")
}

// TestGoplsCallHierarchy is the call-hierarchy proof: incoming calls for
// a helper must name its caller; outgoing calls from the aggregator must
// name both helpers.
func TestGoplsCallHierarchy(t *testing.T) {
	gopls := goplsAvailable()
	if gopls == "" {
		t.Skip("gopls not installed")
	}
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module smoke\n\ngo 1.21\n"), 0o600))
	main := filepath.Join(dir, "main.go")
	// Line map: 3=helperA, 5=helperB, 7=func widget, 8=x:=helperA(),
	// 9=y:=helperB(), 13=func main, 14=_=widget().
	src := "package main\n\nfunc helperA() int { return 1 }\n\nfunc helperB() int { return 2 }\n\n" +
		"func widget() int {\n\tx := helperA()\n\ty := helperB()\n\treturn x + y\n}\n\n" +
		"func main() {\n\t_ = widget()\n}\n"
	require.NoError(t, os.WriteFile(main, []byte(src), 0o600))

	m := NewManager(dir, []ServerConfig{
		{Name: "gopls", Command: gopls, FileTypes: []string{"go"}, RootMarkers: []string{"go.mod"}, Timeout: 60},
	})
	defer m.Close(context.Background())

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	client, err := m.ClientForFile(ctx, main)
	require.NoError(t, err)

	// Incoming for helperA at its call site inside widget (line 8, col 8).
	items, err := client.PrepareCallHierarchy(ctx, main, 8, 8)
	require.NoError(t, err)
	require.NotEmpty(t, items, "gopls must resolve the symbol at the call site")
	incoming, err := client.IncomingCalls(ctx, items[0])
	require.NoError(t, err)
	require.NotEmpty(t, incoming, "widget must appear as a caller of helperA")
	assert.Equal(t, "widget", incoming[0].From.Name)

	// Outgoing from widget at its declaration (line 7, col 8).
	items, err = client.PrepareCallHierarchy(ctx, main, 7, 8)
	require.NoError(t, err)
	require.NotEmpty(t, items)
	outgoing, err := client.OutgoingCalls(ctx, items[0])
	require.NoError(t, err)
	require.Len(t, outgoing, 2, "widget calls both helpers")
	names := []string{outgoing[0].To.Name, outgoing[1].To.Name}
	assert.ElementsMatch(t, []string{"helperA", "helperB"}, names)
}

// TestRegisterServerEnablesLanguage is the "make it magical" proof: a
// manager with NO servers at all gains full IDE functionality for a
// language after RegisterServer — the agent self-configure path.
func TestRegisterServerEnablesLanguage(t *testing.T) {
	gopls := goplsAvailable()
	if gopls == "" {
		t.Skip("gopls not installed")
	}
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module smoke\n\ngo 1.21\n"), 0o600))
	main := filepath.Join(dir, "main.go")
	src := "package main\n\nfunc widget() int {\n\treturn 42\n}\n\nfunc main() {\n\t_ = widget()\n}\n"
	require.NoError(t, os.WriteFile(main, []byte(src), 0o600))

	// Empty server list: nothing claims .go.
	m := NewManager(dir, []ServerConfig{})
	defer m.Close(context.Background())

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	c, err := m.ClientForFile(ctx, main)
	require.NoError(t, err)
	assert.Nil(t, c, "before registration there must be no server for .go")

	// The magical move: register gopls at runtime.
	m.RegisterServer(ServerConfig{
		Name: "gopls", Command: gopls, FileTypes: []string{"go"},
		RootMarkers: []string{"go.mod"}, Timeout: 60,
	})

	c, err = m.ClientForFile(ctx, main)
	require.NoError(t, err)
	require.NotNil(t, c, "after registration the server must serve .go")

	// Full functionality: definition lookup works through the registered
	// client. The call site is line 8 (inside main); col 8 is within
	// "widget".
	locations, err := c.Definition(ctx, main, 8, 8)
	require.NoError(t, err)
	require.NotEmpty(t, locations)
	assert.Equal(t, uint32(2), locations[0].Range.Start.Line, "zero-based line 2 = func widget()")
}

// TestRegisterServerClearsFailureState: a server stuck in backoff must
// not mask a re-registration — the failure entry is dropped, so the new
// command gets a real attempt (its distinct spawn error proves it).
func TestRegisterServerClearsFailureState(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("hi\n"), 0o600))
	m := NewManager(dir, []ServerConfig{})

	ctx := context.Background()
	// First registration: a command that cannot exist.
	m.RegisterServer(ServerConfig{Name: "fake", Command: filepath.Join(dir, "nope-one"), FileTypes: []string{"txt"}})
	_, err := m.ClientForFile(ctx, filepath.Join(dir, "notes.txt"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "nope-one")

	// Re-register the same name with a different broken command: the
	// failure entry must be cleared so the NEW command is attempted.
	m.RegisterServer(ServerConfig{Name: "fake", Command: filepath.Join(dir, "nope-two"), FileTypes: []string{"txt"}})
	_, err2 := m.ClientForFile(ctx, filepath.Join(dir, "notes.txt"))
	require.Error(t, err2)
	assert.Contains(t, err2.Error(), "nope-two", "re-registration must clear the backoff state")
	assert.NotContains(t, err2.Error(), "retrying in", "a cleared entry reports a fresh attempt, not a cooldown")
}
