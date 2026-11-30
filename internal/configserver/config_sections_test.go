package configserver_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const sectionsBase = `models:
  - name: gpt-4o
    api_key: sk-test
    base_url: http://localhost:8080
    default: true
`

// TestConfigSections_CarryOnOmit_Negative is the systematic guard: EVERY section
// the editor knows about must survive a save whose payload omits it.
//
// This has been a real data-loss bug four separate times during the context pass
// (search, learning, usage key, agents pool) — each one discovered only because a
// test happened to cover that section. This table makes the next one impossible to
// miss rather than lucky.
func TestConfigSections_CarryOnOmit_Negative(t *testing.T) {
	sections := map[string]string{
		"search":     "search:\n  searxng_url: http://127.0.0.1:8888\n",
		"learning":   "learning:\n  enabled: true\n",
		"usage":      "usage:\n  provider: nano-gpt\n  api_key: sk-usage\n",
		"compaction": "compaction:\n  mode: llm\n",
		"memory":     "memory:\n  extractor: consolidation\n",
		"matrix":     "matrix:\n  homeserver: https://m.example.org\n  room: \"!r:m.example.org\"\n",
		"stoat":      "stoat:\n  token: sk-stoat\n  channel: ch-1\n",
		"discord":    "discord:\n  token: sk-discord\n  channel: ch-2\n",
		"agents":     "agents:\n  models:\n    candidates:\n      explore: [gpt-4o]\n",
	}

	for name, block := range sections {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "config.yaml")
			require.NoError(t, os.WriteFile(path, []byte(sectionsBase+block), 0o644))

			// Payload carries models only — the section rides on the file.
			postConfig(t, path, map[string]any{
				"models": []map[string]any{
					{"name": "gpt-4o", "apiKey": "sk-test", "default": true},
				},
			})

			out, err := os.ReadFile(path)
			require.NoError(t, err)
			assert.Contains(t, string(out), name+":",
				"the %s section must survive a save that omits it", name)
		})
	}
}
