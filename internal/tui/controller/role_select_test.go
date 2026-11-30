package controller

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/damien1141/a1/internal/job"
	"github.com/damien1141/a1/internal/llm"
	"github.com/damien1141/a1/internal/llm/jev"
)

// choiceStub answers a choice question with one option name.
type choiceStub struct {
	name       string
	confidence float64
	err        error
}

func (s choiceStub) SystemOneWithOptions(_ context.Context, _ any, qs jev.Questions, _ jev.Options) (jev.Response, error) {
	if s.err != nil {
		return jev.Response{}, s.err
	}
	answers := make(map[string]jev.Answer, len(qs))
	for name := range qs {
		answers[name] = jev.Answer{
			Type:       jev.AnswerChoice,
			Choice:     s.name,
			Confidence: s.confidence,
		}
	}
	return jev.Response{Answers: answers}, nil
}

func pool() []roleCandidate {
	return []roleCandidate{
		{Name: "cheap-fast", Description: "small and quick; good for locating files and mechanical edits"},
		{Name: "strong-reasoner", Description: "strong at reasoning over large diffs and subtle bugs"},
	}
}

// TestRoleSelector_PicksPerTask_Positive: the point of the feature — a task-aware
// choice beats a fixed mapping.
//
// Confidence 0.32 is the MEASURED value the wire returns for a clear pick; using
// 0.9 here would hide a floor that rejects real answers, which is exactly what the
// 0.60 floor did.
func TestRoleSelector_PicksPerTask_Positive(t *testing.T) {
	s := &roleSelector{asker: choiceStub{name: "cheap-fast", confidence: 0.32}, timeout: roleSelectTimeout}
	got := s.Choose(context.Background(), job.RoleExplore, "find where the config is parsed", pool())
	assert.Equal(t, "cheap-fast", got)
}

// TestRoleSelector_SingleCandidateSkipsTheCall_Negative: a one-entry pool has
// nothing to decide, and a round trip to learn that is pure waste.
func TestRoleSelector_SingleCandidateSkipsTheCall_Negative(t *testing.T) {
	s := &roleSelector{asker: choiceStub{name: "cheap-fast", confidence: 0.9}, timeout: roleSelectTimeout}
	got := s.Choose(context.Background(), job.RoleExplore, "any task",
		[]roleCandidate{{Name: "only-one"}})
	assert.Empty(t, got, "no call, no override — the static mapping applies")
}

// TestRoleSelector_HallucinatedNameRejected_Negative: only a configured candidate
// may win. A model naming something else must not route a spawn anywhere.
func TestRoleSelector_HallucinatedNameRejected_Negative(t *testing.T) {
	s := &roleSelector{asker: choiceStub{name: "gpt-imaginary", confidence: 0.99}, timeout: roleSelectTimeout}
	got := s.Choose(context.Background(), job.RoleReview, "review this", pool())
	assert.Empty(t, got, "an unknown name falls back to the static mapping")
}

// TestRoleSelector_IndecisiveFallsBack_Negative: a coin-flip pick must not override
// a mapping the user wrote.
//
// The value matters: the wire returns 0.32 for a CLEAR pick, so the old 0.3 here
// was not testing indecision — it was testing the floor, which is why lowering the
// floor broke it. 0.1 is genuinely undecided.
func TestRoleSelector_IndecisiveFallsBack_Negative(t *testing.T) {
	s := &roleSelector{asker: choiceStub{name: "cheap-fast", confidence: 0.1}, timeout: roleSelectTimeout}
	got := s.Choose(context.Background(), job.RoleExplore, "a task", pool())
	assert.Empty(t, got)
}

// TestRoleSelector_ErrorFallsBack_Negative is the load-bearing fallback: the
// selector can only improve on the static mapping, never replace it.
func TestRoleSelector_ErrorFallsBack_Negative(t *testing.T) {
	s := &roleSelector{asker: choiceStub{err: errors.New("connection refused")}, timeout: roleSelectTimeout}
	got := s.Choose(context.Background(), job.RoleExplore, "a task", pool())
	assert.Empty(t, got)
}

// TestRoleSelector_NoSelectorIsInert_Negative: unconfigured JEV is the common case.
func TestRoleSelector_NoSelectorIsInert_Negative(t *testing.T) {
	var s *roleSelector
	assert.Empty(t, s.Choose(context.Background(), job.RoleExplore, "a task", pool()))
}

// TestRoleCandidatesFor_ResolvesAndSkipsUnknown_Differential: candidates resolve
// against configured models, and a name that does not exist is dropped rather than
// producing a candidate with no config behind it.
func TestRoleCandidatesFor_ResolvesAndSkipsUnknown_Differential(t *testing.T) {
	cfg := []llm.ModelConfig{
		{Name: "a", Description: "cheap"},
		{Name: "b", Description: "strong"},
	}
	got := roleCandidatesFor(cfg, []string{"b", "missing", "a"})
	assert.Equal(t, []roleCandidate{
		{Name: "b", Description: "strong"},
		{Name: "a", Description: "cheap"},
	}, got)
}

// TestSpawnTaskContext_RoundTrip_Positive: the task text reaches modelForRole.
func TestSpawnTaskContext_RoundTrip_Positive(t *testing.T) {
	ctx := WithSpawnTask(context.Background(), "locate the parser")
	assert.Equal(t, "locate the parser", spawnTaskFrom(ctx))
	assert.Empty(t, spawnTaskFrom(context.Background()), "no task means the static mapping")
}
