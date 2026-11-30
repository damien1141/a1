package memstore

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestSupersedingMerge_CorrectionReplaces_Positive is the bug the dedupe fixture
// found: the merge is purely additive, so a correction produced a note claiming
// both the old and the new value.
func TestSupersedingMerge_CorrectionReplaces_Positive(t *testing.T) {
	got := supersedingMerge("The deploy target is staging.", "The deploy target is production.")
	// splitSentences drops the terminator, so the replacement comes back without
	// the trailing period. What matters is that the OLD value is gone.
	assert.Equal(t, "The deploy target is production", got)
	assert.NotContains(t, got, "staging", "a superseded value must not survive the merge")
}

// TestSupersedingMerge_AdditiveStillUnions_Negative: everything that is NOT a
// direct correction must still union. Losing a legitimate detail is worse than
// carrying a stale one.
func TestSupersedingMerge_AdditiveStillUnions_Negative(t *testing.T) {
	cases := [][2]string{
		{"Uses bun instead of npm.", "Uses bun rather than npm because installs are faster."},
		{"The user uses Neovim.", "The user uses Neovim with a custom Lua config."},
		{"The phi project uses Go.", "The web client uses TypeScript."},
		{"The user prefers dark mode.", "The user cannot read small text."},
	}
	for _, c := range cases {
		got := supersedingMerge(c[0], c[1])
		assert.Contains(t, got, strings.TrimSuffix(c[0], "."),
			"the old sentence must survive: %q", c[0])
		assert.Contains(t, got, strings.TrimSuffix(c[1], "."),
			"the new sentence must be added")
	}
}

// TestSupersedePair_RequiresSharedSubject_Negative: a shared subject with a
// different predicate is a correction; anything else is not.
func TestSupersedePair_RequiresSharedSubject_Negative(t *testing.T) {
	// Same subject, different value -> supersede.
	_, ok := supersedePair("The port is 8080.", "The port is 9090.")
	assert.True(t, ok)

	// Different subjects -> no supersede.
	_, ok = supersedePair("The port is 8080.", "The host is localhost.")
	assert.False(t, ok, "different subjects are not a correction")

	// Restatement of the same value -> no supersede (union already no-ops).
	_, ok = supersedePair("The port is 8080.", "The port is 8080.")
	assert.False(t, ok)

	// Multi-sentence statements are left to the union path: a correction narrowed
	// to a single sentence is the case worth catching, and guessing beyond that
	// risks dropping detail.
	_, ok = supersedePair("a b c. d e f.", "a b g.")
	assert.False(t, ok)
}

// TestSupersedeFixtures_ReplaceNotConcatenate_Negative pins the split between the
// two mechanisms.
//
// These pairs are NOT duplicates — a staging note and a production note are
// different facts about different times — so the duplicate question must answer
// false for them and they do not belong in DedupeFixtures. What has to happen
// instead is a REPLACE, and that is supersedingMerge's job.
//
// Their cosine varies (0.75 to 0.92), so whether the lexical threshold catches
// them is not the point: the merge strategy must be correct either way.
func TestSupersedeFixtures_ReplaceNotConcatenate_Negative(t *testing.T) {
	for _, pair := range SupersedeFixtures() {
		merged := supersedingMerge(pair[0], pair[1])
		// The OLD value must be gone and the NEW one present.
		oldVal := lastToken(pair[0])
		newVal := lastToken(pair[1])
		if strings.Contains(strings.ToLower(merged), strings.ToLower(oldVal)) {
			t.Errorf("%q still contains the superseded value %q", merged, oldVal)
		}
		if !strings.Contains(strings.ToLower(merged), strings.ToLower(newVal)) {
			t.Errorf("%q does not contain the new value %q", merged, newVal)
		}
	}
}

// lastToken returns the final field of a sentence, stripped of punctuation — the
// value that changes in a supersession.
func lastToken(s string) string {
	fields := strings.Fields(s)
	if len(fields) == 0 {
		return ""
	}
	return strings.TrimRight(fields[len(fields)-1], ".,!?")
}
