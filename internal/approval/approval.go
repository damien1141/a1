// Package approval implements Turnstone's batch-atomic approval gate
// (docs/judge.md §approval cycles), a1-shaped.
//
// The problem: a1 executes read-only tool batches concurrently
// (executor.runConcurrent), so a batch whose calls each require Ask fires
// N prompts for one decision. Turnstone's answer: the whole batch is ONE
// approval unit — a cycle — with these properties:
//
//   - Each cycle owns its event, result, verdict set, and a stable
//     cycle_id; a decision targets exactly one cycle by id, or a single
//     member by call_id.
//   - Selector-less resolution (legacy callers that know only a call_id)
//     resolves to the OLDEST cycle containing it.
//   - Workstream stop/close performs a denial sweep over all cycles
//     belonging to the cancelled operation.
//   - A force-cancel successor registers a cycle with a FRESH operation
//     witness, so a predecessor's late sweep cannot deny it.
//   - Verdicts arriving after a cycle closed (swept, decided, or
//     superseded) are persisted as Superseded — never silently dropped,
//     so the audit trail shows the race happened.
//
// The workstream state machine (attention/evaluation/running) from
// judge.md is intentionally NOT ported: a1 has no task-agent state
// display yet. Pending() gives the raw counts any future surface needs.
package approval

import (
	"fmt"
	"sync"
)

// Verdict is the outcome of an approval decision.
type Verdict int

const (
	// VerdictPending: no decision yet.
	VerdictPending Verdict = iota
	// VerdictAllow: approved.
	VerdictAllow
	// VerdictDeny: refused.
	VerdictDeny
	// VerdictSuperseded: a decision arrived after the cycle closed
	// (swept or decided); persisted so the race stays visible.
	VerdictSuperseded
)

func (v Verdict) String() string {
	switch v {
	case VerdictAllow:
		return "allow"
	case VerdictDeny:
		return "deny"
	case VerdictSuperseded:
		return "superseded"
	default:
		return "pending"
	}
}

// Cycle is one approval unit: a batch of member calls decided together.
type Cycle struct {
	ID          string   // stable identifier (c1, c2, ...)
	OperationID string   // the operation witness this cycle belongs to
	Members     []string // member call IDs

	mu             sync.Mutex
	verdict        Verdict            // cycle-level decision
	memberVerdicts map[string]Verdict // per-member overrides
	closed         bool
	superseded     []SupersededRecord // late verdicts kept for the audit trail
}

// SupersededRecord is a verdict that arrived after the cycle closed.
type SupersededRecord struct {
	CallID  string // "" for a cycle-level decision
	Verdict Verdict
}

// Decision reports the effective verdict for a member: the member
// override if set, else the cycle verdict, else pending.
func (c *Cycle) Decision(callID string) Verdict {
	c.mu.Lock()
	defer c.mu.Unlock()
	if v, ok := c.memberVerdicts[callID]; ok {
		return v
	}
	return c.verdict
}

// Closed reports whether the cycle is decided or swept.
func (c *Cycle) Closed() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.closed
}

// Pending reports whether the cycle still awaits a decision.
func (c *Cycle) Pending() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return !c.closed && c.verdict == VerdictPending
}

// Superseded returns the late verdicts persisted after closing.
func (c *Cycle) Superseded() []SupersededRecord {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]SupersededRecord, len(c.superseded))
	copy(out, c.superseded)
	return out
}

// decide applies v to the cycle or one member. A cycle-level decision
// (callID == "") is final: it closes the cycle, and anything arriving
// later is recorded as superseded. Member decisions stay fine-grained
// and do not close — but only while the cycle is open; once closed
// (decided or swept) they supersede too.
func (c *Cycle) decide(callID string, v Verdict) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		c.superseded = append(c.superseded, SupersededRecord{CallID: callID, Verdict: v})
		return false
	}
	if callID == "" {
		c.verdict = v
		c.closed = true
		return true
	}
	if c.memberVerdicts == nil {
		c.memberVerdicts = map[string]Verdict{}
	}
	c.memberVerdicts[callID] = v
	return true
}

// close ends the cycle with a cycle-level verdict (used by sweeps).
func (c *Cycle) close(v Verdict) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return
	}
	c.verdict = v
	c.closed = true
}

// Manager owns the live cycles of one workstream.
type Manager struct {
	mu     sync.Mutex
	cycles []*Cycle
	ids    int
	ops    int
}

// NewOperation mints a fresh operation witness. A force-cancel successor
// registers through a new witness, so a predecessor's late sweep cannot
// reach it.
func (m *Manager) NewOperation() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ops++
	return fmt.Sprintf("op-%d", m.ops)
}

// Open registers a new cycle covering the member call IDs under the
// given operation witness.
func (m *Manager) Open(operationID string, members []string) *Cycle {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ids++
	c := &Cycle{
		ID:          fmt.Sprintf("c%d", m.ids),
		OperationID: operationID,
		Members:     append([]string(nil), members...),
	}
	m.cycles = append(m.cycles, c)
	return c
}

// DecideCycle applies a decision to a whole cycle by id.
func (m *Manager) DecideCycle(cycleID string, v Verdict) bool {
	c := m.find(cycleID)
	if c == nil {
		return false
	}
	return c.decide("", v)
}

// DecideMember applies a decision to exactly one member of a cycle.
func (m *Manager) DecideMember(cycleID, callID string, v Verdict) bool {
	c := m.find(cycleID)
	if c == nil {
		return false
	}
	return c.decide(callID, v)
}

// Resolve is the selector-less path: a caller that knows only a call_id
// gets the decision from the OLDEST cycle containing it (Turnstone's
// legacy-client rule).
func (m *Manager) Resolve(callID string) (Verdict, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, c := range m.cycles { // oldest first: append order
		for _, member := range c.Members {
			if member == callID {
				return c.Decision(callID), true
			}
		}
	}
	return VerdictPending, false
}

// SweepOperation performs the workstream-wide denial sweep: every cycle
// under the given operation witness that is still pending is closed with
// Deny. Cycles under a different (e.g. successor) witness are untouched.
// Returns the number of cycles swept.
func (m *Manager) SweepOperation(operationID string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	swept := 0
	for _, c := range m.cycles {
		if c.OperationID != operationID {
			continue
		}
		if c.Pending() {
			c.close(VerdictDeny)
			swept++
		}
	}
	return swept
}

// PendingCount reports how many cycles still await a decision — the raw
// number any future attention/evaluation state display would need.
func (m *Manager) PendingCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, c := range m.cycles {
		if c.Pending() {
			n++
		}
	}
	return n
}

func (m *Manager) find(cycleID string) *Cycle {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, c := range m.cycles {
		if c.ID == cycleID {
			return c
		}
	}
	return nil
}
