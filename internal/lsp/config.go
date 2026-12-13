// Package lsp manages Language Server Protocol clients for the session:
// servers are started lazily per file type, requests are scoped to the
// file under inspection, and diagnostics are cached from the server's
// publishDiagnostics stream.
//
// Ported in architecture from Crush (FSL-1.1-MIT) on top of
// charmbracelet/x/powernap (MIT). v1 ships the built-in server list
// (gopls for Go when the binary can be found); config-file server
// definitions are a documented follow-up.
package lsp

import (
	"os"
	"os/exec"
	"path/filepath"
)

// ServerConfig describes one language server.
type ServerConfig struct {
	// Name is the display/log identity; defaults to Command when empty.
	Name string
	// Command is the server executable (already resolved to a path when
	// it came from DefaultServers).
	Command string
	Args    []string
	Env     map[string]string
	// FileTypes are extensions without the dot: "go", "rs", "py".
	FileTypes []string
	// RootMarkers are files or directories that mark the project root;
	// discovery walks up from the file being inspected.
	RootMarkers []string
	// InitOptions and Options are passed through to the server at
	// initialization (LSP initOptions / settings).
	InitOptions map[string]any
	Options     map[string]any
	// Timeout is the initialization timeout in seconds (default 30).
	Timeout int
	// Disabled skips the server entirely.
	Disabled bool
}

func (s ServerConfig) displayName() string {
	if s.Name != "" {
		return s.Name
	}
	return s.Command
}

// DefaultServers returns the built-in server list. Today that is gopls
// for Go, found on PATH or under the user's GOPATH/bin (~/go/bin is not
// always on PATH). A server whose binary cannot be found is simply
// absent — no error, no retry churn.
func DefaultServers() []ServerConfig {
	var servers []ServerConfig
	if cmd := findServer("gopls"); cmd != "" {
		servers = append(servers, ServerConfig{
			Name:        "gopls",
			Command:     cmd,
			FileTypes:   []string{"go"},
			RootMarkers: []string{"go.mod", "go.work"},
		})
	}
	return servers
}

// findServer locates an executable on PATH, then under the user's
// go/bin (the common "installed but not on PATH" case).
func findServer(name string) string {
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	candidate := filepath.Join(home, "go", "bin", name)
	if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
		return candidate
	}
	return ""
}
