package persona

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

// Per-directory persona memory: which persona was last used in which
// working directory, so loading into a directory brings back (or at
// least reveals) the persona you were talking to — the girlfriend
// stays in her directory, the workhorse in his.
//
// The global registry's Active field remains the fallback for
// directories with no record of their own; precedence is
// per-directory > global > default.

// dirActiveFile is the per-directory record, alongside the registry in
// the personas directory.
const dirActiveFile = "dir-active.json"

var (
	dirActiveMu        sync.Mutex
	dirActiveCache     map[string]string
	dirActiveCachePath string
)

// DirActiveGet returns the persona last used in dir, if any.
func (s *Store) DirActiveGet(dir string) (string, bool) {
	dirActiveMu.Lock()
	defer dirActiveMu.Unlock()
	if err := s.loadDirActiveLocked(); err != nil {
		return "", false
	}
	id, ok := dirActiveCache[dir]
	return id, ok && id != ""
}

// DirActiveSet records dir's persona. Best-effort by contract: a failed
// write is logged by the caller, never fatal — the persona switch
// itself already succeeded.
func (s *Store) DirActiveSet(dir, id string) error {
	dirActiveMu.Lock()
	defer dirActiveMu.Unlock()
	if err := s.loadDirActiveLocked(); err != nil {
		return err
	}
	dirActiveCache[dir] = id
	data, err := json.MarshalIndent(dirActiveCache, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.dirActivePath() + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.dirActivePath())
}

func (s *Store) dirActivePath() string {
	return filepath.Join(s.root, dirActiveFile)
}

// loadDirActiveLocked reads the record file into the cache. A missing
// file is an empty record, not an error: the first switch in a
// directory has nothing to remember yet.
func (s *Store) loadDirActiveLocked() error {
	if dirActiveCache != nil && dirActiveCachePath == s.dirActivePath() {
		return nil
	}
	data, err := os.ReadFile(s.dirActivePath())
	if err != nil {
		if os.IsNotExist(err) {
			dirActiveCache = map[string]string{}
			dirActiveCachePath = s.dirActivePath()
			return nil
		}
		return err
	}
	var m map[string]string
	if err := json.Unmarshal(data, &m); err != nil {
		// A corrupt record falls back to empty rather than breaking
		// persona switching.
		m = map[string]string{}
	}
	dirActiveCache = m
	dirActiveCachePath = s.dirActivePath()
	return nil
}
