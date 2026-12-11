package project

import (
	"path/filepath"
	"strings"
)

// ProjectDirName returns a filesystem-safe directory name derived from cwd,
// ProjectDirName returns a filesystem-safe directory name derived from cwd:
//
//	--<cwd with leading path sep stripped and / \ : replaced by ->--
func ProjectDirName(cwd string) string {
	s := filepath.Clean(cwd)
	if s == "." {
		return "--unknown--"
	}
	if s != "" && (s[0] == '/' || s[0] == '\\') {
		s = s[1:]
	}
	var b strings.Builder
	b.Grow(len(s) + 4)
	for _, r := range s {
		switch {
		case r == '/' || r == '\\' || r == ':':
			b.WriteByte('-')
		case r < 0x20 || r == 0x7f:
			// Control characters cannot live in a path component on any
			// platform (NUL especially); fold them like separators.
			b.WriteByte('-')
		default:
			b.WriteRune(r)
		}
	}
	out := b.String()
	if out == "" {
		out = "unknown"
	}
	return "--" + out + "--"
}

// ProjectSessionDir is where jsonl session files for cwd live under baseDir
// (e.g. ~/.a1/session/--Users-me-proj--/).
func ProjectSessionDir(baseDir, cwd string) string {
	return filepath.Join(baseDir, ProjectDirName(cwd))
}
