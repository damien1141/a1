package usage_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/damien1141/a1/internal/usage"
)

// snapshotAt builds a healthy snapshot with today's bucket filled.
func snapshotAt(t *testing.T, now time.Time, todayNet, balance, monthNet float64) usage.Snapshot {
	t.Helper()
	return usage.Snapshot{
		Spend: usage.Spend{
			Totals: usage.Totals{NetCostUsd: monthNet},
			ByDay: []usage.DayBucket{
				{Date: now.Format("2006-01-02"), Totals: usage.Totals{NetCostUsd: todayNet}},
			},
		},
		Balance:   usage.Balance{UsdBalance: formatUsd(balance)},
		FetchedAt: now,
	}
}

func formatUsd(f float64) string {
	// The provider sends a decimal STRING; BuildReader-style formatting keeps the
	// test honest about that.
	return trimZeros(f)
}

func trimZeros(f float64) string {
	s := ""
	whole := int64(f)
	frac := int64((f - float64(whole)) * 100000000)
	s = itoa(whole)
	if frac > 0 {
		s += "." + pad(frac)
	}
	return s
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	if neg {
		return "-" + string(b)
	}
	return string(b)
}

func pad(n int64) string {
	s := itoa(n)
	for len(s) < 8 {
		s = "0" + s
	}
	return s
}

// TestSpendLabel_BalanceOnly_Positive: the segment shows what is LEFT. Today's
// spend was tried and removed — it answered a question nobody asked while taking
// the width the context readout beside it needs.
func TestSpendLabel_TodayAndBalance_Positive(t *testing.T) {
	now := time.Date(2026, 5, 31, 12, 0, 0, 0, time.UTC)
	usage.SetClock(func() time.Time { return now })
	t.Cleanup(func() { usage.SetClock(time.Now) })
	snap := snapshotAt(t, now, 1.94, 128.22, 40.93)

	got := usage.SpendLabel(snap, 0)
	assert.Contains(t, got, "$128.22 left")
	assert.NotContains(t, got, "today", "daily spend is not shown")
	assert.NotContains(t, got, "1.94", "daily spend is not shown")
	assert.NotContains(t, got, "%", "no budget configured, so no percentage")
}

// TestSpendLabel_WithBudget_Positive: a budget gives the readout a denominator.
func TestSpendLabel_WithBudget_Positive(t *testing.T) {
	now := time.Date(2026, 5, 31, 12, 0, 0, 0, time.UTC)
	usage.SetClock(func() time.Time { return now })
	t.Cleanup(func() { usage.SetClock(time.Now) })
	snap := snapshotAt(t, now, 1.94, 80, 20)

	got := usage.SpendLabel(snap, 40)
	assert.Contains(t, got, "50% of $40", "20 of a 40 budget is half")
}

// TestSpendLabel_UnhealthyIsEmpty_Negative: an unconfigured or failed snapshot
// shows NOTHING. An error string in the footer is worse than no field.
func TestSpendLabel_UnhealthyIsEmpty_Negative(t *testing.T) {
	assert.Empty(t, usage.SpendLabel(usage.Snapshot{}, 0), "an empty snapshot renders nothing")
	assert.Empty(t, usage.SpendLabel(usage.Snapshot{Err: usage.ErrNotReady}, 0),
		"a failed snapshot renders nothing")
}

// TestTodayNet_AbsentDayIsZero_Negative: the provider's rollup may not include the
// current day yet — that is not an error, and not a bogus figure.
func TestTodayNet_AbsentDayIsZero_Negative(t *testing.T) {
	now := time.Date(2026, 5, 31, 12, 0, 0, 0, time.UTC)
	s := usage.Spend{ByDay: []usage.DayBucket{
		{Date: "2026-05-30", Totals: usage.Totals{NetCostUsd: 9.99}},
	}}
	assert.Zero(t, usage.TodayNet(s, now))
}

// TestMonthNet_UsesReportedTotal_Differential: month-to-date comes from totals, NOT
// a sum of byModel. The provider floors netCostUsd per bucket, so bucket sums drift
// from the reported total.
func TestMonthNet_UsesReportedTotal_Differential(t *testing.T) {
	s := usage.Spend{
		Totals: usage.Totals{NetCostUsd: 40.93},
		ByModel: []usage.ModelBucket{
			{Model: "a", Totals: usage.Totals{NetCostUsd: 20}},
			{Model: "b", Totals: usage.Totals{NetCostUsd: 20}},
		},
	}
	assert.InDelta(t, 40.93, usage.MonthNet(s), 0.001,
		"the reported total wins over a per-bucket sum")
}
