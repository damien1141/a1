package doctor

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/damien1141/a1/internal/project"
	"github.com/damien1141/a1/internal/vault"
)

// tempProject sets HOME to a fresh temp dir and discovers a project there.
// Every check that touches the global layout then runs against the temp
// home, so a doctor run can never see the real ~/.a1.
func tempProject(t *testing.T) *project.Project {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	proj, err := project.Discover(t.TempDir())
	require.NoError(t, err)
	return proj
}

func findCheck(t *testing.T, checks []Check, name string) Check {
	t.Helper()
	for _, c := range checks {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("check %q not found in %v", name, checks)
	return Check{}
}

// TestRun_FreshInstall: a brand-new home has no config (FAIL — the next
// session would refuse to start), no vault (WARN — created on first use),
// no extensions (OK), and an intact embedded UI.
func TestRun_FreshInstall(t *testing.T) {
	proj := tempProject(t)
	checks := Run(t.Context(), proj)

	cfg := findCheck(t, checks, "config")
	assert.Equal(t, LevelFail, cfg.Level)
	assert.Contains(t, cfg.Detail, "missing models")

	v := findCheck(t, checks, "vault")
	assert.Equal(t, LevelWarn, v.Level)
	assert.Contains(t, v.Detail, "not yet created")

	assert.Equal(t, LevelOK, findCheck(t, checks, "schedules").Level)
	assert.Equal(t, LevelOK, findCheck(t, checks, "extensions").Level)
	assert.True(t, AnyFail(checks), "fresh install must fail (no config)")
}

// TestRun_Configured: a valid config.yaml turns the config check green and
// reports the default model.
func TestRun_Configured(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	proj := tempProject(t)
	cfgPath := filepath.Join(proj.Global().Root(), "config.yaml")
	require.NoError(t, os.WriteFile(cfgPath, []byte(
		"models:\n  - name: test-model\n    api_key: test-key\n    base_url: "+srv.URL+"\n"), 0o644))

	checks := Run(t.Context(), proj)
	cfg := findCheck(t, checks, "config")
	assert.Equal(t, LevelOK, cfg.Level)
	assert.Contains(t, cfg.Detail, "test-model")
	assert.Equal(t, LevelOK, findCheck(t, checks, "providers").Level)
}

// TestRun_BrokenYAML: a config that does not parse is a FAIL with the
// parse error — the same one the next session would hit.
func TestRun_BrokenYAML(t *testing.T) {
	proj := tempProject(t)
	cfgPath := filepath.Join(proj.Global().Root(), "config.yaml")
	require.NoError(t, os.WriteFile(cfgPath, []byte("models: [\n  broken: :\n"), 0o644))

	cfg := findCheck(t, Run(t.Context(), proj), "config")
	assert.Equal(t, LevelFail, cfg.Level)
	assert.NotEmpty(t, cfg.Detail)
}

// TestCheckVault_IntegrityOK: an initialized vault passes the read-only
// integrity check and reports its session count.
func TestCheckVault_IntegrityOK(t *testing.T) {
	proj := tempProject(t)
	root := proj.Global().Root()
	v, err := vault.Open(root)
	require.NoError(t, err)
	t.Cleanup(func() { _ = v.Close() })

	db, dbErr := openVaultRO(proj.Global())
	require.NoError(t, dbErr)
	t.Cleanup(func() { _ = db.Close() })

	c := checkVault(proj.Global(), db, dbErr)
	assert.Equal(t, LevelOK, c.Level)
	assert.Contains(t, c.Detail, "integrity ok")
	assert.Contains(t, c.Detail, "0 sessions")
}

// TestCheckSchedules_Counts: the schedules table lives in a1.db; once the
// scheduler creates it, the check counts stored tasks.
func TestCheckSchedules_Counts(t *testing.T) {
	proj := tempProject(t)
	root := proj.Global().Root()
	v, err := vault.Open(root)
	require.NoError(t, err)
	t.Cleanup(func() { _ = v.Close() })

	db, err := sql.Open("sqlite", "file:"+filepath.Join(root, "a1.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.Exec(`CREATE TABLE schedules (
	  id TEXT PRIMARY KEY, prompt TEXT NOT NULL, description TEXT NOT NULL DEFAULT '',
	  kind TEXT NOT NULL, cron TEXT NOT NULL DEFAULT '', fixed_rate INTEGER NOT NULL DEFAULT 0,
	  one_time TEXT NOT NULL DEFAULT '', workdir TEXT NOT NULL DEFAULT '', role TEXT NOT NULL DEFAULT '',
	  contract TEXT NOT NULL DEFAULT '[]', timeout_sec INTEGER NOT NULL DEFAULT 0,
	  enabled INTEGER NOT NULL DEFAULT 1, source TEXT NOT NULL DEFAULT 'tool')`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO schedules (id, prompt, kind) VALUES ('s1', 'nightly', 'cron'), ('s2', 'ping', 'one_time')`)
	require.NoError(t, err)

	c := checkSchedules(db, nil)
	assert.Equal(t, LevelOK, c.Level)
	assert.Contains(t, c.Detail, "2 scheduled task(s)")

	// Empty table: still OK, zero count.
	_, err = db.Exec("DELETE FROM schedules")
	require.NoError(t, err)
	c = checkSchedules(db, nil)
	assert.Contains(t, c.Detail, "0 scheduled task(s)")
}

// TestCheckSchedules_MissingTable: before the scheduler ever runs, the
// table does not exist — that is a fresh-install OK, not a failure.
func TestCheckSchedules_MissingTable(t *testing.T) {
	proj := tempProject(t)
	v, err := vault.Open(proj.Global().Root())
	require.NoError(t, err)
	t.Cleanup(func() { _ = v.Close() })

	db, err := sql.Open("sqlite", "file:"+filepath.Join(proj.Global().Root(), "a1.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	c := checkSchedules(db, nil)
	assert.Equal(t, LevelOK, c.Level)
	assert.Contains(t, c.Detail, "not yet created")
}

// TestCheckExtensions_MissingExec: an enabled extension whose a1.yaml exec
// points at nothing cannot launch — FAIL naming the extension.
func TestCheckExtensions_MissingExec(t *testing.T) {
	proj := tempProject(t)
	extDir := filepath.Join(proj.Global().ExtensionsDir(), "broken-ext")
	require.NoError(t, os.MkdirAll(extDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(extDir, "a1.yaml"),
		[]byte("name: broken-ext\nversion: 1.0.0\nexec: bin/missing\n"), 0o644))

	c := checkExtensions(proj, proj.Global())
	assert.Equal(t, LevelFail, c.Level)
	assert.Contains(t, c.Detail, "broken-ext")
	assert.Contains(t, c.Detail, "not found")
}

// TestCheckExtensions_Healthy: a manifest whose exec exists is OK.
func TestCheckExtensions_Healthy(t *testing.T) {
	proj := tempProject(t)
	extDir := filepath.Join(proj.Global().ExtensionsDir(), "good-ext")
	binDir := filepath.Join(extDir, "bin")
	require.NoError(t, os.MkdirAll(binDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(binDir, "ext"), []byte("#!/bin/sh\n"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(extDir, "a1.yaml"),
		[]byte("name: good-ext\nversion: 1.0.0\nexec: bin/ext\n"), 0o644))

	c := checkExtensions(proj, proj.Global())
	assert.Equal(t, LevelOK, c.Level)
	assert.Contains(t, c.Detail, "1 extension")
}

// TestCheckExtensions_Disabled: A1_EXTENSIONS=off short-circuits the scan.
func TestCheckExtensions_Disabled(t *testing.T) {
	t.Setenv("A1_EXTENSIONS", "off")
	proj := tempProject(t)
	c := checkExtensions(proj, proj.Global())
	assert.Equal(t, LevelOK, c.Level)
	assert.Contains(t, c.Detail, "off")
}

// TestAnyFail_Semantics: only FAIL drives the exit code; WARN does not.
func TestAnyFail_Semantics(t *testing.T) {
	assert.True(t, AnyFail([]Check{{Level: LevelFail}}))
	assert.False(t, AnyFail([]Check{{Level: LevelWarn}, {Level: LevelOK}}))
	assert.False(t, AnyFail(nil))
}

// TestLevel_String pins the rendered status vocabulary (the tab output
// depends on it).
func TestLevel_String(t *testing.T) {
	assert.Equal(t, "ok", LevelOK.String())
	assert.Equal(t, "warn", LevelWarn.String())
	assert.Equal(t, "FAIL", LevelFail.String())
}

// TestCheckProviders_Reachable: an endpoint that answers (any status) is
// reachable. The probe is a plain GET — 404/401 count as "the box can
// reach the endpoint the next session will call".
func TestCheckProviders_Reachable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()

	proj := tempProject(t)
	cfgPath := filepath.Join(proj.Global().Root(), "config.yaml")
	require.NoError(t, os.WriteFile(cfgPath, []byte(
		"models:\n  - name: m\n    api_key: k\n    base_url: "+srv.URL+"\n"), 0o644))
	require.NoError(t, proj.LoadConfig())

	c := checkProviders(context.Background(), proj)
	assert.Equal(t, LevelOK, c.Level)
	assert.Contains(t, c.Detail, "1 endpoint(s) reachable")
}

// TestCheckProviders_Unreachable: a dead endpoint is the finding the doctor
// exists for — the session would fail on the first call.
func TestCheckProviders_Unreachable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	dead := srv.URL
	srv.Close() // port now closed: connection refused

	proj := tempProject(t)
	cfgPath := filepath.Join(proj.Global().Root(), "config.yaml")
	require.NoError(t, os.WriteFile(cfgPath, []byte(
		"models:\n  - name: m\n    api_key: k\n    base_url: "+dead+"\n"), 0o644))
	require.NoError(t, proj.LoadConfig())

	c := checkProviders(context.Background(), proj)
	assert.Equal(t, LevelFail, c.Level)
	assert.Contains(t, c.Detail, dead)
}
