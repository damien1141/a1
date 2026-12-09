package artifacts

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// withHome points os.UserHomeDir at a temp dir for the duration of the test.
func withHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	return home
}

func TestSaveWritesContentAndReturnsPath(t *testing.T) {
	home := withHome(t)

	path, err := Save("line one\nline two\nFAIL everything\n")
	require.NoError(t, err)

	got, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "line one\nline two\nFAIL everything\n", string(got))

	// The path lives under ~/.a1/artifacts and IsArtifactPath agrees.
	dir := filepath.Join(home, ".a1", "artifacts")
	assert.True(t, strings.HasPrefix(path, dir), "artifact lives in the store: %s", path)
	assert.True(t, IsArtifactPath(path))
}

func TestIsArtifactPathBoundaries(t *testing.T) {
	home := withHome(t)
	dir := filepath.Join(home, ".a1", "artifacts")
	require.NoError(t, os.MkdirAll(dir, 0o755))

	assert.True(t, IsArtifactPath(filepath.Join(dir, "123-abc.txt")))
	assert.True(t, IsArtifactPath(dir), "the directory itself counts")
	assert.True(t, IsArtifactPath(filepath.Join(dir, "nested", "x.txt")))

	// Lookalikes are NOT artifacts: a prefix match on the string alone would
	// let ~/.a1/artifacts-evil/x.txt slip through the read exemption.
	assert.False(t, IsArtifactPath(home+"/.a1/artifacts-evil/x.txt"))
	assert.False(t, IsArtifactPath(filepath.Join(home, ".a1", "config.yaml")))
	assert.False(t, IsArtifactPath("/tmp/x.txt"))

	// Relative paths resolve against cwd, so they are judged as written.
	rel, err := filepath.Rel(dir, filepath.Join(dir, "123-abc.txt"))
	require.NoError(t, err)
	_ = rel // relative form is cwd-dependent; the gate passes absolute paths
}

func TestSaveEvictsOldestOverCap(t *testing.T) {
	withHome(t)
	orig := maxTotalBytes
	maxTotalBytes = 300
	t.Cleanup(func() { maxTotalBytes = orig })

	first, err := Save(strings.Repeat("a", 200))
	require.NoError(t, err)
	second, err := Save(strings.Repeat("b", 200))
	require.NoError(t, err)
	// 400 bytes > 300 cap: the oldest (first) must be gone, the newest kept.
	_, err = os.Stat(first)
	assert.True(t, os.IsNotExist(err), "oldest artifact evicted")
	_, err = os.Stat(second)
	assert.NoError(t, err, "newest artifact kept")

	got, err := os.ReadFile(second)
	require.NoError(t, err)
	assert.Equal(t, strings.Repeat("b", 200), string(got), "kept artifact is intact")
}

func TestSaveUnderCapKeepsEverything(t *testing.T) {
	withHome(t)
	orig := maxTotalBytes
	maxTotalBytes = 10_000
	t.Cleanup(func() { maxTotalBytes = orig })

	var paths []string
	for i := 0; i < 5; i++ {
		p, err := Save(strings.Repeat("x", 100))
		require.NoError(t, err)
		paths = append(paths, p)
	}
	for _, p := range paths {
		_, err := os.Stat(p)
		assert.NoError(t, err, "under cap nothing is evicted: %s", p)
	}
}
