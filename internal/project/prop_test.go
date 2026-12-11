package project

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	rapid "pgregory.net/rapid"
)

// Property: ProjectDirName is total, deterministic, and always produces a
// single filesystem-safe path component — no separators can escape the
// encoding, whatever the cwd contains.
func TestProjectDirNameIsSafeComponent(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		cwd := rapid.String().Draw(t, "cwd")
		name := ProjectDirName(cwd)
		assert.NotEmpty(t, name)
		for _, r := range name {
			assert.False(t, r == '/' || r == '\\' || r == '\x00' || r < 0x20 || r == 0x7f,
				"path %q must be one filesystem-safe path component", name)
		}
		// Deterministic: same input, same output.
		assert.Equal(t, name, ProjectDirName(cwd))
		// It is a legal child of any base directory.
		joined := ProjectSessionDir("/base", cwd)
		assert.Equal(t, filepath.Join("/base", name), joined)
	})
}

func TestProjectDirNameKnownShapes(t *testing.T) {
	assert.Equal(t, "--unknown--", ProjectDirName("."))
	assert.Equal(t, "--unknown--", ProjectDirName(""))
	assert.Equal(t, "--unknown--", ProjectDirName("/"))
	assert.Equal(t, "--home-damien-proj--", ProjectDirName("/home/damien/proj"))
}

// Property: distinct normalized absolute paths do not collide, except for the
// documented lossy separators (/: and \ all fold to '-'). Within one platform's
// native separator, two distinct cleaned paths must map to distinct names —
// otherwise two projects silently share a session directory.
func TestProjectDirNameDistinctPathsDoNotCollide(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		a := rapid.StringMatching(`[a-z][a-z0-9]{0,8}`).Draw(t, "a")
		b := rapid.StringMatching(`[a-z][a-z0-9]{0,8}`).Draw(t, "b")
		ra, rb := rapid.StringMatching(`[a-z]{1,6}`).Draw(t, "ra"), rapid.StringMatching(`[a-z]{1,6}`).Draw(t, "rb")
		pathA := "/" + a + "/" + ra
		pathB := "/" + b + "/" + rb
		if filepath.Clean(pathA) == filepath.Clean(pathB) {
			return
		}
		assert.NotEqual(t, ProjectDirName(pathA), ProjectDirName(pathB),
			"distinct paths %q and %q must not share a session dir", pathA, pathB)
	})
}
