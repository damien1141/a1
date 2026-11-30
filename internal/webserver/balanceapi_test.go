package webserver

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/damien1141/a1/internal/usage"
)

// TestBalance_DisabledRendersNothing_Negative: an unconfigured provider returns
// enabled:false rather than an error the surface cannot act on.
func TestBalance_DisabledRendersNothing_Negative(t *testing.T) {
	s := &Server{} // no poller
	rec := httptest.NewRecorder()
	s.handleBalance(rec, httptest.NewRequest(http.MethodGet, "/api/usage/balance", nil))
	require.Equal(t, http.StatusOK, rec.Code)

	var out map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out))
	assert.Equal(t, false, out["enabled"])
}

// TestBalance_ShowsRemainingOnly_Positive: the label is balance-only. Daily spend
// was tried and removed — it answered a question nobody asked.
func TestBalance_ShowsRemainingOnly_Positive(t *testing.T) {
	p := usage.NewPoller(usage.New(usage.Config{Provider: usage.ProviderNone}), time.Minute)
	usage.SeedSnapshotForTest(p, usage.Snapshot{
		Spend:     usage.Spend{Totals: usage.Totals{NetCostUsd: 46}},
		Balance:   usage.Balance{UsdBalance: "128.22"},
		FetchedAt: time.Now(),
	})
	s := &Server{usagePoller: p}

	rec := httptest.NewRecorder()
	s.handleBalance(rec, httptest.NewRequest(http.MethodGet, "/api/usage/balance", nil))
	require.Equal(t, http.StatusOK, rec.Code)

	var out map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out))
	assert.Equal(t, true, out["enabled"])
	assert.Equal(t, "$128.22 left", out["label"])
	assert.InDelta(t, 128.22, out["balance"], 0.001)
}
