package project

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSchemaIsDeterministic(t *testing.T) {
	a, err := GenerateConfigSchema()
	require.NoError(t, err)
	b, err := GenerateConfigSchema()
	require.NoError(t, err)
	assert.Equal(t, string(a), string(b), "generation must be byte-stable")
}

// TestSchemaMatchesCommittedFile is the drift guard: schema.json must
// equal a fresh generation, so config struct changes cannot silently
// stale the published schema.
func TestSchemaMatchesCommittedFile(t *testing.T) {
	generated, err := GenerateConfigSchema()
	require.NoError(t, err)
	committed, err := os.ReadFile(filepath.Join("..", "..", "schema.json"))
	if os.IsNotExist(err) {
		t.Skip("schema.json not generated yet — run: make gen-schema")
	}
	require.NoError(t, err)
	assert.Equal(t, string(generated), string(committed),
		"schema.json is stale — run: make gen-schema")
}

func TestSchemaShape(t *testing.T) {
	b, err := GenerateConfigSchema()
	require.NoError(t, err)
	var schema map[string]any
	require.NoError(t, json.Unmarshal(b, &schema))

	props, ok := schema["properties"].(map[string]any)
	require.True(t, ok, "top-level properties missing")
	for _, key := range []string{"models", "permissions", "agents", "compaction", "memory", "tools", "schedules"} {
		assert.Contains(t, props, key, "top-level config key %q missing from schema", key)
	}

	// Nested decoding: permissions must be an inlined object with its
	// own properties (pointer fields unwrap, tags map through).
	perms, ok := props["permissions"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "object", perms["type"])
	permProps := perms["properties"].(map[string]any)
	assert.Contains(t, permProps, "mode")
	// The file format nests bash lists under permissions.bash (the
	// decoder maps them onto Policy.BashAllow/BashDeny).
	bash := permProps["bash"].(map[string]any)
	assert.Equal(t, "object", bash["type"])
	allow := bash["properties"].(map[string]any)["allow"].(map[string]any)
	assert.Equal(t, "array", allow["type"])
	assert.Equal(t, "string", allow["items"].(map[string]any)["type"])

	// Arrays must carry item schemas.
	models := props["models"].(map[string]any)
	assert.Equal(t, "array", models["type"])
	assert.Contains(t, models, "items")

	// Nothing is required: every key is optional by design.
	assert.NotContains(t, schema, "required")
}
