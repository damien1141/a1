package agent

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCheckAdviceGoRoot(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "go.mod"), []byte("module x\n"), 0o644))
	assert.Equal(t, "go build ./..., go vet ./..., go test ./...", checkAdviceForPaths(root, nil))
}

func TestCheckAdviceJsViaChangedPath(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "go.mod"), []byte("module x\n"), 0o644))
	web := filepath.Join(root, "web")
	require.NoError(t, os.MkdirAll(web, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(web, "package.json"), []byte("{}"), 0o644))
	// A changed file under web/ probes web/ too: both ecosystems answer.
	adv := checkAdviceForPaths(root, []string{filepath.Join(web, "src", "App.tsx")})
	assert.Contains(t, adv, "go build")
	assert.Contains(t, adv, "tsc --noEmit")
}

func TestCheckAdviceRustPython(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "Cargo.toml"), []byte("[package]"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(root, "pyproject.toml"), []byte(""), 0o644))
	adv := checkAdviceForPaths(root, nil)
	assert.Contains(t, adv, "cargo test")
	assert.Contains(t, adv, "pytest")
}

func TestCheckAdviceGeneric(t *testing.T) {
	root := t.TempDir()
	assert.Equal(t, genericCheckAdvice, checkAdviceForPaths(root, nil))
	assert.Equal(t, genericCheckAdvice, checkAdviceForPaths("", nil))
}

func TestCheckAdviceRelativePathResolvedAgainstRoot(t *testing.T) {
	root := t.TempDir()
	web := filepath.Join(root, "web")
	require.NoError(t, os.MkdirAll(web, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(web, "package.json"), []byte("{}"), 0o644))
	adv := checkAdviceForPaths(root, []string{"web/src/App.tsx"})
	assert.Contains(t, adv, "tsc --noEmit")
}
