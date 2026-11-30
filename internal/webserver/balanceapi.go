package webserver

import (
	"net/http"

	"github.com/damien1141/a1/internal/usage"
)

// balanceAPI reports the provider's remaining balance for the web rail.
//
// Distinct from usageapi.go, which serves the session-activity heatmap from the
// vault. This reads the PROVIDER's own accounting — the only place a refund or a
// cached-read discount is already applied.
//
// Balance only, deliberately. Today's spend was tried in the TUI and removed: it
// answers a question nobody asked while taking width the context readout needs.
// "What is left" is the number you can act on.
//
// Returns {"enabled": false} rather than an error when usage is unconfigured, so
// the surface hides the readout instead of showing a failure it cannot fix.
func (s *Server) handleBalance(w http.ResponseWriter, _ *http.Request) {
	if s.usagePoller == nil {
		writeJSON(w, http.StatusOK, map[string]any{"enabled": false})
		return
	}
	snap := s.usagePoller.Snapshot()
	writeJSON(w, http.StatusOK, map[string]any{
		"enabled": true,
		"label":   usage.SpendLabel(snap, s.usageBudgetUsd),
		// balance is the raw number so the client can hide on it without parsing
		// the label back apart.
		"balance": snap.Balance.Usd(),
		"healthy": snap.Healthy(),
	})
}
