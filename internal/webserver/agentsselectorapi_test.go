package webserver

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// selectorServer builds a Server with the minimum the handler needs.
func selectorServer(t *testing.T) *Server {
	t.Helper()
	return &Server{}
}

// TestAgentsSelector_DefaultsOn_Positive: with no config opinion the selector is
// on, because a configured candidate pool is itself the opt-in.
func TestAgentsSelector_DefaultsOn_Positive(t *testing.T) {
	s := selectorServer(t)
	assert.True(t, s.agentsSelector().on.Load())
}

// TestAgentsSelector_GetAndSet_RoundTrip: GET reports, POST changes, GET agrees —
// so a reloaded tab shows the live state.
func TestAgentsSelector_GetAndSet_RoundTrip(t *testing.T) {
	s := selectorServer(t)

	req := httptest.NewRequest(http.MethodPost, "/api/agents-selector",
		strings.NewReader(`{"enabled":false}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	s.handleAgentsSelector(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	var out map[string]bool
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out))
	assert.False(t, out["enabled"])

	// GET now agrees.
	req = httptest.NewRequest(http.MethodGet, "/api/agents-selector", nil)
	rec = httptest.NewRecorder()
	s.handleAgentsSelector(rec, req)
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out))
	assert.False(t, out["enabled"], "the toggle survives to the next read")
}

// TestAgentsSelector_MissingFieldRejected_Negative: a POST without `enabled` is a
// client error, not a silent no-op that looks like it worked.
func TestAgentsSelector_MissingFieldRejected_Negative(t *testing.T) {
	s := selectorServer(t)
	req := httptest.NewRequest(http.MethodPost, "/api/agents-selector",
		strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	s.handleAgentsSelector(rec, req)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Contains(t, rec.Body.String(), "enabled is required")
}
