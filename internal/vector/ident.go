package vector

import (
	"sort"
	"strings"
)

// BoostByIdentifier re-orders chunks in place by an identifier-part boost on
// top of their existing score: a chunk whose text contains a query word as a
// whole identifier part (`timeout` inside `timeoutSeconds`) outranks one that
// merely contains it as a substring.
//
// The boost is a multiplier in [1, 2], so it can only reorder within a factor of
// two — a strong semantic match is never buried by a weak keyword one. Chunks
// with no score (a degraded, keyword-only result) keep their relative order.
func BoostByIdentifier(chunks []Chunk, query string) {
	if len(chunks) < 2 || strings.TrimSpace(query) == "" {
		return
	}
	for i := range chunks {
		chunks[i].Score *= 1.0 + identifierBoost(chunks[i].Text, query)
	}
	sort.SliceStable(chunks, func(i, j int) bool { return chunks[i].Score > chunks[j].Score })
}

// IdentifierParts splits a camelCase or snake_case identifier into its parts, so
// a query word can find the identifier that contains it: "timeout" finds
// `timeoutSeconds`, "max" finds `max_retries`. An all-lowercase word has no
// boundary and comes back as a single part.
//
// An acronym run is kept together: "HTTPClient" is http+client, not one letter
// per part, so a query for "http" matches it.
func IdentifierParts(name string) []string {
	var out []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			out = append(out, strings.ToLower(cur.String()))
			cur.Reset()
		}
	}
	runes := []rune(name)
	for i, r := range runes {
		if r == '_' || r == '-' || r == ' ' {
			flush()
			continue
		}
		if i > 0 && r >= 'A' && r <= 'Z' {
			prevLower := runes[i-1] >= 'a' && runes[i-1] <= 'z'
			nextLower := i+1 < len(runes) && runes[i+1] >= 'a' && runes[i+1] <= 'z'
			// A new part starts at a lower→upper hump, or at the last capital of
			// an acronym run (HTTPClient: the C starts "Client").
			if prevLower || nextLower {
				flush()
			}
		}
		cur.WriteRune(r)
	}
	flush()
	return out
}

// identifierBoost scores how well a chunk's text matches the query's identifier
// parts, in [0, 1]. A query part equal to one of a token's parts scores 1.0 —
// `timeout` against `timeoutSeconds`, whose parts are timeout+seconds — and a
// part contained in a token but not aligned to a boundary scores 0.5, so
// `timeout` against `timeouts` is a weaker match rather than a miss. Zero means
// the query carried no usable part.
func identifierBoost(text, query string) float64 {
	parts := IdentifierParts(query)
	if len(parts) == 0 {
		return 0
	}
	// Index the text's tokens by their parts once, so a multi-part query does
	// not re-split the whole chunk per part. A token's own parts are indexed
	// from the token's ORIGINAL casing: IdentifierParts lowercases, which would
	// otherwise collapse `timeoutSeconds` and `timeouts` into the same parts.
	whole := map[string]bool{}
	var tokens []string
	for _, raw := range strings.FieldsFunc(text, func(r rune) bool {
		return !isAlnumRune(r)
	}) {
		tok := strings.ToLower(raw)
		tokens = append(tokens, tok)
		whole[tok] = true
		for _, p := range IdentifierParts(raw) {
			whole[p] = true
		}
	}
	best := 0.0
	for _, p := range parts {
		if len(p) < 3 {
			continue // "a", "of" and friends carry no signal
		}
		switch {
		case whole[p]:
			best = max(best, 1.0)
		case containsAny(tokens, p):
			best = max(best, 0.5)
		}
	}
	return best
}

// containsAny reports whether any token contains part as a substring.
func containsAny(tokens []string, part string) bool {
	for _, tok := range tokens {
		if strings.Contains(tok, part) {
			return true
		}
	}
	return false
}

func isAlnumRune(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'
}