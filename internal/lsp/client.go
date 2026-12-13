package lsp

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	powernap "github.com/charmbracelet/x/powernap/pkg/lsp"
	"github.com/charmbracelet/x/powernap/pkg/lsp/protocol"
	"github.com/charmbracelet/x/powernap/pkg/transport"
)

// requestTimeout bounds a single LSP request. Servers that need longer
// are misconfigured or overloaded; the caller gets an error, not a hang.
const requestTimeout = 10 * time.Second

// closeTimeout is the maximum time to wait for a graceful shutdown.
const closeTimeout = 5 * time.Second

// Client wraps one powernap LSP client: a started server process, the
// documents opened against it, and the diagnostics stream it publishes.
type Client struct {
	client *powernap.Client
	name   string
	root   string

	openMu sync.Mutex
	opened map[string]*openDoc // document URIs opened, with wire versions

	diagMu sync.RWMutex
	diags  map[string][]protocol.Diagnostic // document URI -> latest published
	pubGen map[string]int                   // document URI -> publication generation
}

// startClient spawns the server, completes the initialize handshake, and
// returns a ready client. Handlers are registered BEFORE Initialize: a
// server may issue requests during the handshake itself (Crush learned
// this the hard way — typescript-language-server sends
// window/workDoneProgress/create while loading the project, and an
// unhandled response is fatal).
func startClient(ctx context.Context, cfg ServerConfig, root string) (*Client, error) {
	timeout := 30 * time.Second
	if cfg.Timeout > 0 {
		timeout = time.Duration(cfg.Timeout) * time.Second
	}

	rootURI := string(protocol.URIFromPath(root))
	c := &Client{
		name:   cfg.displayName(),
		root:   root,
		opened: make(map[string]*openDoc),
		diags:  make(map[string][]protocol.Diagnostic),
		pubGen: make(map[string]int),
	}

	pc, err := powernap.NewClient(powernap.ClientConfig{
		Command:     cfg.Command,
		Args:        cfg.Args,
		RootURI:     rootURI,
		Environment: cfg.Env,
		Settings:    cfg.Options,
		InitOptions: cfg.InitOptions,
		WorkspaceFolders: []protocol.WorkspaceFolder{
			{URI: protocol.URI(protocol.URIFromPath(root)), Name: filepath.Base(root)},
		},
	})
	if err != nil {
		return nil, fmt.Errorf("create lsp client: %w", err)
	}
	c.client = pc

	c.registerHandlers()

	initCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if err := pc.Initialize(initCtx, false); err != nil {
		pc.Kill()
		return nil, fmt.Errorf("initialize %s: %w", c.name, err)
	}
	return c, nil
}

func (c *Client) registerHandlers() {
	c.client.RegisterNotificationHandler("textDocument/publishDiagnostics",
		func(_ context.Context, _ string, params json.RawMessage) {
			var p protocol.PublishDiagnosticsParams
			if err := json.Unmarshal(params, &p); err != nil {
				return
			}
			c.diagMu.Lock()
			c.diags[string(p.URI)] = p.Diagnostics
			c.pubGen[string(p.URI)]++
			c.diagMu.Unlock()
		})
	// Keep the transport handler signature satisfied for future
	// server-initiated requests (window/workDoneProgress etc.).
	_ = transport.NotificationHandler(nil)
}

// Name returns the server's display identity.
func (c *Client) Name() string { return c.name }

// Definition returns the definition locations for a 1-based position.
func (c *Client) Definition(ctx context.Context, path string, line, character int) ([]protocol.Location, error) {
	if err := c.openOrUpdateFile(ctx, path); err != nil {
		return nil, err
	}
	reqCtx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	return c.client.RequestDefinition(reqCtx, path, line-1, character-1)
}

// References returns reference locations for a 1-based position.
func (c *Client) References(ctx context.Context, path string, line, character int) ([]protocol.Location, error) {
	if err := c.openOrUpdateFile(ctx, path); err != nil {
		return nil, err
	}
	reqCtx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	return c.client.FindReferences(reqCtx, path, line-1, character-1, false)
}

// Hover returns the hover content for a 1-based position.
func (c *Client) Hover(ctx context.Context, path string, line, character int) (*protocol.Hover, error) {
	if err := c.openOrUpdateFile(ctx, path); err != nil {
		return nil, err
	}
	reqCtx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	uri := string(protocol.URIFromPath(path))
	return c.client.RequestHover(reqCtx, uri, protocol.Position{
		Line:      uint32(line - 1),
		Character: uint32(character - 1),
	})
}

// Rename returns the workspace edit the server proposes for renaming
// the symbol at a 1-based position to newName. The file is synced with
// disk first (the server analyzes current content). a1 applies edits
// through the gated edit tools — this method only proposes.
func (c *Client) Rename(ctx context.Context, path string, line, character int, newName string) (*protocol.WorkspaceEdit, error) {
	if err := c.openOrUpdateFile(ctx, path); err != nil {
		return nil, err
	}
	reqCtx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	return c.client.RequestRename(reqCtx, path, line-1, character-1, newName)
}

// PrepareCallHierarchy returns the call-hierarchy items at a 1-based
// position (the symbol the caller is inside). The file is synced with
// disk first.
func (c *Client) PrepareCallHierarchy(ctx context.Context, path string, line, character int) ([]protocol.CallHierarchyItem, error) {
	if err := c.openOrUpdateFile(ctx, path); err != nil {
		return nil, err
	}
	reqCtx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	return c.client.PrepareCallHierarchy(reqCtx, path, line-1, character-1)
}

// IncomingCalls returns the callers of a call-hierarchy item.
func (c *Client) IncomingCalls(ctx context.Context, item protocol.CallHierarchyItem) ([]protocol.CallHierarchyIncomingCall, error) {
	reqCtx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	return c.client.IncomingCalls(reqCtx, item)
}

// OutgoingCalls returns the callees of a call-hierarchy item.
func (c *Client) OutgoingCalls(ctx context.Context, item protocol.CallHierarchyItem) ([]protocol.CallHierarchyOutgoingCall, error) {
	reqCtx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	return c.client.OutgoingCalls(reqCtx, item)
}

// FileDiagnostics returns the latest published diagnostics for a path.
func (c *Client) FileDiagnostics(path string) []protocol.Diagnostic {
	uri := string(protocol.URIFromPath(path))
	c.diagMu.RLock()
	defer c.diagMu.RUnlock()
	return c.diags[uri]
}

// EnsureFileOpen syncs the server with the file's current content
// (didOpen if new, didChange if already open).
func (c *Client) EnsureFileOpen(ctx context.Context, path string) error {
	return c.openOrUpdateFile(ctx, path)
}

// AwaitDiagnostics syncs the server with the file's current content and
// waits for a FRESH diagnostics publication (they arrive asynchronously
// after didOpen/didChange). The generation counter is what makes this
// correct after an edit: a clean file's empty publication must not
// satisfy the wait for the error publication that follows a change. On
// timeout it returns nil — "not yet published" — rather than stale
// diagnostics that could mislead.
func (c *Client) AwaitDiagnostics(ctx context.Context, path string) []protocol.Diagnostic {
	uri := string(protocol.URIFromPath(path))
	c.diagMu.RLock()
	genBefore := c.pubGen[uri]
	c.diagMu.RUnlock()

	if err := c.openOrUpdateFile(ctx, path); err != nil {
		return nil
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		c.diagMu.RLock()
		gen := c.pubGen[uri]
		c.diagMu.RUnlock()
		if gen > genBefore {
			return c.FileDiagnostics(path)
		}
		if time.Now().After(deadline) || ctx.Err() != nil {
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// openDoc tracks a document's wire state.
type openDoc struct {
	version int
}

// openOrUpdateFile syncs the server with the file's current disk
// content: didOpen for a fresh file (version 1), didChange for a file
// already open (version incremented, whole-document replacement). The
// post-edit diagnostics path depends on didChange — without it the
// server analyzes stale content.
func (c *Client) openOrUpdateFile(ctx context.Context, path string) error {
	uri := string(protocol.URIFromPath(path))
	content, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}

	c.openMu.Lock()
	doc, isOpen := c.opened[uri]
	c.openMu.Unlock()

	notifyCtx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()

	if isOpen {
		doc.version++
		changes := []protocol.TextDocumentContentChangeEvent{
			{Value: protocol.TextDocumentContentChangeWholeDocument{Text: string(content)}},
		}
		if err := c.client.NotifyDidChangeTextDocument(notifyCtx, uri, doc.version, changes); err != nil {
			return fmt.Errorf("didChange %s: %w", path, err)
		}
		return nil
	}

	if err := c.client.NotifyDidOpenTextDocument(notifyCtx, uri,
		string(powernap.DetectLanguage(path)), 1, string(content)); err != nil {
		return fmt.Errorf("didOpen %s: %w", path, err)
	}
	c.openMu.Lock()
	c.opened[uri] = &openDoc{version: 1}
	c.openMu.Unlock()
	return nil
}

// Close shuts the server down: close open documents, graceful shutdown
// with a timeout, then kill whatever remains.
func (c *Client) Close(ctx context.Context) error {
	if c == nil || c.client == nil {
		return nil
	}
	c.openMu.Lock()
	uris := make([]string, 0, len(c.opened))
	for uri := range c.opened {
		uris = append(uris, uri)
	}
	c.opened = make(map[string]*openDoc)
	c.openMu.Unlock()

	closeCtx, cancel := context.WithTimeout(ctx, closeTimeout)
	defer cancel()
	for _, uri := range uris {
		if err := c.client.NotifyDidCloseTextDocument(closeCtx, uri); err != nil {
			slog.Warn("lsp: didClose failed", "server", c.name, "uri", uri, "error", err)
		}
	}
	if err := c.client.Shutdown(closeCtx); err != nil {
		slog.Warn("lsp: shutdown failed; killing", "server", c.name, "error", err)
	}
	c.client.Kill()
	return nil
}

// ---- context plumbing ----
//
// The manager rides the tool-call context (the same pattern the cwd,
// permission mode, and question func use), so tool handlers can reach
// the session's LSP manager without the engine threading it per call.

type managerKey struct{}

// WithManager attaches the session's LSP manager to ctx.
func WithManager(ctx context.Context, m *Manager) context.Context {
	return context.WithValue(ctx, managerKey{}, m)
}

// ManagerFromCtx returns the session's LSP manager, or nil when the
// context carries none (the tool then reports code intelligence as
// unavailable rather than panicking).
func ManagerFromCtx(ctx context.Context) *Manager {
	m, _ := ctx.Value(managerKey{}).(*Manager)
	return m
}
