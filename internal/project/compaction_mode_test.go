package project

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestCompactionMode_RoundTripsThroughYAML pins the resolver against the real
// decode path, including the quoted form yaml emits for "off" — a YAML 1.1
// boolean keyword. Getting this wrong would silently turn a user's explicit
// "off" into the default.
func TestCompactionMode_RoundTripsThroughYAML(t *testing.T) {
	cases := map[string]string{
		"mode: \"off\"\n": "off",
		"mode: off\n":     "off",
		"mode: llm\n":     "llm",
		"mode: jev\n":     "jev",
		"mode: LLM\n":     "llm", // case-insensitive
		"":                "jev", // absent ⇒ default
	}
	for snippet, want := range cases {
		dir := t.TempDir()
		path := filepath.Join(dir, "config.yaml")
		body := "models:\n  - name: m\n    api_key: k\n"
		if snippet != "" {
			body += "compaction:\n  " + snippet
		}
		require.NoError(t, os.WriteFile(path, []byte(body), 0o644))

		cfg, err := parseConfigFile(path)
		require.NoError(t, err)
		assert.Equal(t, want, cfg.Compaction.ResolvedMode(),
			"snippet %q must resolve to %q", snippet, want)
	}
}
