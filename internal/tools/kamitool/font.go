package kamitool

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// FontDir is where HarmonyOS Sans TTF files are cached (~/.a1/fonts/).
// The font is downloaded on first use, not bundled — the license permits
// free use of works created with the font, but prohibits redistributing
// the font files standalone.
var (
	fontDir     string
	fontDirOnce sync.Once
	fontDirErr  error
)

// getFontDir returns the cache directory path for HarmonyOS Sans TTF
// files. Deliberately does NOT create it: nothing in the process writes
// there (the font is installed by the user or dropped in by hand), and a
// missing directory reads as "no cached font" — every stat below fails and
// the CSS stack falls back. Pre-creating it only left an empty ~/.a1/fonts
// behind on every document render.
func getFontDir() (string, error) {
	fontDirOnce.Do(func() {
		home, err := os.UserHomeDir()
		if err != nil {
			fontDirErr = err
			return
		}
		fontDir = filepath.Join(home, ".a1", "fonts")
	})
	return fontDir, fontDirErr
}

// fontFaceCSS returns @font-face declarations for HarmonyOS Sans
// weights. The TTF files are expected in the font dir. If a file is
// missing, the @font-face is skipped and the browser falls back to
// the next font in the CSS stack (Noto Sans → Segoe UI → sans-serif).
//
// For the first version, the font files are not auto-downloaded —
// the user installs HarmonyOS Sans from Huawei's developer site and
// it's picked up as a system font. The @font-face declarations here
// provide a local file:// fallback for when the font is cached in
// ~/.a1/fonts/.
func fontFaceCSS() string {
	dir, err := getFontDir()
	if err != nil {
		return ""
	}
	var sb string
	weights := []struct {
		file   string
		weight string
	}{
		{"HarmonyOS_Sans_Regular.ttf", "400"},
		{"HarmonyOS_Sans_Medium.ttf", "500"},
		{"HarmonyOS_Sans_Bold.ttf", "700"},
		{"HarmonyOS_Sans_Light.ttf", "300"},
	}
	for _, w := range weights {
		path := filepath.Join(dir, w.file)
		if _, err := os.Stat(path); err != nil {
			continue
		}
		sb += fmt.Sprintf(
			`@font-face { font-family: 'HarmonyOS Sans'; src: url('file://%s') format('truetype'); font-weight: %s; font-display: swap; }`,
			path, w.weight,
		) + "\n"
	}
	return sb
}
