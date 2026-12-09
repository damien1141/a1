// Package artifacts persists oversized tool results so the model can
// retrieve them later — ZCode's tool-result settlement idea, in Go.
//
// The executor's context cap (internal/agent/toolresult_cap.go) keeps a
// preview (the tail) and names what was dropped. Before that, "dropped"
// meant gone from the model's reach: the full result lived only in the
// display transcript. Here it is written to ~/.a1/artifacts, the truncation
// marker names the path, and the read gate exempts the directory so the
// model can pull the whole thing back with its own read tool.
//
// The store is deliberately dumb: flat files, a total-size cap with
// oldest-first eviction, no dedup, no retention policy beyond the cap.
// Artifacts are reproducible-ish scratch — a build log or a test run can be
// re-run — not data. Losing one costs a re-run, never a wrong answer.
package artifacts

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// maxTotalBytes caps the whole store. Writes evict oldest-first until the
// new artifact fits (or the store is empty). A variable, not a const, so
// tests can shrink it.
var maxTotalBytes int64 = 256 << 20 // 256 MiB

// Dir returns the artifacts directory, creating it if needed.
func Dir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, ".a1", "artifacts")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, nil
}

// IsArtifactPath reports whether p lives under the artifacts directory.
// The read gate uses it to exempt saved tool results from the
// workspace-only-reads rule: the model wrote nothing here, it is being
// handed back what the harness itself stored.
func IsArtifactPath(p string) bool {
	home, err := os.UserHomeDir()
	if err != nil {
		return false
	}
	dir := filepath.Clean(filepath.Join(home, ".a1", "artifacts"))
	abs, err := filepath.Abs(p)
	if err != nil {
		return false
	}
	abs = filepath.Clean(abs)
	return abs == dir || strings.HasPrefix(abs, dir+string(filepath.Separator))
}

// Save writes content to the store and returns the absolute path. The file
// name carries a nanosecond timestamp (eviction order) and a content-hash
// prefix (provenance). Eviction is oldest-first against maxTotalBytes.
func Save(content string) (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(content))
	name := fmt.Sprintf("%d-%s.txt", time.Now().UnixNano(), hex.EncodeToString(sum[:4]))
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		return "", err
	}
	evict(dir)
	return path, nil
}

// evict removes oldest artifacts until the store fits maxTotalBytes. The
// newest write always survives, even when it alone exceeds the cap: the
// store must hold at least the artifact this call just saved, or Save
// would return a path to a file it deleted a moment ago.
func evict(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	type ent struct {
		name string
		size int64
		mod  time.Time
	}
	var (
		ents  []ent
		total int64
	)
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		ents = append(ents, ent{name: e.Name(), size: info.Size(), mod: info.ModTime()})
		total += info.Size()
	}
	if total <= maxTotalBytes {
		return
	}
	sort.Slice(ents, func(i, j int) bool {
		if ents[i].mod.Equal(ents[j].mod) {
			// Same-timestamp writes (fast loop in tests): names carry
			// nanosecond timestamps, so lexicographic order is write order.
			return ents[i].name < ents[j].name
		}
		return ents[i].mod.Before(ents[j].mod)
	})
	for i, e := range ents {
		if total <= maxTotalBytes {
			return
		}
		if i == len(ents)-1 {
			return // the newest write survives, even oversized
		}
		if os.Remove(filepath.Join(dir, e.name)) == nil {
			total -= e.size
		}
	}
}
