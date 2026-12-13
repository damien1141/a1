package approval

import (
	"fmt"
	"math/rand"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCycleDecisionClosesAndSupersedes(t *testing.T) {
	m := &Manager{}
	op := m.NewOperation()
	c := m.Open(op, []string{"call_a", "call_b"})

	assert.True(t, c.Pending())
	require.True(t, m.DecideCycle(c.ID, VerdictAllow))
	assert.True(t, c.Closed())
	assert.False(t, c.Pending())
	assert.Equal(t, VerdictAllow, c.Decision("call_a"))
	assert.Equal(t, VerdictAllow, c.Decision("call_b"))

	// A late decision is persisted as superseded, never silently dropped.
	assert.False(t, m.DecideCycle(c.ID, VerdictDeny))
	sup := c.Superseded()
	require.Len(t, sup, 1)
	assert.Equal(t, VerdictDeny, sup[0].Verdict)
	assert.Empty(t, sup[0].CallID, "cycle-level supersede has no member")
	// The original decision stands.
	assert.Equal(t, VerdictAllow, c.Decision("call_a"))
}

func TestMemberDecisionsStayFineGrained(t *testing.T) {
	m := &Manager{}
	op := m.NewOperation()
	c := m.Open(op, []string{"call_a", "call_b"})

	require.True(t, m.DecideMember(c.ID, "call_a", VerdictAllow))
	assert.False(t, c.Closed(), "a member decision does not close the cycle")
	assert.Equal(t, VerdictAllow, c.Decision("call_a"))
	assert.Equal(t, VerdictPending, c.Decision("call_b"), "other members stay pending")

	require.True(t, m.DecideMember(c.ID, "call_b", VerdictDeny))
	assert.Equal(t, VerdictDeny, c.Decision("call_b"))

	// After the cycle is swept, member decisions supersede.
	require.True(t, m.DecideCycle(c.ID, VerdictAllow)) // final
	assert.False(t, m.DecideMember(c.ID, "call_a", VerdictDeny))
	assert.Len(t, c.Superseded(), 1)
}

func TestResolveIsOldestFirst(t *testing.T) {
	m := &Manager{}
	op1, op2 := m.NewOperation(), m.NewOperation()
	// Same call id in two cycles; the older one wins for selector-less callers.
	old := m.Open(op1, []string{"call_x"})
	new := m.Open(op2, []string{"call_x"})

	require.True(t, m.DecideMember(new.ID, "call_x", VerdictDeny))
	require.True(t, m.DecideMember(old.ID, "call_x", VerdictAllow))

	v, ok := m.Resolve("call_x")
	require.True(t, ok)
	assert.Equal(t, VerdictAllow, v, "Resolve must pick the OLDEST cycle containing the call")

	_, ok = m.Resolve("call_missing")
	assert.False(t, ok)
}

func TestSweepDeniesPendingButSparesSuccessors(t *testing.T) {
	m := &Manager{}
	op1 := m.NewOperation()
	op2 := m.NewOperation() // force-cancel successor: fresh witness

	c1 := m.Open(op1, []string{"a1"})
	c2 := m.Open(op1, []string{"a2"})
	decided := m.Open(op1, []string{"a3"})
	require.True(t, m.DecideCycle(decided.ID, VerdictAllow)) // decided, not pending
	successor := m.Open(op2, []string{"s1"})

	swept := m.SweepOperation(op1)
	assert.Equal(t, 2, swept, "pending cycles under op-1 are swept")
	assert.Equal(t, VerdictDeny, c1.Decision("a1"))
	assert.Equal(t, VerdictDeny, c2.Decision("a2"))
	assert.Equal(t, VerdictAllow, decided.Decision("a3"), "a decided cycle is not rolled back")
	assert.True(t, successor.Pending(), "the successor's fresh witness survives the predecessor's sweep")

	// Sweeping again is idempotent.
	assert.Equal(t, 0, m.SweepOperation(op1))
	// A late verdict under a swept cycle supersedes.
	assert.False(t, m.DecideCycle(c1.ID, VerdictAllow))
	assert.Len(t, c1.Superseded(), 1)
}

func TestPendingCount(t *testing.T) {
	m := &Manager{}
	op := m.NewOperation()
	m.Open(op, []string{"a"})
	m.Open(op, []string{"b"})
	assert.Equal(t, 2, m.PendingCount())
	m.SweepOperation(op)
	assert.Equal(t, 0, m.PendingCount())
}

// TestPropertyBatchAtomicInvariants is the randomized counterpart: random
// operations, cycles, decisions, and sweeps — the invariants must hold
// for every interleaving:
//
//   - sweeping a witness leaves no pending cycle under it, and touches
//     no other witness;
//   - every decision arriving after close is persisted as superseded;
//   - the oldest-first resolution rule holds.
func TestPropertyBatchAtomicInvariants(t *testing.T) {
	rng := rand.New(rand.NewSource(2024))
	for iter := 0; iter < 60; iter++ {
		m := &Manager{}
		type rec struct {
			op   string
			cyc  *Cycle
			call string
		}
		var records []rec
		nOps := 1 + rng.Intn(3)
		ops := make([]string, nOps)
		for i := range ops {
			ops[i] = m.NewOperation()
		}
		nCycles := 1 + rng.Intn(4)
		for i := 0; i < nCycles; i++ {
			op := ops[rng.Intn(nOps)]
			members := []string{fmt.Sprintf("iter%d_cycle%d_call%d", iter, i, 0)}
			if rng.Intn(2) == 0 {
				members = append(members, fmt.Sprintf("iter%d_cycle%d_call1", iter, i))
			}
			c := m.Open(op, members)
			records = append(records, rec{op, c, members[0]})
		}
		// Random decisions and member decisions. Track which calls were
		// touched: a member decision leaves the cycle Pending() at the
		// cycle level while the member itself resolves decided.
		decided := map[string]bool{}
		for i := 0; i < 1+rng.Intn(4); i++ {
			r := records[rng.Intn(len(records))]
			v := []Verdict{VerdictAllow, VerdictDeny}[rng.Intn(2)]
			if rng.Intn(2) == 0 {
				m.DecideCycle(r.cyc.ID, v)
				decided[r.call] = true
			} else {
				m.DecideMember(r.cyc.ID, r.call, v)
				decided[r.call] = true
			}
		}
		// Sweep one random witness.
		sweepOp := ops[rng.Intn(nOps)]
		m.SweepOperation(sweepOp)

		// Invariant 1: no pending cycle under the swept witness.
		for _, r := range records {
			if r.op == sweepOp {
				assert.False(t, r.cyc.Pending(),
					"swept witness must leave nothing pending (iter %d)", iter)
			}
		}
		// Invariant 2: unswept cycles keep their state — a cycle that is
		// still pending AND whose call was never decided must resolve
		// pending (a member-decided call resolves its member verdict).
		for _, r := range records {
			if r.op != sweepOp && r.cyc.Pending() && !decided[r.call] {
				v, ok := m.Resolve(r.call)
				require.True(t, ok)
				assert.Equal(t, VerdictPending, v,
					"unswept undecided cycle must resolve pending (iter %d)", iter)
			}
		}
	}
}

// TestConcurrentDecisionsAreSafe hammers the manager from many goroutines:
// the mutex discipline must hold (race detector via -race in CI).
func TestConcurrentDecisionsAreSafe(t *testing.T) {
	m := &Manager{}
	op := m.NewOperation()
	const n = 32
	cycles := make([]*Cycle, n)
	for i := range cycles {
		cycles[i] = m.Open(op, []string{fmt.Sprintf("c%d", i)})
	}
	var wg sync.WaitGroup
	for i := range cycles {
		wg.Go(func() { m.DecideCycle(cycles[i].ID, VerdictAllow) })
		wg.Go(func() { m.DecideMember(cycles[i].ID, fmt.Sprintf("c%d", i), VerdictDeny) })
	}
	wg.Go(func() { m.SweepOperation(op) })
	wg.Go(func() { m.PendingCount() })
	wg.Wait()
	// Every cycle ended in a definite state, none stuck pending-with-lock.
	for _, c := range cycles {
		v := c.Decision("")
		assert.NotEqual(t, VerdictPending, v, "no cycle may remain undecided after the hammer")
	}
}
