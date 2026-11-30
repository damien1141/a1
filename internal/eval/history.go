package eval

import (
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"time"
)

// History reads back what eval_runs has accumulated.
//
// This exists because the golden set is BATCHED in practice: a free-tier key
// runs out partway through a 20-task sweep, so the suite is invoked several times
// with different --only chunks. Each invocation writes its own rows, and without a
// read path there was no way to see the picture across them — the data was
// write-only, which made "we have eval infrastructure" indistinguishable from "we
// have numbers nobody looks at".
//
// It reads the LATEST row per task, so re-running a task after a fix shows the
// newer result rather than double-counting the old one.

// TaskHistory is one task's most recent stored result.
type TaskHistory struct {
	Task          string    `json:"task"`
	Variant       string    `json:"variant"`
	Model         string    `json:"model"`
	Green         bool      `json:"green"`
	RoundsToGreen int       `json:"rounds_to_green"`
	Rollbacks     int       `json:"rollbacks"`
	Stalls        int       `json:"stalls"`
	Tokens        int64     `json:"tokens"`
	ExitCode      int       `json:"exit_code"`
	At            time.Time `json:"at"`
}

// HistoryReport summarises stored eval_runs rows.
type HistoryReport struct {
	// Tasks is the latest result per task, ordered by name.
	Tasks []TaskHistory `json:"tasks"`
	// Green and Total are counts over Tasks.
	Green int `json:"green"`
	Total int `json:"total"`
	// Tokens is the sum over Tasks.
	Tokens int64 `json:"tokens"`
	// RoundsToGreen is the mean over the green tasks only — averaging in 0 from
	// failed tasks would understate how many rounds the passing ones took.
	RoundsToGreen float64 `json:"rounds_to_green"`
	// Models lists the models seen, so a report that mixes them is obvious.
	Models []string `json:"models"`
}

// Accuracy is green / total, or 0 when nothing ran.
func (r HistoryReport) Accuracy() float64 {
	if r.Total == 0 {
		return 0
	}
	return float64(r.Green) / float64(r.Total)
}

// String renders the report for a terminal.
func (r HistoryReport) String() string {
	if r.Total == 0 {
		return "no eval runs recorded yet — run `a1 eval golden` first"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%d/%d green (%.0f%%) · avg %.1f rounds · %d tokens\n",
		r.Green, r.Total, r.Accuracy()*100, r.RoundsToGreen, r.Tokens)
	if len(r.Models) > 1 {
		// A mixed-model history compares incomparable numbers; say so rather than
		// letting the aggregate imply a single baseline.
		fmt.Fprintf(&b, "WARNING: history mixes models (%s) — treat these as separate baselines\n",
			strings.Join(r.Models, ", "))
	}
	b.WriteString("\n")
	w := 0
	for _, t := range r.Tasks {
		if len(t.Task) > w {
			w = len(t.Task)
		}
	}
	for _, t := range r.Tasks {
		status := "green    "
		if !t.Green {
			status = "not-green"
		}
		fmt.Fprintf(&b, "  %-*s  %s  r2g %2d  tokens %7d\n",
			w, t.Task, status, t.RoundsToGreen, t.Tokens)
	}
	return b.String()
}

// CheckHistory reads the latest stored result per task.
//
// variantFilter, when non-empty, restricts to that variant so a run under a
// mutated config is not confused with the default baseline.
func CheckHistory(db *sql.DB, variantFilter string) (HistoryReport, error) {
	if db == nil {
		return HistoryReport{}, fmt.Errorf("eval: db is required")
	}
	// One row per task: the newest by `at`, with id as the tie-break so two rows
	// written in the same second still resolve deterministically.
	q := `SELECT task, variant, model, rounds_to_green, rollbacks, stalls, tokens, exit_code, green, at
                FROM eval_runs
                WHERE id IN (
                        SELECT id FROM eval_runs e2
                        WHERE (? = '' OR e2.variant = ?)
                          AND e2.id = (
                                SELECT id FROM eval_runs e3
                                WHERE e3.task = e2.task AND (? = '' OR e3.variant = ?)
                                ORDER BY e3.at DESC, e3.id DESC LIMIT 1
                          )
                )
                ORDER BY task`
	rows, err := db.Query(q, variantFilter, variantFilter, variantFilter, variantFilter)
	if err != nil {
		return HistoryReport{}, fmt.Errorf("eval: read history: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var rep HistoryReport
	models := map[string]bool{}
	for rows.Next() {
		var t TaskHistory
		var green int
		var at string
		if err := rows.Scan(&t.Task, &t.Variant, &t.Model, &t.RoundsToGreen,
			&t.Rollbacks, &t.Stalls, &t.Tokens, &t.ExitCode, &green, &at); err != nil {
			return HistoryReport{}, fmt.Errorf("eval: scan history: %w", err)
		}
		t.Green = green != 0
		t.At, _ = time.Parse(time.RFC3339, at)
		rep.Tasks = append(rep.Tasks, t)
		models[t.Model] = true
	}
	if err := rows.Err(); err != nil {
		return HistoryReport{}, fmt.Errorf("eval: iterate history: %w", err)
	}

	rep.Total = len(rep.Tasks)
	for _, t := range rep.Tasks {
		rep.Tokens += t.Tokens
		if t.Green {
			rep.Green++
			rep.RoundsToGreen += float64(t.RoundsToGreen)
		}
	}
	if rep.Green > 0 {
		rep.RoundsToGreen /= float64(rep.Green)
	}
	for m := range models {
		rep.Models = append(rep.Models, m)
	}
	sort.Strings(rep.Models)
	return rep, nil
}
