package lint

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResidueDetection(t *testing.T) {
	residues := DefaultResidues()
	scans := DefaultRoleScans()

	// The wrong DEL glyph is residue...
	v := ScanFile("doc.md", "the delete char is ␐ here", residues, scans)
	assert.Len(t, v, 1)
	assert.Contains(t, v[0].Rule, "residue")
	assert.Contains(t, v[0].Rule, "␐")

	// ...but the correction note that quotes it is exempt.
	v = ScanFile("doc.md", "corrected: U+2421 is SYMBOL FOR DELETE ␡, not ␐)", residues, scans)
	assert.Empty(t, v, "the correction note must not flag as residue")

	// The byte-overflow formula is residue.
	v = ScanFile("doc.md", "compute it as 0x2400 + c for each char", residues, scans)
	assert.Len(t, v, 1)
	assert.Contains(t, v[0].Rule, "0x2400")

	// Clean text flags nothing.
	v = ScanFile("doc.md", "the delete character is ␡ (U+2421); the formula is rune(c) + 0x2400", residues, scans)
	assert.Empty(t, v)
}

func TestRoleScanWindows(t *testing.T) {
	residues := DefaultResidues()
	scans := DefaultRoleScans()

	// JEV near decision-loosening language is a wrong-role usage.
	v := ScanFile("doc.md", "the JEV step will loosen the gate when uncertain", residues, scans)
	assert.Len(t, v, 1)
	assert.Contains(t, v[0].Rule, "JEV")

	// JEV near legitimate config language is fine.
	v = ScanFile("doc.md", "jev.timeout_sec overrides both directions so fast hardware can lower it", residues, scans)
	assert.Empty(t, v, "config overrides are not decision-loosening")

	// A classifier that authorizes is a wrong-role usage.
	v = ScanFile("doc.md", "the read-only classifier authorizes safe commands", residues, scans)
	assert.Len(t, v, 1)
	assert.Contains(t, v[0].Rule, "classifier")

	// A classifier that detects is fine.
	v = ScanFile("doc.md", "the read-only classifier detects commands that can only read", residues, scans)
	assert.Empty(t, v)
}

func TestScanPathsOnTempFiles(t *testing.T) {
	dir := t.TempDir()
	dirty := filepath.Join(dir, "DIRTY.md")
	require.NoError(t, os.WriteFile(dirty, []byte("old formula: 0x2400 + c\n"), 0o600))
	clean := filepath.Join(dir, "CLEAN.md")
	require.NoError(t, os.WriteFile(clean, []byte("all good here\n"), 0o600))

	v, err := ScanPaths([]string{dirty, clean})
	require.NoError(t, err)
	require.Len(t, v, 1)
	assert.Equal(t, dirty, v[0].File)
	assert.Equal(t, 1, v[0].Line)

	_, err = ScanPaths([]string{filepath.Join(dir, "missing.md")})
	assert.Error(t, err)
}

func TestDefaultMarkdownPaths(t *testing.T) {
	// The repo root has the audit surface; the function must find at
	// least CHANGELOG.md and TODO.md without flagging anything odd.
	paths := DefaultMarkdownPaths("../..")
	found := map[string]bool{}
	for _, p := range paths {
		found[filepath.Base(p)] = true
	}
	assert.True(t, found["CHANGELOG.md"], "CHANGELOG.md must be in the lint surface")
	assert.True(t, found["TODO.md"], "TODO.md must be in the lint surface")
}
