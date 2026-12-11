package mcp

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const envDisable = "A1_MCP"

// envRef matches ${VAR} / ${VAR:-default} env references in config strings.
var envRef = regexp.MustCompile(`\$\{[^}]+\}`)

// ServerConfig describes one MCP server.
type ServerConfig struct {
	Transport string            `json:"transport,omitempty"` // "stdio" (default) | "http"
	Command   []string          `json:"command,omitempty"`
	Args      []string          `json:"args,omitempty"`
	Env       map[string]string `json:"env,omitempty"`
	URL       string            `json:"url,omitempty"`     // http transport
	Headers   map[string]string `json:"headers,omitempty"` // http transport
}

// fileShape is the on-disk JSON document.
type fileShape struct {
	Servers map[string]ServerConfig `json:"servers"`
}

// Disabled reports whether A1_MCP=off.
func Disabled() bool {
	v := strings.TrimSpace(strings.ToLower(os.Getenv(envDisable)))
	return v == "0" || v == "false" || v == "off" || v == "no"
}

// ExpandEnv expands ${VAR} and ${VAR:-default} references in s, the same way
// claude-code expands env references in MCP configs. Unset variables keep
// their original ${…} text and are reported in the returned missing list.
func ExpandEnv(s string) (string, []string) {
	var missing []string
	out := envRef.ReplaceAllStringFunc(s, func(match string) string {
		body := match[2 : len(match)-1]
		name, def, hasDef := strings.Cut(body, ":-")
		if v, ok := os.LookupEnv(name); ok {
			return v
		}
		if hasDef {
			return def
		}
		missing = append(missing, name)
		return match
	})
	return out, missing
}

// expandServerConfig expands env references across every string field of cfg.
// Missing variables are collected; the affected strings keep their raw ${…}
// text so doctor can name them instead of failing obscurely at spawn time.
func expandServerConfig(cfg ServerConfig) (ServerConfig, []string) {
	var missing []string
	ex := func(s string) string {
		v, m := ExpandEnv(s)
		missing = append(missing, m...)
		return v
	}
	out := cfg
	if len(cfg.Command) > 0 {
		out.Command = make([]string, len(cfg.Command))
		for i, a := range cfg.Command {
			out.Command[i] = ex(a)
		}
	}
	if len(cfg.Args) > 0 {
		out.Args = make([]string, len(cfg.Args))
		for i, a := range cfg.Args {
			out.Args[i] = ex(a)
		}
	}
	out.URL = ex(cfg.URL)
	if len(cfg.Headers) > 0 {
		out.Headers = make(map[string]string, len(cfg.Headers))
		for k, v := range cfg.Headers {
			out.Headers[ex(k)] = ex(v)
		}
	}
	if len(cfg.Env) > 0 {
		out.Env = make(map[string]string, len(cfg.Env))
		for k, v := range cfg.Env {
			out.Env[k] = ex(v)
		}
	}
	return out, missing
}

// UserConfigPath returns ~/.a1/mcp.json.
func UserConfigPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".a1", "mcp.json"), nil
}

// LogDir returns ~/.a1/logs/mcp (or A1_MCP_LOG_DIR if set).
func LogDir() (string, error) {
	if override := strings.TrimSpace(os.Getenv("A1_MCP_LOG_DIR")); override != "" {
		//nolint:gosec // G703: A1_MCP_LOG_DIR is an explicit user override
		if err := os.MkdirAll(override, 0o755); err != nil {
			return "", err
		}
		return override, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, ".a1", "logs", "mcp")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, nil
}

// Load merges ~/.a1/mcp.json with the project config at projectConfigPath
// (project overrides same name). Missing files yield an empty map without error.
func Load(projectConfigPath string) (map[string]ServerConfig, error) {
	servers := map[string]ServerConfig{}
	userPath, err := UserConfigPath()
	if err != nil {
		return nil, err
	}
	if err := mergeFile(userPath, servers); err != nil {
		return nil, err
	}
	if err := mergeFile(projectConfigPath, servers); err != nil {
		return nil, err
	}
	return servers, nil
}

func mergeFile(path string, into map[string]ServerConfig) error {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("read mcp config %s: %w", path, err)
	}
	var doc fileShape
	if err := json.Unmarshal(data, &doc); err != nil {
		return fmt.Errorf("parse mcp config %s: %w", path, err)
	}
	maps.Copy(into, doc.Servers)
	return nil
}

// SaveUser writes servers to ~/.a1/mcp.json.
func SaveUser(servers map[string]ServerConfig) error {
	path, err := UserConfigPath()
	if err != nil {
		return err
	}
	return saveFile(path, servers)
}

// AddServer upserts one server in the user config (keeps other user servers;
// does not rewrite project-only entries into the user file).
func AddServer(name string, cfg ServerConfig) error {
	path, err := UserConfigPath()
	if err != nil {
		return err
	}
	return UpsertServer(path, name, cfg)
}

// UpsertServer upserts one server into the config file at path, keeping the
// other entries of that file. Used for both scopes: the user file and the
// project file are the same JSON shape.
func UpsertServer(path, name string, cfg ServerConfig) error {
	servers := map[string]ServerConfig{}
	if err := mergeFile(path, servers); err != nil {
		return err
	}
	servers[name] = cfg
	return saveFile(path, servers)
}

// RemoveServer deletes a server from the user config.
func RemoveServer(name string) (bool, error) {
	path, err := UserConfigPath()
	if err != nil {
		return false, err
	}
	return DeleteServerFrom(path, name)
}

// DeleteServerFrom removes a server from the config file at path. It reports
// whether the server existed there.
func DeleteServerFrom(path, name string) (bool, error) {
	servers := map[string]ServerConfig{}
	if err := mergeFile(path, servers); err != nil {
		return false, err
	}
	if _, ok := servers[name]; !ok {
		return false, nil
	}
	delete(servers, name)
	return true, saveFile(path, servers)
}

// saveFile writes servers as the mcp.json document at path.
func saveFile(path string, servers map[string]ServerConfig) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if servers == nil {
		servers = map[string]ServerConfig{}
	}
	data, err := json.MarshalIndent(fileShape{Servers: servers}, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644) //nolint:gosec // G306: mcp.json is meant to be user-readable
}

// CmdLine returns the full argv for spawning the server.
func (c ServerConfig) CmdLine() ([]string, error) {
	if len(c.Command) == 0 {
		return nil, errors.New("empty command")
	}
	out := append([]string{}, c.Command...)
	out = append(out, c.Args...)
	return out, nil
}

// IsStdio reports whether this server uses stdio (default).
func (c ServerConfig) IsStdio() bool {
	t := strings.TrimSpace(strings.ToLower(c.Transport))
	return t == "" || t == "stdio"
}

// IsHTTP reports whether this server uses HTTP transport.
func (c ServerConfig) IsHTTP() bool {
	t := strings.TrimSpace(strings.ToLower(c.Transport))
	return t == "http" || t == "streamable-http" || t == "sse"
}
