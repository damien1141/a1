package lsp

import (
	"slices"

	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	// unavailableRetryDelay is how long a server whose command is missing
	// or could not be spawned is skipped before another attempt.
	unavailableRetryDelay = 30 * time.Second
	// maxStartFailureRetryDelay caps the doubling backoff for a server
	// that keeps failing to initialize: each retry spawns a process and
	// may block for the full init timeout, so a persistently broken
	// server must not be retried aggressively.
	maxStartFailureRetryDelay = 5 * time.Minute
)

// Manager handles lazy initialization of LSP clients based on file
// types. One Manager serves a session (its cwd is the fallback root);
// servers start on first use and are retried with backoff when they
// fail.
type Manager struct {
	mu      sync.Mutex
	cwd     string
	servers []ServerConfig
	clients map[string]*clientEntry
}

type clientEntry struct {
	client    *Client
	nextRetry time.Time // unavailable/failing servers are skipped until then
	failures  int
	lastErr   string
}

// NewManager builds a manager for a session root. A nil server list
// falls back to DefaultServers().
func NewManager(cwd string, servers []ServerConfig) *Manager {
	if servers == nil {
		servers = DefaultServers()
	}
	return &Manager{cwd: cwd, servers: servers, clients: make(map[string]*clientEntry)}
}

// ClientForFile returns a started client for the file, or (nil, nil)
// when no configured server handles that file type. Failures to start
// are reported with the backoff state so the caller can tell the model
// why code intelligence is unavailable.
func (m *Manager) ClientForFile(ctx context.Context, path string) (*Client, error) {
	ext := strings.TrimPrefix(filepath.Ext(path), ".")
	m.mu.Lock()
	defer m.mu.Unlock()

	for _, cfg := range m.servers {
		if cfg.Disabled || !hasFileType(cfg.FileTypes, ext) {
			continue
		}
		key := cfg.displayName()
		entry := m.clients[key]
		if entry == nil {
			entry = &clientEntry{}
			m.clients[key] = entry
		}
		if entry.client != nil {
			return entry.client, nil
		}
		if !entry.nextRetry.IsZero() && time.Now().Before(entry.nextRetry) {
			return nil, fmt.Errorf("language server %q is unavailable (%s); retrying in %s",
				key, entry.lastErr, time.Until(entry.nextRetry).Round(time.Second))
		}
		root := m.findRoot(cfg, path)
		client, err := startClient(ctx, cfg, root)
		if err != nil {
			entry.failures++
			wait := unavailableRetryDelay
			for i := 1; i < entry.failures && wait < maxStartFailureRetryDelay; i++ {
				wait *= 2
			}
			if wait > maxStartFailureRetryDelay {
				wait = maxStartFailureRetryDelay
			}
			entry.nextRetry = time.Now().Add(wait)
			entry.lastErr = err.Error()
			slog.Warn("lsp: server failed to start", "server", key, "error", err, "retry_in", wait)
			return nil, fmt.Errorf("language server %q failed to start: %w", key, err)
		}
		entry.client = client
		entry.failures = 0
		entry.nextRetry = time.Time{}
		entry.lastErr = ""
		slog.Info("lsp: server started", "server", key, "root", root)
		return entry.client, nil
	}
	return nil, nil
}

// RegisterServer adds a server configuration at runtime — the agent's
// self-configure path (the "make it magical" flow: work in a TypeScript
// repo, notice no server claims .ts, install one, register it). The new
// server is appended after the built-ins: first-match wins, so it only
// serves filetypes no earlier server claims.
//
// Surgical invalidation: every non-live entry is dropped, so a server
// stuck in failure/backoff gets a fresh chance on the next lookup and a
// fresh filetype gets a clean slate. Running clients are never killed —
// they keep serving their filetypes until the manager closes.
func (m *Manager) RegisterServer(cfg ServerConfig) {
	m.mu.Lock()
	defer m.mu.Unlock()
	// Same-name registration REPLACES the existing config in place —
	// re-registering is how the agent fixes or swaps a server, and
	// first-match scanning would otherwise keep serving the stale one.
	replaced := false
	for i, existing := range m.servers {
		if existing.displayName() == cfg.displayName() {
			m.servers[i] = cfg
			replaced = true
			break
		}
	}
	if !replaced {
		m.servers = append(m.servers, cfg)
	}
	for key, entry := range m.clients {
		if entry.client == nil {
			delete(m.clients, key)
		}
	}
}

// Servers returns the registered server configs (for diagnostics).
func (m *Manager) Servers() []ServerConfig {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.servers)
}

// findRoot walks up from the file's directory looking for any of the
// server's root markers; the manager's cwd is the fallback.
func (m *Manager) findRoot(cfg ServerConfig, path string) string {
	dir := filepath.Dir(path)
	for {
		for _, marker := range cfg.RootMarkers {
			if _, err := os.Stat(filepath.Join(dir, marker)); err == nil {
				return dir
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return m.cwd
}

// Close shuts every started server down gracefully.
func (m *Manager) Close(ctx context.Context) {
	m.mu.Lock()
	entries := make([]*clientEntry, 0, len(m.clients))
	for _, e := range m.clients {
		entries = append(entries, e)
	}
	m.clients = make(map[string]*clientEntry)
	m.mu.Unlock()
	for _, e := range entries {
		if e.client != nil {
			_ = e.client.Close(ctx)
		}
	}
}

func hasFileType(types []string, ext string) bool {
	if ext == "" {
		return false
	}
	for _, t := range types {
		if t == ext {
			return true
		}
	}
	return false
}
