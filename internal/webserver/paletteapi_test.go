package webserver

import (
	"encoding/json"
	"net/http"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The palette picker's contract (palette plumbing in themeapi.go): PUT
// /api/palette writes web.palette to config.yaml, the very next page serve
// stamps data-palette onto the document, "classic" removes the key and the
// stamp reverts, and the PUT composes the CSRF guard like every other
// mutating verb. Same rulings as the theme: a UI preference, not personal
// data — guard-only, no personalGate.

func TestPalettePutPersistsAndStamps_Positive(t *testing.T) {
	srv := newPersonalFixtureProject(t, "personal:\n  enabled: false\n")

	rec := doTheme(t, srv, http.MethodPut, "/api/palette", `{"palette":"frosted"}`, "")
	require.Equal(t, http.StatusOK, rec.Code)
	var resp map[string]string
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	assert.Equal(t, "frosted", resp["palette"])

	data, err := os.ReadFile(themeConfigPath(t))
	require.NoError(t, err)
	assert.Contains(t, string(data), "palette: frosted", "the key lands in config.yaml")

	page := getThemePage(t, srv)
	assert.Contains(t, page, `data-palette="frosted"`, "the next page serve stamps the palette")

	// Classic clears the key; the stamp reverts to theme-only.
	rec = doTheme(t, srv, http.MethodPut, "/api/palette", `{"palette":"classic"}`, "")
	require.Equal(t, http.StatusOK, rec.Code)
	page = getThemePage(t, srv)
	assert.NotContains(t, page, `data-palette="frosted"`, "classic unstamps the palette")
	data, err = os.ReadFile(themeConfigPath(t))
	require.NoError(t, err)
	assert.NotContains(t, string(data), "palette:")
}

func TestPalettePutCoexistsWithThemeStamp(t *testing.T) {
	// Both dimensions stamp together: theme AND palette on one tag.
	srv := newPersonalFixtureProject(t, "personal:\n  enabled: false\n")

	rec := doTheme(t, srv, http.MethodPut, "/api/theme", `{"theme":"dark"}`, "")
	require.Equal(t, http.StatusOK, rec.Code)
	rec = doTheme(t, srv, http.MethodPut, "/api/palette", `{"palette":"frosted"}`, "")
	require.Equal(t, http.StatusOK, rec.Code)

	page := getThemePage(t, srv)
	assert.Contains(t, page, `<html lang="en" data-theme="dark" data-palette="frosted">`)
}

func TestPalettePutRejectsUnknownPalette_Negative(t *testing.T) {
	srv := newPersonalFixtureProject(t, "personal:\n  enabled: false\n")
	rec := doTheme(t, srv, http.MethodPut, "/api/palette", `{"palette":"neon"}`, "")
	assert.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestPalettePutCrossOriginBlocked_Negative(t *testing.T) {
	srv := newPersonalFixtureProject(t, "personal:\n  enabled: false\n")
	rec := doTheme(t, srv, http.MethodPut, "/api/palette", `{"palette":"frosted"}`, "http://evil.example")
	assert.Equal(t, http.StatusForbidden, rec.Code)
	page := getThemePage(t, srv)
	assert.NotContains(t, page, `data-palette="frosted"`, "a blocked PUT must not land")
}
