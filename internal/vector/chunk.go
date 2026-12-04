package vector

import "strings"

// ChunkFile splits one file's text into chunks, choosing the strategy by file
// type: prose (Markdown, text, RST) splits on blank lines so a chunk is one
// passage under one heading, everything else keeps fixed line windows.
//
// The heading path is what makes a prose chunk citable: a reply can tag a line
// `[CHANGELOG.md § 0.9.0] …` instead of an opaque line range, which is the one
// idea worth taking from cogito-estella's sentence index. The text is unchanged
// — only the boundaries and the label differ.
func ChunkFile(path, text string, startLine, windowSize, stride int) []Chunk {
	if windowSize <= 0 {
		windowSize = 50
	}
	if stride <= 0 {
		stride = windowSize
	}
	if isProseFile(path) {
		return chunkProse(text, startLine, windowSize)
	}
	return ChunkText(text, startLine, windowSize, stride)
}

// chunkProse groups a prose file's lines into paragraphs separated by blank
// lines. A heading line is consumed as context for the paragraphs under it — it
// is the label, not a passage — and a paragraph longer than windowSize lines
// falls back to line windows so one huge block cannot become one unbounded
// chunk.
func chunkProse(text string, startLine, windowSize int) []Chunk {
	lines := splitLines(text)
	if len(lines) == 0 {
		return nil
	}
	heading := func(i int) string { return headingPath(lines, i) }
	var chunks []Chunk
	id := 1
	for i := 0; i < len(lines); {
		if strings.TrimSpace(lines[i]) == "" {
			i++
			continue
		}
		if _, _, ok := atxHeading(lines[i]); ok {
			// A heading applies to what follows until the next heading; it is
			// never a chunk of its own.
			i++
			continue
		}
		end := i
		for end < len(lines) && strings.TrimSpace(lines[end]) != "" {
			if _, _, ok := atxHeading(lines[end]); ok {
				break
			}
			end++
		}
		if end == i { // a heading immediately followed by another
			i++
			continue
		}
		body := strings.Join(lines[i:end], "\n")
		h := heading(i)
		if end-i > windowSize {
			for _, c := range ChunkText(body, startLine+i, windowSize, windowSize) {
				c.ID = id
				c.Heading = h
				chunks = append(chunks, c)
				id++
			}
		} else {
			chunks = append(chunks, Chunk{
				ID:        id,
				StartLine: startLine + i,
				EndLine:   startLine + end - 1,
				Text:      body,
				Heading:   h,
			})
			id++
		}
		i = end
	}
	return chunks
}

// isProseFile reports whether path holds prose rather than code. The test is the
// extension: prose is split on blank lines and carries a heading path, code is
// not.
func isProseFile(path string) bool {
	switch strings.ToLower(path) {
	case "readme", "changelog", "contributing", "license", "authors", "code_of_conduct":
		return true
	}
	switch strings.ToLower(ext(path)) {
	case ".md", ".markdown", ".txt", ".rst", ".adoc", ".org":
		return true
	}
	return false
}

// headingPath returns the §-joined heading trail in effect at line idx: every
// open ATX heading, outermost first. A line before any heading has no path.
func headingPath(lines []string, idx int) string {
	if idx < 0 || idx >= len(lines) {
		return ""
	}
	var trail []string
	for i := 0; i <= idx && i < len(lines); i++ {
		lvl, text, ok := atxHeading(lines[i])
		if !ok {
			continue
		}
		// A heading of level N closes every open heading of level >= N, so the
		// trail is the path to the innermost open heading, not a list of all of
		// them.
		for len(trail) >= lvl {
			trail = trail[:len(trail)-1]
		}
		trail = append(trail, text)
	}
	return strings.Join(trail, " § ")
}

// atxHeading parses "# Title" into (level, text, true). Deeper headings close
// shallower ones, which is what makes the trail a path rather than a list.
func atxHeading(line string) (int, string, bool) {
	s := strings.TrimSpace(line)
	if s == "" || s[0] != '#' {
		return 0, "", false
	}
	n := 0
	for n < len(s) && s[n] == '#' {
		n++
	}
	if n > 6 {
		return 0, "", false
	}
	if n < len(s) && s[n] != ' ' && s[n] != '\t' {
		return 0, "", false // "#hashtag" is not a heading
	}
	text := strings.TrimSpace(strings.TrimRight(strings.TrimSpace(s[n:]), "#"))
	if text == "" {
		return 0, "", false
	}
	return n, text, true
}

// ext returns the extension of path's base name, or "" when there is none.
// Kept local so the chunking path does not pull in path/filepath.
func ext(path string) string {
	base := path
	if i := strings.LastIndexAny(base, `/\`); i >= 0 {
		base = base[i+1:]
	}
	if i := strings.LastIndex(base, "."); i > 0 {
		return base[i:]
	}
	return ""
}