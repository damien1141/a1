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

// B3: strict inbound JSON. Unknown fields are typos or contract drift, not
// data to ignore — every decoded request surface answers 400 with the
// existing "bad request: json: unknown field ..." shape instead of silently
// zeroing the field. These tests pin the three decoder surfaces (the shared
// decodeBody, the two direct-.Unmarshal endpoints, and the persona PUT
// composite) and the two contracts strictness must NOT break: the form
// branch stays lenient, and the legacy body-carried persona id still works.

func TestDecodeBody_UnknownFieldRejected_Differential(t *testing.T) {
	var ok promptRequest
	require.NoError(t, decodeBody(jsonRequest(t, `{"sessionId":"s1","prompt":"hi"}`), &ok),
		"exact shape still decodes")
	assert.Equal(t, "s1", ok.SessionID)

	var bogus promptRequest
	err := decodeBody(jsonRequest(t, `{"sessionId":"s1","prompt":"hi","bogus":1}`), &bogus)
	require.Error(t, err, "unknown field must be rejected")
	assert.Contains(t, err.Error(), `unknown field "bogus"`,
		"the error names the offending field — that is the whole point")

	// The 400 body keeps the existing shape: "bad request: <detail>".
	assert.Contains(t, err.Error(), "bad request:", "handler wraps it as before")

	// A genuinely absent field is unknown, even when a near-miss exists:
	// `message` is what an old client would send if `prompt` were renamed.
	var renamed promptRequest
	err = decodeBody(jsonRequest(t, `{"sessionId":"s1","message":"hi"}`), &renamed)
	require.Error(t, err, "a renamed field is unknown and fails loudly")
	assert.Contains(t, err.Error(), `unknown field "message"`)

	// Case-insensitive matching is Go's encoding/json behavior and strictness
	// does not change it: `sessionID` still binds to sessionId.
	var ci promptRequest
	require.NoError(t, decodeBody(jsonRequest(t, `{"sessionID":"s1","prompt":"hi"}`), &ci),
		"case-insensitive keys still bind")
}

func TestDecodeBody_FormBranchStaysLenient(t *testing.T) {
	// Form clients (htmx values:) may carry extra keys; the form branch
	// picks known keys only and must not start 400ing on extras.
	var req promptRequest
	require.NoError(t, decodeBody(formRequest(t, "sessionId=s1&prompt=hi&extra=ignored"), &req))
	assert.Equal(t, "s1", req.SessionID)
	assert.Equal(t, "hi", req.Prompt)
}

func TestStrictJSON_Kanban_UnknownField400(t *testing.T) {
	srv := newPersonalFixtureProject(t, "personal:\n  enabled: true\n")

	code := doKanban(t, srv, http.MethodPost, "/api/personal/kanban",
		`{"title":"ok card"}`, nil)
	assert.Equal(t, http.StatusOK, code, "known shape still works")

	code = doKanban(t, srv, http.MethodPost, "/api/personal/kanban",
		`{"title":"bad card","colours":"red"}`, nil)
	assert.Equal(t, http.StatusBadRequest, code, "unknown field 400s")

	var first kanbanCardResponse
	require.Equal(t, http.StatusOK, doKanban(t, srv, http.MethodPost, "/api/personal/kanban",
		`{"title":"real card"}`, &first), "the rejected write did not corrupt the board")
}

func TestStrictJSON_Files_UnknownField400(t *testing.T) {
	srv := newFilesServer(t)

	raw := func(body string) int {
		req := httptest.NewRequest(http.MethodPut, "/api/files/write", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		srv.routes().ServeHTTP(rec, req)
		return rec.Code
	}

	path := t.TempDir() + "/hello.go"
	okBody, err := json.Marshal(filesWriteRequest{Path: path, Content: "package x\n"})
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, raw(string(okBody)), "known shape still works")

	assert.Equal(t, http.StatusBadRequest,
		raw(`{"path":"`+path+`","content":"x","encoding":"base64"}`),
		"unknown field 400s")
}

func TestStrictJSON_PersonaPut_Composite(t *testing.T) {
	s, store := newSettingsTestServer(t)
	p, err := store.Create("worker", "work persona", "")
	require.NoError(t, err)

	put := func(pathID, body string) int {
		req := httptest.NewRequest(http.MethodPut, "/api/personas/"+pathID, stringBody(body))
		if pathID != "" {
			req.SetPathValue("id", pathID)
		}
		rec := httptest.NewRecorder()
		s.handleUpdatePersona(rec, req)
		return rec.Code
	}

	// Known fields with a path id: the everyday editor path.
	assert.Equal(t, http.StatusOK, put(p.ID, `{"name":"worker","tagline":"renamed"}`),
		"known shape still works")

	// Unknown field: 400, persona untouched.
	assert.Equal(t, http.StatusBadRequest, put(p.ID, `{"name":"worker","nickname":"bob"}`),
		"unknown field 400s")

	// The legacy body-carried id contract survives strictness: no path id,
	// id in the body. This is the composite's reason to exist.
	other, err := store.Create("second", "second persona", "")
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, put("", `{"id":"`+other.ID+`","name":"second","tagline":"via body id"}`),
		"legacy body-carried id still accepted")

	got, err := store.Get(other.ID)
	require.NoError(t, err)
	assert.Equal(t, "via body id", got.Tagline, "the body id addressed the right persona")
}
