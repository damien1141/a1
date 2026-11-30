package eval

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestIsRetryableLimit_MatchesProviderPhrasings_Differential pins the two
// directions that matter: rate limits are waited out, everything else is not.
//
// Getting this wrong in the permissive direction is expensive — retrying a task
// the model genuinely could not solve triples the cost for the same answer, and
// retrying a compile failure hides a real result. So the match is deliberately
// narrow.
func TestIsRetryableLimit_MatchesProviderPhrasings_Differential(t *testing.T) {
	retryable := []string{
		"LLM API error (429): Provider returned error",
		"LLM API error (429): Rate limit exceeded",
		"too many requests, slow down",
		"Rate Limit Exceeded",
	}
	for _, msg := range retryable {
		assert.True(t, isRetryableLimit(msg), "should retry: %q", msg)
	}

	terminal := []string{
		"agent: model returned no content after 3 attempts (empty-response guard)",
		"./main.go:12:5: undefined: Foo",
		"context canceled",
		"LLM API error (401): unauthorized",
		"",
	}
	for _, msg := range terminal {
		assert.False(t, isRetryableLimit(msg), "must NOT retry: %q", msg)
	}
}

// TestRetryLimit_BoundsAttempts_Negative: a suite that retries forever hides an
// exhausted quota.
func TestRetryLimit_BoundsAttempts_Negative(t *testing.T) {
	assert.Equal(t, 3, retryLimit)
	assert.Greater(t, retryLimit, 1, "one attempt is not a retry")
}
