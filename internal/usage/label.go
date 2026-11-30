package usage

import (
	"fmt"
	"time"
)

// SpendLabel renders the footer segment for a snapshot.
//
// Returns "" when usage is unconfigured or has no usable numbers — a widget that
// shows an error string, or "$0.00" for a model nobody priced, is worse than
// showing nothing. The caller hides the segment on "".
func SpendLabel(s Snapshot, budgetUsd float64) string {
	if !s.Healthy() {
		return ""
	}
	// Balance only. Today's spend was tried and removed: it answers a question
	// nobody asked while costing the width that the context readout beside it
	// needs. "What is left" is the actionable number.
	bal := s.Balance.Usd()
	if bal <= 0 {
		// Nothing usable to show. A zero balance on a provider that has never
		// reported one is a claim rather than a fact — and it is the shape a
		// freshly-created poller has before its first successful fetch.
		return ""
	}
	label := fmt.Sprintf("$%.2f left", bal)
	if budgetUsd > 0 {
		used := s.Spend.Totals.NetCostUsd
		label += fmt.Sprintf(" · %.0f%% of $%.0f", used*100/budgetUsd, budgetUsd)
	}
	return label
}

// nowFn is the clock SpendLabel uses. A package var so tests can pin it; the
// alternative is passing a clock through every surface that renders a footer.
var nowFn = func() time.Time { return time.Now().UTC() }

// TodayNet returns today's net cost from the provider's per-day buckets, or 0
// when today is absent (the provider's rollup may not include the current day
// yet — that is not an error).
func TodayNet(s Spend, now time.Time) float64 {
	today := now.Format("2006-01-02")
	for _, d := range s.ByDay {
		if d.Date == today {
			return d.NetCostUsd
		}
	}
	return 0
}

// MonthNet returns the month-to-date net cost.
//
// Read from Totals, NOT by summing ByModel: the provider floors netCostUsd per
// bucket, so sums across buckets drift from the reported total. Concise by design —
// this is the number a footer shows.
func MonthNet(s Spend) float64 { return s.Totals.NetCostUsd }

// SetClock replaces the clock for SpendLabel. Tests only.
func SetClock(fn func() time.Time) {
	if fn != nil {
		nowFn = fn
	}
}
