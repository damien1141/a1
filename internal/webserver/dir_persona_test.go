package webserver

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/damien1141/a1/internal/persona"
)

// Per-directory persona memory: switching (or creating) a persona in a
// directory records it; loading into that directory brings it back, and
// the record wins over the global registry's active persona.
func TestPerDirectoryPersonaMemory(t *testing.T) {
	s, store, proj, _ := newPersonaProofServer(t)

	// 1. Create a persona through the real handler: creation activates,
	//    so it must also record for this directory.
	rec := httptest.NewRecorder()
	s.handleCreatePersona(rec, httptest.NewRequest(http.MethodPost, "/api/personas",
		jsonBody(t, map[string]string{"name": "gf"})))
	require.Equal(t, http.StatusCreated, rec.Code, "create failed: %s", rec.Body.String())
	var created struct{ Persona personaDTO }
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &created))
	gfID := created.Persona.ID

	// The directory recorded the new persona immediately.
	id, ok := store.DirActiveGet(proj.Root())
	require.True(t, ok, "creating a persona records it for the directory")
	assert.Equal(t, gfID, id)

	// 2. An explicit switch records too.
	switchPersona(t, s, gfID)
	id, ok = store.DirActiveGet(proj.Root())
	require.True(t, ok)
	assert.Equal(t, gfID, id)

	// 3. GET /api/personas/active resolves through the directory record.
	rec = httptest.NewRecorder()
	s.handleGetActivePersona(rec, httptest.NewRequest(http.MethodGet, "/api/personas/active", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	var active struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &active))
	assert.Equal(t, gfID, active.ID, "the directory's persona is who it is talking to")

	// 4. Global drift: the registry's active moves elsewhere (e.g. a
	//    switch made from another surface) — the directory record still
	//    wins.
	require.NoError(t, store.SetActive(persona.DefaultPersonaID))
	rec = httptest.NewRecorder()
	s.handleGetActivePersona(rec, httptest.NewRequest(http.MethodGet, "/api/personas/active", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &active))
	assert.Equal(t, gfID, active.ID, "per-directory beats global")

	// 5. A directory with no record falls back to the global active.
	_, ok = store.DirActiveGet("/some/other/dir")
	assert.False(t, ok)
}

// TestDirPersonaStaleRecordFallsBackGlobal: a record naming a deleted
// persona falls back to the global active rather than erroring.
func TestDirPersonaStaleRecordFallsBackGlobal(t *testing.T) {
	s, store, proj, _ := newPersonaProofServer(t)

	rec := httptest.NewRecorder()
	s.handleCreatePersona(rec, httptest.NewRequest(http.MethodPost, "/api/personas",
		jsonBody(t, map[string]string{"name": "temp"})))
	require.Equal(t, http.StatusCreated, rec.Code)
	var created struct{ Persona personaDTO }
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &created))
	tempID := created.Persona.ID

	// Delete the persona underneath the record.
	require.NoError(t, store.Delete(tempID))

	// The resolver falls back to the global active without erroring.
	p, err := s.activePersonaForDir()
	require.NoError(t, err)
	assert.NotEqual(t, tempID, p.ID)

	_ = proj
}

func jsonBody(t *testing.T, v any) io.Reader {
	t.Helper()
	data, err := json.Marshal(v)
	require.NoError(t, err)
	return strings.NewReader(string(data))
}
