package eval

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"
)

// historyDB opens a temp vault-shaped DB with eval_runs created.
func historyDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "e.db")+"?_pragma=busy_timeout(5000)")
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	require.NoError(t, ensureEvalRuns(db))
	return db
}

func seedRun(t *testing.T, db *sql.DB, task, variant, model string, green bool, r2g int, tokens int64, at string) {
	t.Helper()
	g := 0
	if green {
		g = 1
	}
	_, err := db.Exec(`INSERT INTO eval_runs
		(task, variant, model, rounds_to_green, rollbacks, stalls, tokens, exit_code, green, session_id, at)
		VALUES (?,?,?,?,0,0,?,0,?,'',?)`, task, variant, model, r2g, tokens, g, at)
	require.NoError(t, err)
}

// TestCheckHistory_LatestPerTaskWins_Positive: re-running a task after a fix must
// show the newer result, not double-count the old one. This is what makes batched
// runs compose.
func TestCheckHistory_LatestPerTaskWins_Positive(t *testing.T) {
	db := historyDB(t)
	seedRun(t, db, "go-fib", "default", "m", false, 0, 100, "2026-11-28T10:00:00Z")
	seedRun(t, db, "go-fib", "default", "m", true, 2, 200, "2026-11-28T12:00:00Z")

	rep, err := CheckHistory(db, "")
	require.NoError(t, err)
	require.Len(t, rep.Tasks, 1, "one row per task, not one per run")
	assert.True(t, rep.Tasks[0].Green, "the newer result wins")
	assert.Equal(t, 2, rep.Tasks[0].RoundsToGreen)
	assert.Equal(t, int64(200), rep.Tasks[0].Tokens)
}

// TestCheckHistory_BatchedRunsCompose_Positive is the whole reason this exists: a
// free-tier key cuts a 20-task sweep short, so the suite is invoked in chunks and
// the report must span them.
func TestCheckHistory_BatchedRunsCompose_Positive(t *testing.T) {
	db := historyDB(t)
	// Two separate invocations, different days.
	seedRun(t, db, "go-counter", "default", "m", true, 1, 500, "2026-11-28T10:00:00Z")
	seedRun(t, db, "py-add", "default", "m", false, 0, 300, "2026-11-29T10:00:00Z")

	rep, err := CheckHistory(db, "")
	require.NoError(t, err)
	assert.Equal(t, 2, rep.Total, "both chunks are represented")
	assert.Equal(t, 1, rep.Green)
	assert.InDelta(t, 0.5, rep.Accuracy(), 0.001)
	assert.Equal(t, int64(800), rep.Tokens)
}

// TestCheckHistory_RoundsAveragesGreenOnly_Differential: a failed task contributes
// 0 rounds, so averaging it in would understate how long the passing tasks took.
func TestCheckHistory_RoundsAveragesGreenOnly_Differential(t *testing.T) {
	db := historyDB(t)
	seedRun(t, db, "a", "default", "m", true, 4, 0, "2026-11-28T10:00:00Z")
	seedRun(t, db, "b", "default", "m", true, 2, 0, "2026-11-28T10:00:00Z")
	seedRun(t, db, "c", "default", "m", false, 0, 0, "2026-11-28T10:00:00Z")

	rep, err := CheckHistory(db, "")
	require.NoError(t, err)
	assert.InDelta(t, 3.0, rep.RoundsToGreen, 0.001,
		"mean over the two green tasks (4 and 2), not over all three")
}

// TestCheckHistory_VariantFilter_Negative: a run under a mutated config must not be
// confused with the default baseline.
func TestCheckHistory_VariantFilter_Negative(t *testing.T) {
	db := historyDB(t)
	seedRun(t, db, "a", "default", "m", true, 1, 0, "2026-11-28T10:00:00Z")
	seedRun(t, db, "a", "no-tools", "m", false, 0, 0, "2026-11-28T11:00:00Z")

	rep, err := CheckHistory(db, "default")
	require.NoError(t, err)
	require.Len(t, rep.Tasks, 1)
	assert.True(t, rep.Tasks[0].Green, "the default variant's result, not the mutated one")
}

// TestCheckHistory_EmptyIsReported_Negative
func TestCheckHistory_EmptyIsReported_Negative(t *testing.T) {
	db := historyDB(t)
	rep, err := CheckHistory(db, "")
	require.NoError(t, err)
	assert.Zero(t, rep.Total)
	assert.Contains(t, rep.String(), "no eval runs recorded yet")
}

// TestCheckHistory_MixedModelsWarns_Negative: aggregates across models are
// incomparable and the report must say so rather than implying one baseline.
func TestCheckHistory_MixedModelsWarns_Negative(t *testing.T) {
	db := historyDB(t)
	seedRun(t, db, "a", "default", "model-one", true, 1, 0, "2026-11-28T10:00:00Z")
	seedRun(t, db, "b", "default", "model-two", true, 1, 0, "2026-11-28T10:00:00Z")

	rep, err := CheckHistory(db, "")
	require.NoError(t, err)
	assert.Contains(t, rep.String(), "mixes models")
}
