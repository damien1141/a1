package permission

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	rapid "pgregory.net/rapid"
)

// commitOp is one step of the EffectLog algebra: commit, or a query.
type commitOp struct {
	tool  string
	token string
}

// Property: the EffectLog is a faithful append-only record — Has/Count/Len/
// Entries/Support/CheckRequiredEffects/CheckNoPrior all agree with a plain
// reference multiset built from the same commits, for any interleaving.
func TestEffectLogAlgebra(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		ops := rapid.SliceOfN(rapid.Custom(func(t *rapid.T) commitOp {
			return commitOp{
				tool:  rapid.StringMatching(`[a-z_]{1,8}`).Draw(t, "tool"),
				token: rapid.StringMatching(`[a-z0-9_-]{0,6}`).Draw(t, "token"),
			}
		}), 0, 40).Draw(t, "ops")

		log := NewEffectLog()
		// Reference state: token → count, plus commit order.
		refCount := map[string]int{}
		var refOrder []EffectEntry
		for _, op := range ops {
			log.Commit(op.tool, op.token)
			if op.token != "" {
				refCount[op.token]++
				refOrder = append(refOrder, EffectEntry{Tool: op.tool, EffectToken: op.token})
			}
		}

		assert.Equal(t, len(refOrder), log.Len())
		if len(refOrder) == 0 {
			assert.Empty(t, log.Entries())
		} else {
			assert.Equal(t, refOrder, log.Entries(), "Entries must be the commit order")
		}

		for token, count := range refCount {
			assert.True(t, log.Has(token))
			assert.Equal(t, count, log.Count(token))
		}
		// Tokens never committed are absent.
		absent := rapid.StringMatching(`[a-z0-9_-]{1,6}`).Draw(t, "absent")
		if refCount[absent] == 0 {
			assert.False(t, log.Has(absent))
			assert.Equal(t, 0, log.Count(absent))
			assert.NoError(t, log.CheckNoPrior(absent))
			assert.Error(t, log.CheckRequiredEffects([]string{absent}))
		}
		// Empty tokens are ignored by Commit and by every query.
		assert.False(t, log.Has(""))
		assert.Equal(t, 0, log.Count(""))
		assert.NoError(t, log.CheckNoPrior(""))
		assert.NoError(t, log.CheckRequiredEffects(nil))

		// CheckRequiredEffects agrees with the reference multiset.
		req := rapid.SliceOf(rapid.StringMatching(`[a-z0-9_-]{1,6}`)).Draw(t, "required")
		wantOK := true
		for _, token := range req {
			if refCount[token] == 0 {
				wantOK = false
				break
			}
		}
		if wantOK {
			assert.NoError(t, log.CheckRequiredEffects(req))
		} else {
			assert.Error(t, log.CheckRequiredEffects(req))
		}

		// Support is exactly the set of committed tokens.
		support := map[string]bool{}
		for _, e := range log.Entries() {
			support[e.EffectToken] = true
		}
		assert.ElementsMatch(t, keysOf(support), log.Support())
	})
}

// Property: concurrent commits and queries never race and never lose or
// duplicate an entry (run under -race).
func TestEffectLogConcurrentCommits(t *testing.T) {
	batches := [][]string{
		{"aa", "bb", "cc", "aa", "bb"},
		{"x1", "x2", "x3", "x1", "x1", "x2"},
		{"only"},
		{},
	}
	for _, batch := range batches {
		log := NewEffectLog()
		const workers = 8
		var wg sync.WaitGroup
		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := range batch {
					log.Commit("tool", batch[i])
					_ = log.Has(batch[i])
					_ = log.Count(batch[i])
					_ = log.CheckRequiredEffects(batch)
				}
			}()
		}
		wg.Wait()
		// Each of the `workers` goroutines commits the whole batch.
		require.Equal(t, workers*len(batch), log.Len(), "every commit must land exactly once")
		for _, token := range batch {
			assert.Equal(t, workers*countIn(batch, token), log.Count(token))
		}
	}
}

func countIn(s []string, v string) int {
	n := 0
	for _, x := range s {
		if x == v {
			n++
		}
	}
	return n
}

func keysOf(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
