package usage_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/damien1141/a1/internal/usage"
)

const spendBody = `{
  "object":"usage","scope":"current_key","from":"2026-05-01","to":"2026-05-31",
  "totals":{"requests":1284,"costUsd":42.18,"refundedUsd":1.25,"netCostUsd":40.93,
            "inputTokens":1234567,"outputTokens":456789,"reasoningTokens":12000,"totalTokens":1691356},
  "byDay":[{"date":"2026-05-01","requests":61,"netCostUsd":1.94,"totalTokens":99000}],
  "byModel":[{"model":"GPT-4.1 mini","requests":812,"netCostUsd":18.42,"totalTokens":1120000}]
}`

// newServer serves the two endpoints and records the auth each one received.
func newServer(t *testing.T) (*httptest.Server, *map[string]string) {
	t.Helper()
	got := map[string]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/usage":
			got["usage-auth"] = r.Header.Get("Authorization")
			got["usage-xkey"] = r.Header.Get("x-api-key")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(spendBody))
		case "/check-balance":
			require.Equal(t, http.MethodPost, r.Method, "check-balance is a POST")
			got["balance-xkey"] = r.Header.Get("x-api-key")
			got["balance-auth"] = r.Header.Get("Authorization")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"usd_balance":"129.46956147"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &got
}

// TestClient_UsesPerEndpointAuthHeader_Positive pins the header split.
//
// Usage takes `Authorization: Bearer`, check-balance takes `x-api-key`. Same
// credential, different header — getting one wrong is a silent 401 that reads as
// "the feature half works".
func TestClient_UsesPerEndpointAuthHeader_Positive(t *testing.T) {
	srv, got := newServer(t)
	c := usage.New(usage.Config{
		Provider: usage.ProviderNanoGPT,
		BaseURL:  srv.URL,
		APIKey:   "sk-test",
	})
	require.True(t, c.Configured())

	_, err := c.Spend(context.Background(), "", "")
	require.NoError(t, err)
	assert.Equal(t, "Bearer sk-test", (*got)["usage-auth"], "usage uses Authorization: Bearer")
	assert.Empty(t, (*got)["usage-xkey"], "usage must not send x-api-key")

	_, err = c.FetchBalance(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "sk-test", (*got)["balance-xkey"], "balance uses x-api-key")
	assert.Empty(t, (*got)["balance-auth"], "balance must not send Authorization")
}

// TestClient_DecodesProviderTotals_Positive: the numbers come from the provider,
// not from local arithmetic.
func TestClient_DecodesProviderTotals_Positive(t *testing.T) {
	srv, _ := newServer(t)
	c := usage.New(usage.Config{Provider: usage.ProviderNanoGPT, BaseURL: srv.URL, APIKey: "k"})

	spend, err := c.Spend(context.Background(), "", "")
	require.NoError(t, err)

	assert.Equal(t, 40.93, spend.Totals.NetCostUsd, "net cost, with refunds already applied")
	assert.Equal(t, 1.25, spend.Totals.RefundedUsd, "refunds are reported separately")
	assert.Equal(t, 12000, spend.Totals.ReasoningTokens, "reasoning is reported but separate")
	assert.Equal(t, 1691356, spend.Totals.TotalTokens)
	require.Len(t, spend.ByModel, 1)
	assert.Equal(t, "GPT-4.1 mini", spend.ByModel[0].Model,
		"the model label is the config name — it is the routing key")
}

// TestBalance_ParsesDecimalString_Positive: usd_balance is a STRING, not a number.
func TestBalance_ParsesDecimalString_Positive(t *testing.T) {
	srv, _ := newServer(t)
	c := usage.New(usage.Config{Provider: usage.ProviderNanoGPT, BaseURL: srv.URL, APIKey: "k"})

	bal, err := c.FetchBalance(context.Background())
	require.NoError(t, err)
	assert.InDelta(t, 129.46956147, bal.Usd(), 0.0001)
}

// TestClient_NoneMakesNoCalls_Negative: "none" is a first-class value, and an
// unconfigured client must be inert — no request, no error surfaced to a widget.
func TestClient_NoneMakesNoCalls_Negative(t *testing.T) {
	c := usage.New(usage.Config{Provider: usage.ProviderNone})
	assert.False(t, c.Configured())

	_, err := c.Spend(context.Background(), "", "")
	assert.ErrorIs(t, err, usage.ErrNotConfigured)

	// An empty provider means none, not "try anyway".
	assert.False(t, usage.New(usage.Config{}).Configured())

	// A configured provider with no key is not usable either.
	assert.False(t, usage.New(usage.Config{Provider: usage.ProviderNanoGPT}).Configured())
}

// TestClient_StatusMapping_Differential: each provider status maps to the error a
// caller can act on — 503 + usage_not_ready is NOT a hard failure.
func TestClient_StatusMapping_Differential(t *testing.T) {
	cases := []struct {
		status int
		body   string
		want   error
	}{
		{http.StatusUnauthorized, `{}`, usage.ErrUnauthorized},
		{http.StatusForbidden, `{}`, usage.ErrUnauthorized},
		{http.StatusTooManyRequests, `{}`, usage.ErrRateLimited},
		{http.StatusServiceUnavailable, `{"error":{"type":"usage_not_ready"}}`, usage.ErrNotReady},
	}
	for _, tc := range cases {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(tc.status)
			_, _ = w.Write([]byte(tc.body))
		}))
		c := usage.New(usage.Config{Provider: usage.ProviderNanoGPT, BaseURL: srv.URL, APIKey: "k"})
		_, err := c.Spend(context.Background(), "", "")
		srv.Close()
		assert.ErrorIs(t, err, tc.want, "status %d", tc.status)
	}
}

// TestPoller_KeepsLastGoodOnFailure_Positive: a transient provider failure must not
// blank the widget. Showing a slightly stale figure with an error beats nothing.
func TestPoller_KeepsLastGoodOnFailure_Positive(t *testing.T) {
	fail := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fail {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"error":{"type":"service_unavailable"}}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/v1/usage" {
			_, _ = w.Write([]byte(spendBody))
			return
		}
		_, _ = w.Write([]byte(`{"usd_balance":"10.5"}`))
	}))
	defer srv.Close()

	c := usage.New(usage.Config{Provider: usage.ProviderNanoGPT, BaseURL: srv.URL, APIKey: "k"})
	p := usage.NewPoller(c, time.Minute)

	snap := p.Refresh(context.Background())
	require.True(t, snap.Healthy())
	assert.InDelta(t, 40.93, snap.Spend.Totals.NetCostUsd, 0.001)

	// Provider goes down: the last good numbers survive, flagged.
	fail = true
	snap = p.Refresh(context.Background())
	assert.NotNil(t, snap.Err, "the failure is recorded")
	assert.InDelta(t, 40.93, snap.Spend.Totals.NetCostUsd, 0.001,
		"the last good figure is kept rather than blanking the widget")
}

// TestPoller_NoneIsInert_Negative: an unconfigured poller never calls anything.
func TestPoller_NoneIsInert_Negative(t *testing.T) {
	p := usage.NewPoller(usage.New(usage.Config{Provider: usage.ProviderNone}), time.Minute)
	snap := p.Refresh(context.Background())
	assert.False(t, snap.Healthy())
	assert.Zero(t, snap.Spend.Totals.NetCostUsd)

	// Run must return immediately rather than block on a ticker.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	p.Run(ctx)
}
