// Package usage reads provider spend and balance.
//
// The design rule here is that the PROVIDER is the source of truth for money, not
// local arithmetic. Deriving cost from token counts × a price table is wrong in
// three ways that matter:
//
//   - refunds exist; the provider reports netCostUsd with them applied and a local
//     model has no concept of one, so it silently overstates spend;
//   - reasoning tokens are billed but reported SEPARATELY and are not part of
//     totalTokens, so a local sum diverges from the provider's own count;
//   - cached reads are usually much cheaper, and modelling them at the input rate
//     is wrong by the cache ratio — the exact saving caching exists to produce.
//
// So this package fetches numbers instead of computing them. Local pricing is only
// for providers that report no cost at all, and there are none configured.
package usage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/damien1141/a1/internal/util"
)

// Provider identifiers.
const (
	// ProviderNanoGPT is nano-gpt.com.
	ProviderNanoGPT = "nano-gpt"
	// ProviderNone disables usage reporting entirely. A first-class value, not an
	// error case: a user who has not configured usage should see nothing, never a
	// broken widget.
	ProviderNone = "none"
)

// Errors callers may want to distinguish.
var (
	// ErrNotConfigured means usage reporting is off or has no credentials.
	ErrNotConfigured = errors.New("usage: not configured")
	// ErrNotReady is the provider's "rollups for this range are not built yet".
	// Normal after midnight UTC and worth retrying with a shorter range, not a bug.
	ErrNotReady = errors.New("usage: provider data not ready")
	// ErrUnauthorized means the API key is missing or wrong.
	ErrUnauthorized = errors.New("usage: unauthorized")
	// ErrRateLimited means back off.
	ErrRateLimited = errors.New("usage: rate limited")
)

// Totals is one aggregate bucket: the fields the provider reports at every level
// (day, model, day+model).
type Totals struct {
	Requests        int     `json:"requests"`
	CostUsd         float64 `json:"costUsd"`
	RefundedUsd     float64 `json:"refundedUsd"`
	NetCostUsd      float64 `json:"netCostUsd"`
	InputTokens     int     `json:"inputTokens"`
	OutputTokens    int     `json:"outputTokens"`
	ReasoningTokens int     `json:"reasoningTokens"`
	TotalTokens     int     `json:"totalTokens"`
}

// Spend is one usage response.
type Spend struct {
	From    string        `json:"from"`
	To      string        `json:"to"`
	AsOf    string        `json:"asOf"`
	Totals  Totals        `json:"totals"`
	ByDay   []DayBucket   `json:"byDay"`
	ByModel []ModelBucket `json:"byModel"`
}

// DayBucket is one day's aggregate.
type DayBucket struct {
	Date string `json:"date"`
	Totals
}

// ModelBucket is one model's aggregate.
type ModelBucket struct {
	Model string `json:"model"`
	Totals
}

// Balance is the account balance.
type Balance struct {
	UsdBalance string `json:"usd_balance"`
}

// Usd parses the balance as a float, or 0 when it is not a number.
func (b Balance) Usd() float64 {
	f, err := strconv.ParseFloat(strings.TrimSpace(b.UsdBalance), 64)
	if err != nil {
		return 0
	}
	return f
}

// Client reads usage and balance for one provider.
type Client struct {
	provider string
	baseURL  string
	apiKey   string
	http     *http.Client
}

// Config is what the client needs. An empty Provider means none.
type Config struct {
	Provider string
	BaseURL  string
	APIKey   string
}

// DefaultBaseURL is nano-gpt's API root.
const DefaultBaseURL = "https://api.nano-gpt.com/api"

// New returns a client, or one whose calls report ErrNotConfigured. Never nil —
// callers check Configured, and a nil return would make every call site
// defensive.
func New(cfg Config) *Client {
	provider := strings.ToLower(strings.TrimSpace(cfg.Provider))
	if provider == "" {
		provider = ProviderNone
	}
	base := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if base == "" && provider == ProviderNanoGPT {
		base = DefaultBaseURL
	}
	return &Client{
		provider: provider,
		baseURL:  base,
		apiKey:   strings.TrimSpace(cfg.APIKey),
		http:     util.DefaultHTTPClient(),
	}
}

// Configured reports whether this client can make calls at all.
func (c *Client) Configured() bool {
	if c == nil {
		return false
	}
	switch c.provider {
	case ProviderNone, "":
		return false
	case ProviderNanoGPT:
		return c.baseURL != "" && c.apiKey != ""
	default:
		return false
	}
}

// Spend fetches aggregate usage for an inclusive UTC date range. An empty from/to
// asks for the provider default window (the last 30 UTC days for nano-gpt).
func (c *Client) Spend(ctx context.Context, from, to string) (Spend, error) {
	if !c.Configured() {
		return Spend{}, ErrNotConfigured
	}
	u := c.baseURL + "/v1/usage?group_by=day,model"
	if from != "" && to != "" {
		u += "&from=" + from + "&to=" + to
	}
	var out Spend
	// NOTE: usage authenticates with a Bearer token, while check-balance takes
	// x-api-key. Same credential, different header — getting one wrong is a
	// silent 401 that looks like "the feature half works".
	if err := c.get(ctx, u, "Authorization", "Bearer "+c.apiKey, &out); err != nil {
		return Spend{}, err
	}
	return out, nil
}

// FetchBalance reads the account balance.
func (c *Client) FetchBalance(ctx context.Context) (Balance, error) {
	if !c.Configured() {
		return Balance{}, ErrNotConfigured
	}
	var out Balance
	// check-balance is a POST with the key in x-api-key, not Authorization.
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/check-balance", nil)
	if err != nil {
		return Balance{}, err
	}
	req.Header.Set("x-api-key", c.apiKey)
	if err := c.do(req, &out); err != nil {
		return Balance{}, err
	}
	return out, nil
}

// get issues an authenticated GET and decodes into out.
func (c *Client) get(ctx context.Context, url, headerKey, headerVal string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set(headerKey, headerVal)
	return c.do(req, out)
}

// do runs the request and maps status codes to the typed errors above.
func (c *Client) do(req *http.Request, out any) error {
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("usage: request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("usage: read response: %w", err)
	}

	switch resp.StatusCode {
	case http.StatusOK:
		// fall through to decode
	case http.StatusUnauthorized, http.StatusForbidden:
		return ErrUnauthorized
	case http.StatusTooManyRequests:
		return ErrRateLimited
	case http.StatusServiceUnavailable:
		// The provider signals "rollups not built yet" with 503 + usage_not_ready.
		// It resolves itself; callers should treat the snapshot as stale, not broken.
		if strings.Contains(string(body), "usage_not_ready") {
			return ErrNotReady
		}
		return fmt.Errorf("usage: provider unavailable: %s", snippet(body))
	default:
		return fmt.Errorf("usage: unexpected status %d: %s", resp.StatusCode, snippet(body))
	}

	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("usage: decode response: %w", err)
	}
	return nil
}

// snippet shortens a response body for an error message.
func snippet(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > 200 {
		return s[:200] + "…"
	}
	return s
}

// Snapshot is a cached reading plus when it was taken.
type Snapshot struct {
	Spend     Spend
	Balance   Balance
	FetchedAt time.Time
	// Err is the last fetch error, nil when the snapshot is good.
	Err error
}

// Healthy reports whether the snapshot carries usable numbers.
func (s Snapshot) Healthy() bool { return s.Err == nil && !s.FetchedAt.IsZero() }

// Age is how old the snapshot is.
func (s Snapshot) Age(now time.Time) time.Duration {
	if s.FetchedAt.IsZero() {
		return 0
	}
	return now.Sub(s.FetchedAt)
}
