package controller

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/damien1141/a1/internal/usage"
)

// pollerWith builds a poller holding one snapshot, without any network.
func controllerWithUsage(t *testing.T, sent, used, budget float64) *EngineController {
	t.Helper()
	p := usage.NewPoller(usage.New(usage.Config{Provider: usage.ProviderNone}), time.Minute)
	// Seed the snapshot through the package's own test seam.
	usage.SeedSnapshotForTest(p, usage.Snapshot{
		Spend:     usage.Spend{Totals: usage.Totals{NetCostUsd: used}},
		Balance:   usage.Balance{UsdBalance: formatMoney(sent)},
		FetchedAt: time.Now(),
	})
	return &EngineController{usagePoller: p, usageBudgetUsd: budget}
}

// TestBudgetWarning_SilentWhenUnconfigured_Negative is the important case: a
// warning nobody asked for, on a number nobody configured, is noise.
func TestBudgetWarning_SilentWhenUnconfigured_Negative(t *testing.T) {
	// No poller at all.
	assert.Empty(t, (&EngineController{}).BudgetWarning())
	// Poller but no budget set: balance alone is not a budget.
	assert.Empty(t, controllerWithUsage(t, 100, 50, 0).BudgetWarning())
}

// TestBudgetWarning_SilentUnderBudget_Negative: nothing to say until spend is near
// the budget.
func TestBudgetWarning_SilentUnderBudget_Negative(t *testing.T) {
	assert.Empty(t, controllerWithUsage(t, 100, 10, 50).BudgetWarning(),
		"20% of budget is not a warning")
	assert.Empty(t, controllerWithUsage(t, 100, 44, 50).BudgetWarning(),
		"88% is still under the 90% line")
}

// TestBudgetWarning_FiresNearBudget_Positive: at 90% of a configured budget the
// user hears about it.
func TestBudgetWarning_FiresNearBudget_Positive(t *testing.T) {
	got := controllerWithUsage(t, 3.5, 46, 50).BudgetWarning()
	assert.NotEmpty(t, got)
	assert.Contains(t, got, "46.00")
	assert.Contains(t, got, "50.00")
	assert.Contains(t, got, "3.50", "the remaining balance is named")
	assert.Contains(t, got, "may not be covered",
		"it WARNS — it must not read as a refusal or a silent downgrade")
}

// formatMoney renders a float as the provider's decimal string.
func formatMoney(f float64) string {
	whole := int64(f)
	frac := int64((f - float64(whole)) * 100)
	return itoa(whole) + "." + pad2(frac)
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

func pad2(n int64) string {
	s := itoa(n)
	if len(s) < 2 {
		s = "0" + s
	}
	return s
}

// TestSpendLabel_HiddenWhenUnconfigured_Negative: the footer segment renders
// NOTHING when usage is unconfigured — not "$0.00", not an error string.
func TestSpendLabel_HiddenWhenUnconfigured_Negative(t *testing.T) {
	assert.Empty(t, (&EngineController{}).SpendLabel())
	assert.Empty(t, controllerWithUsage(t, 0, 0, 0).SpendLabel(),
		"an unconfigured poller never produces a label")
}
