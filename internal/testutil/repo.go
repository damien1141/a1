// Package testutil provides small helpers shared across _test files. It is
// imported only by tests, so nothing here ships in the binary.
package testutil

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// NonRepoDir returns a freshly created directory that is guaranteed to sit
// outside any git repository, registering cleanup on t.
//
// t.TempDir() cannot back an outside-repo assertion: it follows go test's
// working directory, which lands inside the repo whenever GOTMPDIR is inside
// the repo (the common case under a noexec /tmp). Git detection walks up from
// the path it is given, so an inside-repo temp dir finds the repo and the
// "not a git repository" / "no branch" assertions fail. NonRepoDir creates
// the directory under the repo root's parent when the working dir is inside a
// repo, so the result is outside the repo regardless of GOTMPDIR.
func NonRepoDir(t *testing.T) string {
	t.Helper()
	base := os.TempDir()
	if wd, err := os.Getwd(); err == nil {
		if root := gitRoot(wd); root != "" {
			base = filepath.Dir(root)
		}
	}
	dir, err := os.MkdirTemp(base, "a1-nonrepo-")
	if err != nil {
		t.Fatalf("testutil.NonRepoDir: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

// ExecDir returns a freshly created temporary directory that sits on an
// exec-able filesystem, registering cleanup on t. Under a noexec /tmp
// (hardened distros such as Artix with a tmpfs /tmp) t.TempDir() cannot host
// binaries a test needs to build and run — the kernel refuses to exec them
// ("fork/exec /tmp/.../X: permission denied"). ExecDir probes candidate bases
// and returns the first one that will actually run a file, so tests that
// materialize and execute throwaway binaries keep working regardless of the
// mount options on the default temp filesystem.
func ExecDir(t *testing.T) string {
	t.Helper()
	var bases []string
	bases = append(bases, os.TempDir()) // fast path: TMPDIR when it is exec-able
	if wd, err := os.Getwd(); err == nil {
		if root := gitRoot(wd); root != "" {
			bases = append(bases, filepath.Dir(root)) // repo parent, outside the repo
		}
	}
	if gotmp := os.Getenv("GOTMPDIR"); gotmp != "" {
		bases = append(bases, gotmp)
	}
	if exe, err := os.Executable(); err == nil {
		bases = append(bases, filepath.Dir(exe)) // the test binary's own tree
	}
	for _, base := range bases {
		if dir, err := execDirProbe(base); err == nil {
			t.Cleanup(func() { _ = os.RemoveAll(dir) })
			return dir
		}
	}
	t.Fatalf("testutil.ExecDir: no exec-able temp base found")
	return ""
}

// execDirProbe creates a directory under base, drops a tiny executable in it,
// and confirms the kernel will run it. It keeps the directory on success and
// removes it (returning the error) when base cannot exec.
func execDirProbe(base string) (string, error) {
	dir, err := os.MkdirTemp(base, "a1-exec-")
	if err != nil {
		return "", err
	}
	bin := filepath.Join(dir, "probe")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nexit 0\n"), 0o644); err != nil {
		os.RemoveAll(dir)
		return "", err
	}
	if err := os.Chmod(bin, 0o755); err != nil {
		os.RemoveAll(dir)
		return "", err
	}
	if err := exec.Command(bin).Run(); err != nil {
		os.RemoveAll(dir)
		return "", err
	}
	_ = os.Remove(bin)
	return dir, nil
}

// gitRoot walks up from start toward the filesystem root looking for a .git
// entry; it returns "" when none is found.
func gitRoot(start string) string {
	dir := start
	for {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}
