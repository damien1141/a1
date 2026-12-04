package vector

import "strings"

// LowConfidenceCosine is the dense-leg score below which a reply is marked low
// confidence. A cosine under this means the query and the best chunk are barely
// related in the embedding space, which is the honest signal for "the index has
// nothing on this" — the words may still have matched, so the results are kept
// and the mark is added rather than the reply being emptied.
const LowConfidenceCosine = 0.3

// BudgetCharsPerToken is the rough characters-per-token ratio used to turn a
// token budget into a character cap. It is deliberately approximate: the exact
// ratio is model-specific, and the cap only has to keep a reply from flooding
// the context, not to be exact.
const BudgetCharsPerToken = 4

// Budget applies a token-ish budget to rendered text, cutting on a line boundary
// so a truncated block never ends mid-line. A budget of 0 or less means no cap.
// It returns the (possibly cut) text and whether anything was dropped.
func Budget(text string, budgetTokens int) (string, bool) {
	if budgetTokens <= 0 || text == "" {
		return text, false
	}
	limit := budgetTokens * BudgetCharsPerToken
	if len(text) <= limit {
		return text, false
	}
	cut := text[:limit]
	if i := strings.LastIndex(cut, "\n"); i > 0 {
		cut = cut[:i]
	}
	return strings.TrimRight(cut, "\n"), true
}

// BestCosine returns the highest dense score among chunks that carry one, and
// whether any did. A chunk with no score came in through the keyword leg alone,
// which says nothing about semantic closeness, so it is not counted. A
// negative best score still counts: opposed vectors are the strongest
// weak-match signal there is, and skipping them would read as "no opinion"
// instead of "bad match".
func BestCosine(chunks []Chunk) (float64, bool) {
	best, seen := 0.0, false
	for _, c := range chunks {
		if c.Score == 0 && !seen {
			// A real 0.0 is indistinguishable from "no score"; keep scanning
			// and let a later non-zero chunk decide.
			continue
		}
		if !seen || c.Score > best {
			best, seen = c.Score, true
		}
	}
	return best, seen
}