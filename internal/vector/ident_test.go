package vector

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestIdentifierParts(t *testing.T) {
	assert.Equal(t, []string{"timeout", "seconds"}, IdentifierParts("timeoutSeconds"))
	assert.Equal(t, []string{"max", "retries"}, IdentifierParts("max_retries"))
	assert.Equal(t, []string{"http", "client"}, IdentifierParts("HTTPClient"),
		"an acronym run stays one part, and the last capital starts the next")
	assert.Equal(t, []string{"plain"}, IdentifierParts("plain"))
	assert.Empty(t, IdentifierParts(""))
}

func TestIdentifierBoost(t *testing.T) {
	// A query part equal to a token's part is the strong case; a part merely
	// contained in a token is weaker; no match scores 0.
	assert.Equal(t, 1.0, identifierBoost("set timeoutSeconds", "timeout"),
		"timeoutSeconds splits into timeout+seconds, so timeout is a whole part")
	assert.Equal(t, 0.5, identifierBoost("timeouts are set", "timeout"),
		"timeouts has no boundary after timeout, so it is a substring only")
	assert.Equal(t, 0.0, identifierBoost("unrelated text", "timeout"))
	// Short parts carry no signal.
	assert.Equal(t, 0.0, identifierBoost("a of to", "a"))
}

func TestContainsAny(t *testing.T) {
	tokens := []string{"timeoutseconds", "other"}
	assert.True(t, containsAny(tokens, "timeout"))
	assert.False(t, containsAny(tokens, "missing"))
}