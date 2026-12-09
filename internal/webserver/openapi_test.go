package webserver

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// doc/openapi.json is pinned to the route table by this test: every
// registered "METHOD /api…" route must have a spec entry, and every spec
// path must be registered in code. Adding a route without documenting it
// (or vice versa) fails here — the spec cannot drift from the mux.
//
// The scrape uses the same loose pattern as the spec generator: any quoted
// "METHOD /api…" string in a non-test webserver file counts as a route.
// A quoted mention inside a comment is counted too; if one ever shows up,
// the fix is to reword the comment, not to weaken the pattern.

var openAPIRoutePattern = regexp.MustCompile(`"([A-Z]+) (/api[^"]*)"`)

type openAPIPathObject map[string]any

type openAPISpec struct {
	Paths map[string]openAPIPathObject `json:"paths"`
}

// scrapeRoutes collects the registered API surface from the package
// sources: path -> set of methods.
func scrapeRoutes(t *testing.T) map[string]map[string]bool {
	t.Helper()
	files, err := filepath.Glob("*.go")
	require.NoError(t, err)
	routes := map[string]map[string]bool{}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		require.NoError(t, err)
		for _, m := range openAPIRoutePattern.FindAllStringSubmatch(string(src), -1) {
			method, path := strings.ToLower(m[1]), m[2]
			if routes[path] == nil {
				routes[path] = map[string]bool{}
			}
			routes[path][method] = true
		}
	}
	require.NotEmpty(t, routes, "scrape found no routes — pattern or layout changed?")
	return routes
}

func TestOpenAPISpecMatchesRouteTable(t *testing.T) {
	scraped := scrapeRoutes(t)

	specData, err := os.ReadFile("../../doc/openapi.json")
	require.NoError(t, err, "doc/openapi.json must exist")
	var spec openAPISpec
	require.NoError(t, json.Unmarshal(specData, &spec))
	require.NotEmpty(t, spec.Paths, "spec has no paths")

	// Direction 1: every registered route is documented.
	for path, methods := range scraped {
		specPath, ok := spec.Paths[path]
		if !ok {
			t.Errorf("route registered in code but missing from doc/openapi.json: %v", methods)
			continue
		}
		for method := range methods {
			if _, ok := specPath[method]; !ok {
				t.Errorf("%s %s missing from doc/openapi.json", strings.ToUpper(method), path)
			}
		}
	}

	// Direction 2: every documented path is registered in code (no
	// phantom endpoints). Non-method keys inside a path object (if any
	// are ever added: parameters, servers, …) are skipped.
	for path, specPath := range spec.Paths {
		codeMethods, ok := scraped[path]
		if !ok {
			t.Errorf("doc/openapi.json documents %s but no route is registered in code", path)
			continue
		}
		for key := range specPath {
			if len(key) != 3 && len(key) != 4 && len(key) != 5 && len(key) != 6 && len(key) != 7 {
				continue // not a method-shaped key
			}
			switch key {
			case "get", "post", "put", "delete", "patch", "head", "options":
				if !codeMethods[key] {
					t.Errorf("doc/openapi.json documents %s %s but no such route is registered", strings.ToUpper(key), path)
				}
			}
		}
	}
}

// TestOpenAPISpecCoreSchemas pins the schemas the typed client depends
// on: a renamed or dropped field here is a client break, and the pin
// forces the spec edit to be deliberate.
func TestOpenAPISpecCoreSchemas(t *testing.T) {
	specData, err := os.ReadFile("../../doc/openapi.json")
	require.NoError(t, err)
	var spec struct {
		Components struct {
			Schemas map[string]map[string]any `json:"schemas"`
		} `json:"components"`
	}
	require.NoError(t, json.Unmarshal(specData, &spec))

	pinned := map[string][]string{
		"PromptRequest":   {"sessionId", "prompt"},
		"SessionMeta":     {"id", "preview", "mtime"},
		"TranscriptData":  {"sessionId", "messages"},
		"ServerEvent":     {"kind", "sessionId"},
		"StatePayload":    {"model", "mode", "branch"},
		"Persona":         {"id", "name", "tagline", "emoji", "prompt"},
		"ModelInfo":       {"name", "contextWindow", "default"},
		"ModelInfoList":   {"models"},
		"ToolRun":         {"toolUseId", "name", "status", "output", "error"},
		"Source":          {"rank", "url", "title", "host", "snippet"},
		"ToastPayload":    {"level", "message"},
		"TranscriptEntry": {"role", "text"},
	}
	for name, fields := range pinned {
		schema, ok := spec.Components.Schemas[name]
		if !ok {
			t.Errorf("schema %q missing from spec", name)
			continue
		}
		props, _ := schema["properties"].(map[string]any)
		if props == nil {
			t.Errorf("schema %q has no properties", name)
			continue
		}
		for _, field := range fields {
			if _, ok := props[field]; !ok {
				t.Errorf("schema %q lost field %q (client break?)", name, field)
			}
		}
	}
}
