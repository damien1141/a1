package webserver

import (
	"net/http"
	"strings"
	"sync/atomic"
)

// Sub-agent model selector: live on/off for the web surface.
//
// The selector makes a decision-model call before each sub-agent spawn, so a user
// may want it off for a session — a local endpoint with no decision model, a
// latency-sensitive stretch, or simply preferring the static role mapping. The
// TUI has a palette entry for this; this is the same control over HTTP so the web
// GUI's palette can offer it too.
//
// Held on the server rather than per-engine because it is a surface preference,
// like the permission mode: one toggle, every live engine follows.

// agentsSelectorOn is the runtime state. Default true when a candidate pool is
// configured; `agents.models.selector_enabled: false` flips the initial value.
type agentsSelectorState struct {
	on atomic.Bool
}

// agentsSelectorHandler returns the live toggle.
func (s *Server) agentsSelector() *agentsSelectorState {
	if s.agentsSel == nil {
		st := &agentsSelectorState{}
		// nil config (or a project that has not loaded one) means "on when a pool
		// exists" — the pool is the opt-in. Guarded rather than assumed: a nil
		// dereference here would take down the whole server on first palette open.
		on := true
		if s.proj != nil && s.proj.Config() != nil {
			if cfg := s.proj.Config().Agents.Models.SelectorEnabled; cfg != nil && !*cfg {
				on = false
			}
		}
		st.on.Store(on)
		s.agentsSel = st
	}
	return s.agentsSel
}

// handleAgentsSelector reports or sets the selector state.
//
// GET  → {"enabled": bool}
// POST {"enabled": bool} → the new state
func (s *Server) handleAgentsSelector(w http.ResponseWriter, r *http.Request) {
	st := s.agentsSelector()
	if r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, map[string]bool{"enabled": st.on.Load()})
		return
	}

	var req struct {
		Enabled *bool `json:"enabled"`
	}
	if err := decodeBody(r, &req); err != nil {
		writeStatus(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Enabled == nil {
		writeStatus(w, http.StatusBadRequest, "enabled is required (true or false)")
		return
	}
	st.on.Store(*req.Enabled)

	// Tell every open tab so the palette's checkmark stays honest across tabs.
	msg := "Sub-agent model selection: off (static role models)"
	if *req.Enabled {
		msg = "Sub-agent model selection: on (jev picks per task)"
	}
	s.events().publish("", serverEvent{
		Kind:  eventToast,
		Toast: &toastPayload{Level: toastInfo, Message: strings.TrimSpace(msg), Duration: 2500},
	})

	writeJSON(w, http.StatusOK, map[string]bool{"enabled": *req.Enabled})
}
