package mcp

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	rapid "pgregory.net/rapid"
)

// Property: truncate never cuts a UTF-8 sequence in half and never exceeds
// n bytes of original text plus the ellipsis marker.
func TestTruncateStaysValidUTF8(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		// Bias toward multi-byte runes: ASCII-only strings cannot break the cut.
		s := rapid.StringMatching(`[\x20-\x7eÀ-ɞ一-鿿]{0,60}`).Draw(t, "s")
		n := rapid.IntRange(0, 40).Draw(t, "n")
		got := truncate(s, n)
		assert.True(t, utf8.ValidString(got), "truncate(%q, %d) = %q is not valid UTF-8", s, n, got)
		if len(s) <= n {
			assert.Equal(t, s, got)
			return
		}
		assert.LessOrEqual(t, len(got), n+3, "n bytes + 3-byte ellipsis")
		kept := strings.TrimSuffix(got, "…")
		assert.True(t, strings.HasPrefix(s, kept), "kept prefix %q must be a byte prefix of source", kept)
		// A cut may back off at most 3 bytes to reach a rune boundary.
		assert.GreaterOrEqual(t, len(kept), n-3)
	})
}

// Property: sanitizeName never returns empty, maps every rune to the safe
// charset, and preserves the input's rune count (one '_' per unsafe rune).
func TestSanitizeNameCharset(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		name := rapid.StringMatching(`.{0,30}`).Draw(t, "name")
		got := sanitizeName(name)
		assert.NotEmpty(t, got)
		for _, r := range got {
			assert.True(t,
				(r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_',
				"unsafe rune %q in %q", r, got)
		}
		if name == "" {
			assert.Equal(t, "server", got, "empty name falls back to a usable default")
			return
		}
		assert.Equal(t, utf8.RuneCountInString(name), utf8.RuneCountInString(got),
			"sanitizeName must preserve rune count")
	})
}

// Property: CompactServerList mentions every configured server.
func TestCompactServerListCoversAll(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		names := rapid.SliceOf(rapid.StringMatching(`[a-z][a-z0-9-]{0,10}`)).Draw(t, "names")
		got := CompactServerList(names)
		if len(names) == 0 {
			assert.Equal(t, "(no mcp servers configured)", got)
			return
		}
		for i, n := range names {
			assert.Contains(t, got, n, "server %d (%q) missing from %q", i, n, got)
		}
	})
}

// Property: an SSE body of "data: " frames parses to the response frame;
// interleaved notifications and junk are skipped; a bare JSON body parses
// directly.
func TestParseHTTPOrSSEBody(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		id := rapid.Int64Range(1, 1<<30).Draw(t, "id")
		result := map[string]any{"payload": rapid.StringMatching(`.{0,20}`).Draw(t, "result")}
		resultRaw, err := json.Marshal(result)
		require.NoError(t, err)
		resp := jsonRPCResponse{ID: float64(id), Result: resultRaw}
		frame, err := json.Marshal(resp)
		require.NoError(t, err)

		// Interleave a notification and a junk line before the response.
		var b strings.Builder
		b.WriteString("event: message\n")
		b.WriteString(`data: {"jsonrpc":"2.0","method":"notifications/message"}` + "\n")
		b.WriteString("not json at all\n")
		b.WriteString("data: " + string(frame) + "\n")
		b.WriteString("\n")

		got, err := parseHTTPOrSSEBody([]byte(b.String()))
		require.NoError(t, err)
		assert.Equal(t, float64(id), got.ID, "response frame must win over the notification")
		assert.JSONEq(t, string(resultRaw), string(got.Result))

		// Bare JSON body.
		got2, err := parseHTTPOrSSEBody(frame)
		require.NoError(t, err)
		assert.Equal(t, float64(id), got2.ID)
	})
}

// Property: marshalRequest emits a single-line frame carrying the method and
// the id, for arbitrary method names and JSON-escapable params.
func TestMarshalRequestFrameContract(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		method := rapid.StringMatching(`[a-z0-9/_.-]{1,30}`).Draw(t, "method")
		params := map[string]any{
			"str": rapid.StringMatching(`.{0,20}`).Draw(t, "s"),
			"num": rapid.IntRange(-1000, 1000).Draw(t, "n"),
		}
		frame, err := marshalRequest(7, method, params)
		require.NoError(t, err)
		assert.NotContains(t, string(frame), "\n", "frame must be single-line")
		var doc map[string]any
		require.NoError(t, json.Unmarshal(frame, &doc))
		assert.Equal(t, "2.0", doc["jsonrpc"])
		assert.Equal(t, method, doc["method"])
		assert.Equal(t, float64(7), doc["id"])
	})
}

// Property: resultOrError surfaces server errors verbatim and returns the
// result payload otherwise.
func TestResultOrError(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		msg := rapid.StringMatching(`[a-z ]{1,20}`).Draw(t, "msg")
		id := float64(1)
		rpc := jsonRPCResponse{ID: id}
		rpc.Error = &jsonRPCError{Code: -32000, Message: msg}
		_, err := resultOrError("tools/call", rpc)
		require.Error(t, err)
		assert.Contains(t, err.Error(), msg)

		payload, err := json.Marshal(map[string]any{"ok": true})
		require.NoError(t, err)
		rpc.Error = nil
		rpc.Result = payload
		got, err := resultOrError("tools/list", rpc)
		require.NoError(t, err)
		assert.JSONEq(t, string(payload), string(got))
	})
}
