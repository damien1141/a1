package ledger

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	_ "modernc.org/sqlite"
)

func testDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })
	return db
}

// ---- policy ----

func TestSelectDecisionsFirst(t *testing.T) {
	l := Ledger{Entries: []Entry{
		{Seq: 1, ID: "obs-1", Kind: KindObservation, Text: strings.Repeat("x", 40), Relevance: RelevanceNotable},
		{Seq: 2, ID: "dec-1", Kind: KindReflection, Text: "decision: use option B", Relevance: RelevanceDecision},
	}}
	// A budget that fits the decision but not both: the decision survives.
	kept, dropped := l.Select(10)
	assert.Equal(t, []string{"dec-1"}, ids(kept))
	assert.Equal(t, []string{"obs-1"}, ids(dropped))
}

func TestSelectShedOldestDecisionLast(t *testing.T) {
	l := Ledger{Entries: []Entry{
		{Seq: 1, ID: "dec-old", Kind: KindReflection, Text: "old decision", Relevance: RelevanceDecision},
		{Seq: 2, ID: "dec-new", Kind: KindReflection, Text: "new decision", Relevance: RelevanceDecision},
	}}
	// Budget fits exactly one decision: newest is kept whatever it costs.
	// (Each entry is 12 chars = 3 tokens; budget 4 holds one, not two.)
	kept, dropped := l.Select(4)
	assert.Equal(t, []string{"dec-new"}, ids(kept))
	assert.Equal(t, []string{"dec-old"}, ids(dropped))
}

func TestDropRetiresTransitively(t *testing.T) {
	l := Ledger{Entries: []Entry{
		{Seq: 1, ID: "a", Kind: KindObservation, Text: "first"},
		{Seq: 2, ID: "b", Kind: KindObservation, Text: "second"},
		{Seq: 3, ID: "drop-ab", Kind: KindDrop, Retires: []int{1, 2}},
	}}
	assert.True(t, l.Empty(), "a drop retiring everything leaves nothing active")

	// A drop retiring the named entry (b is seq 3).
	l2 := Ledger{Entries: []Entry{
		{Seq: 1, ID: "a", Kind: KindObservation, Text: "first"},
		{Seq: 2, ID: "drop-b", Kind: KindDrop, Retires: []int{3}},
		{Seq: 3, ID: "b", Kind: KindObservation, Text: "second"},
	}}
	kept, _ := l2.Select(0)
	assert.Equal(t, []string{"a"}, ids(kept))

	// True transitivity: dropQ retires dropP; dropP had retired a — a stays
	// retired (retiring a dropper does not resurrect what it dropped).
	l3 := Ledger{Entries: []Entry{
		{Seq: 1, ID: "a", Kind: KindObservation, Text: "first"},
		{Seq: 2, ID: "dropP", Kind: KindDrop, Retires: []int{1}},
		{Seq: 3, ID: "dropQ", Kind: KindDrop, Retires: []int{2}},
	}}
	kept, _ = l3.Select(0)
	assert.Empty(t, kept, "a stays retired through its dropper's retirement")
}

func TestDropAsCoverageMarker(t *testing.T) {
	// A drop that retires nothing: a coverage marker, not a retirement.
	l := Ledger{Entries: []Entry{
		{Seq: 1, ID: "marker", Kind: KindDrop, Retires: nil},
	}}
	assert.True(t, l.Empty(), "a coverage marker keeps the ledger empty but recorded")
}

func TestUnobserved(t *testing.T) {
	l := Ledger{Entries: []Entry{
		{Seq: 1, ID: "a", Kind: KindObservation, Text: "x", Sources: []string{"m1", "m2"}},
	}}
	missing := l.Unobserved([]string{"m1", "m2", "m3"})
	assert.Equal(t, []string{"m3"}, missing)
}

func TestRenderCarriesEntryIDs(t *testing.T) {
	l := Ledger{
		Entries: []Entry{
			{Seq: 1, ID: "obs-1", Kind: KindObservation, Text: "the build broke"},
			{Seq: 2, ID: "ref-1", Kind: KindReflection, Text: "root cause: stale cache", Relevance: RelevanceDecision},
		},
		CoversThrough: 2,
	}
	out := l.Render(0)
	assert.Contains(t, out.Text, "[obs-1]", "every line carries its entry id")
	assert.Contains(t, out.Text, "[ref-1]")
	assert.Contains(t, out.Text, "Durable conclusions")
	assert.Contains(t, out.Text, "What happened")
	assert.Equal(t, 2, out.Kept)
	assert.Equal(t, 0, out.Dropped)
	assert.Equal(t, 2, out.CoversThrough)
}

func TestRenderBudgetNotesOmissions(t *testing.T) {
	l := Ledger{Entries: []Entry{
		{Seq: 1, ID: "big", Kind: KindObservation, Text: strings.Repeat("y", 400), Relevance: RelevanceContext},
		{Seq: 2, ID: "small", Kind: KindObservation, Text: "kept"},
	}}
	out := l.Render(20)
	assert.Equal(t, 1, out.Kept)
	assert.Equal(t, 1, out.Dropped)
	assert.Contains(t, out.Text, "left out")
}

func ids(entries []Entry) []string {
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, e.ID)
	}
	return out
}

// ---- service ----

func TestServiceAppendAssignsSeqs(t *testing.T) {
	svc := NewService(testDB(t))
	ctx := context.Background()

	stored, err := svc.Append(ctx, "s1", []Entry{
		{ID: "e1", Kind: KindObservation, Text: "one"},
		{ID: "e2", Kind: KindObservation, Text: "two"},
	})
	require.NoError(t, err)
	assert.Equal(t, 1, stored[0].Seq, "seq is store-assigned")
	assert.Equal(t, 2, stored[1].Seq)

	stored2, err := svc.Append(ctx, "s1", []Entry{{ID: "e3", Kind: KindObservation, Text: "three"}})
	require.NoError(t, err)
	assert.Equal(t, 3, stored2[0].Seq, "seqs continue across appends")

	// Sessions are isolated.
	_, err = svc.Append(ctx, "s2", []Entry{{ID: "x", Kind: KindObservation, Text: "other session"}})
	require.NoError(t, err)
	n, err := svc.Count(ctx, "s2")
	require.NoError(t, err)
	assert.Equal(t, 1, n)
	n, err = svc.Count(ctx, "s1")
	require.NoError(t, err)
	assert.Equal(t, 3, n)
}

func TestServiceRoundTripAndSources(t *testing.T) {
	svc := NewService(testDB(t))
	ctx := context.Background()

	_, err := svc.Append(ctx, "s1", []Entry{{
		ID: "e1", Kind: KindObservation, Text: "the user chose option B",
		Relevance: RelevanceDecision, Sources: []string{"m1", "m7"},
	}})
	require.NoError(t, err)

	led, err := svc.Ledger(ctx, "s1")
	require.NoError(t, err)
	require.Len(t, led.Entries, 1)
	assert.Equal(t, "the user chose option B", led.Entries[0].Text)
	assert.Equal(t, RelevanceDecision, led.Entries[0].Relevance)
	assert.Equal(t, []string{"m1", "m7"}, led.Entries[0].Sources, "sources round-trip")
}

func TestServiceDecayUndo(t *testing.T) {
	svc := NewService(testDB(t))
	ctx := context.Background()

	_, err := svc.Append(ctx, "s1", []Entry{
		{ID: "big", Kind: KindObservation, Text: strings.Repeat("z", 400), Relevance: RelevanceContext},
		{ID: "small", Kind: KindObservation, Text: "kept"},
	})
	require.NoError(t, err)

	// Budget fits only one entry: one is retired under the checkpoint.
	retired, err := svc.Decay(ctx, "s1", "ckpt-1", 10)
	require.NoError(t, err)
	assert.Equal(t, 1, retired)

	led, err := svc.Ledger(ctx, "s1")
	require.NoError(t, err)
	assert.Len(t, led.Entries, 1, "retired entries leave the render path")

	// Count still includes retired entries.
	n, err := svc.Count(ctx, "s1")
	require.NoError(t, err)
	assert.Equal(t, 2, n)

	// Undoing the checkpoint restores them.
	restored, err := svc.UndoDecay(ctx, "s1", "ckpt-1")
	require.NoError(t, err)
	assert.Equal(t, 1, restored)

	led, err = svc.Ledger(ctx, "s1")
	require.NoError(t, err)
	assert.Len(t, led.Entries, 2)
}

func TestServiceConcurrentAppendsKeepSeqsUnique(t *testing.T) {
	svc := NewService(testDB(t))
	ctx := context.Background()

	const writers = 8
	errCh := make(chan error, writers)
	for i := 0; i < writers; i++ {
		go func(i int) {
			_, err := svc.Append(ctx, "s1", []Entry{{ID: string(rune('a' + i)), Kind: KindObservation, Text: "x"}})
			errCh <- err
		}(i)
	}
	for i := 0; i < writers; i++ {
		require.NoError(t, <-errCh)
	}
	n, err := svc.Count(ctx, "s1")
	require.NoError(t, err)
	assert.Equal(t, writers, n, "the ledger's single clock does not fork")
}
