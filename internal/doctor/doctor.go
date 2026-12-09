// Package doctor implements `a1 doctor`: deterministic, read-only
// diagnostics of the local install — the Go-shaped take on Turnstone's
// doctor.py (install preflight, version drift, service health, store).
// Their loop is LLM-driven; a1's is deliberately not: every check is a
// parse, a stat, or a bounded probe, so the output is reproducible and
// safe to paste into a bug report.
//
// Checks (TODO T3): config.yaml validity, provider endpoint reachability,
// extension (PXB) health, vault integrity, schedule store, embedded web
// UI. Each check degrades to its own verdict — one broken thing never
// hides another.
package doctor

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite" // driver name "sqlite"; same driver the vault uses

	"github.com/damien1141/a1/internal/extension"
	"github.com/damien1141/a1/internal/project"
	"github.com/damien1141/a1/internal/webserver"
)

// Level is a check verdict. WARN never affects the exit code: it is
// "works, but something is unusual" (a fresh install with no vault yet),
// while FAIL is "this will bite you" (a config that will not parse).
type Level int

const (
	LevelOK Level = iota
	LevelWarn
	LevelFail
)

func (l Level) String() string {
	switch l {
	case LevelWarn:
		return "warn"
	case LevelFail:
		return "FAIL"
	default:
		return "ok"
	}
}

// Check is one diagnostic result, rendered as "status\tname\tdetail"
// (the same tab shape `a1 mcp doctor` prints).
type Check struct {
	Name   string
	Level  Level
	Detail string
}

// Run executes every check against the given project. The project is a
// parameter, not a hidden default: tests build one against a temp HOME,
// and the package never touches the global layout implicitly.
func Run(ctx context.Context, proj *project.Project) []Check {
	g := proj.Global()

	db, dbErr := openVaultRO(g)
	if db != nil {
		defer db.Close()
	}

	checks := []Check{
		checkConfig(proj),
		checkProviders(ctx, proj),
		checkExtensions(proj, g),
		checkVault(g, db, dbErr),
		checkSchedules(db, dbErr),
		checkWebUI(),
	}
	return checks
}

// checkConfig loads the real configuration through the real loader — the
// same path TUI and web boot funnel through — so env overrides (A1_MODEL,
// A1_API_KEY) count as configured, and whatever the loader rejects is
// exactly what the next session would reject.
func checkConfig(proj *project.Project) Check {
	if err := proj.LoadConfig(); err != nil {
		return Check{Name: "config", Level: LevelFail, Detail: err.Error()}
	}
	cfg := proj.Config()
	name := cfg.DefaultModel
	if name == "" && len(cfg.Models) > 0 {
		name = cfg.Models[0].Name
	}
	return Check{Name: "config", Level: LevelOK,
		Detail: fmt.Sprintf("default model %q (%d models configured)", name, len(cfg.Models))}
}

// checkProviders probes each model's endpoint with a bounded GET. After
// LoadConfig every model carries a BaseURL — the config's own, a preset's,
// or the OpenAI fallback (modelEntryToConfig) — so "reachability" means
// exactly what the next session needs: can the box reach the endpoint it
// will actually call? Any HTTP response (401/404 included) is reachable;
// a dial or TLS failure is the finding.
func checkProviders(ctx context.Context, proj *project.Project) Check {
	cfg := proj.Config()
	if cfg == nil {
		// The config check failed upstream — Config() is nil until a
		// successful load. Report the dependency, do not guess.
		return Check{Name: "providers", Level: LevelWarn,
			Detail: "config not loaded — endpoints not inspected"}
	}
	var endpoints []string
	seen := map[string]bool{}
	for _, m := range cfg.Models {
		if m.BaseURL != "" && !seen[m.BaseURL] {
			seen[m.BaseURL] = true
			endpoints = append(endpoints, m.BaseURL)
		}
	}
	if len(endpoints) == 0 {
		return Check{Name: "providers", Level: LevelOK,
			Detail: "no endpoints to probe"}
	}

	client := &http.Client{Timeout: 5 * time.Second}
	var fails []string
	reachable := 0
	for _, ep := range endpoints {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, ep, nil)
		if err != nil {
			fails = append(fails, fmt.Sprintf("%s: %v", ep, err))
			continue
		}
		resp, err := client.Do(req)
		if err != nil {
			fails = append(fails, fmt.Sprintf("%s: %v", ep, err))
			continue
		}
		resp.Body.Close()
		reachable++
	}
	if len(fails) > 0 {
		return Check{Name: "providers", Level: LevelFail, Detail: strings.Join(fails, "; ")}
	}
	return Check{Name: "providers", Level: LevelOK,
		Detail: fmt.Sprintf("%d endpoint(s) reachable", reachable)}
}

// checkExtensions discovers extensions the same way the TUI does, then
// verifies each ENABLED extension's exec binary exists and is a file —
// the two ways an extension silently fails to launch. Manifest warnings
// from discovery are reported as WARN; a missing exec is FAIL (the
// extension cannot run at all).
func checkExtensions(proj *project.Project, g project.GlobalLayout) Check {
	if extension.ExtensionsDisabled() {
		return Check{Name: "extensions", Level: LevelOK, Detail: "A1_EXTENSIONS=off"}
	}
	discovered, warns, err := extension.Discover(g.ExtensionsDir(), proj.ExtensionsDir())
	if err != nil {
		return Check{Name: "extensions", Level: LevelFail, Detail: err.Error()}
	}
	var notes []string
	level := LevelOK
	for _, w := range warns {
		notes = append(notes, w.String())
		level = maxLevel(level, LevelWarn)
	}
	for _, d := range discovered {
		if !d.Manifest.IsEnabled() {
			continue
		}
		execPath := d.Manifest.Exec
		if !filepath.IsAbs(execPath) {
			execPath = filepath.Join(d.Path, execPath)
		}
		st, err := os.Stat(execPath)
		switch {
		case err != nil:
			notes = append(notes, fmt.Sprintf("%s: exec %q not found", d.ID, d.Manifest.Exec))
			level = maxLevel(level, LevelFail)
		case st.IsDir():
			notes = append(notes, fmt.Sprintf("%s: exec %q is a directory", d.ID, d.Manifest.Exec))
			level = maxLevel(level, LevelFail)
		}
	}
	if level == LevelOK {
		n := len(discovered)
		switch {
		case n == 0:
			return Check{Name: "extensions", Level: LevelOK, Detail: "none installed"}
		case n == 1:
			return Check{Name: "extensions", Level: LevelOK, Detail: "1 extension, exec present"}
		default:
			return Check{Name: "extensions", Level: LevelOK,
				Detail: fmt.Sprintf("%d extensions, all execs present", n)}
		}
	}
	return Check{Name: "extensions", Level: level, Detail: strings.Join(notes, "; ")}
}

func maxLevel(a, b Level) Level {
	if b > a {
		return b
	}
	return a
}

// openVaultRO opens a1.db read-only (mode=ro: a doctor run must not
// create WAL files or touch the store it is inspecting). Returns
// (nil, nil) when the vault has not been created yet — a fresh install,
// which is a WARN, not an error.
func openVaultRO(g project.GlobalLayout) (*sql.DB, error) {
	path := filepath.Join(g.Root(), "a1.db")
	if _, err := os.Stat(path); err != nil {
		return nil, nil
	}
	db, err := sql.Open("sqlite",
		"file:"+filepath.Clean(path)+"?mode=ro&_pragma=busy_timeout(1000)")
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	return db, nil
}

// checkVault verifies the durable store opens read-only and passes
// SQLite's integrity check. Session count rides along as context — a
// vault that opens but is empty after weeks of use is worth seeing.
func checkVault(g project.GlobalLayout, db *sql.DB, dbErr error) Check {
	path := filepath.Join(g.Root(), "a1.db")
	if _, err := os.Stat(path); err != nil {
		return Check{Name: "vault", Level: LevelWarn,
			Detail: "a1.db not yet created (first session use initializes it)"}
	}
	if dbErr != nil {
		return Check{Name: "vault", Level: LevelFail, Detail: dbErr.Error()}
	}
	var result string
	if err := db.QueryRow("PRAGMA integrity_check").Scan(&result); err != nil {
		return Check{Name: "vault", Level: LevelFail,
			Detail: fmt.Sprintf("integrity_check: %v", err)}
	}
	if result != "ok" {
		return Check{Name: "vault", Level: LevelFail, Detail: "integrity_check: " + result}
	}
	var sessions int
	if err := db.QueryRow("SELECT COUNT(*) FROM sessions").Scan(&sessions); err != nil {
		// Schema changed under us? The integrity verdict stands.
		return Check{Name: "vault", Level: LevelOK, Detail: "a1.db integrity ok"}
	}
	return Check{Name: "vault", Level: LevelOK,
		Detail: fmt.Sprintf("a1.db integrity ok (%d sessions)", sessions)}
}

// checkSchedules inspects the schedule store (the schedules table inside
// a1.db, created lazily by the scheduler). Missing table = first use
// pending, which is OK; an unreadable table is FAIL.
func checkSchedules(db *sql.DB, dbErr error) Check {
	if dbErr != nil {
		return Check{Name: "schedules", Level: LevelWarn,
			Detail: "vault unavailable — schedule store not inspected"}
	}
	if db == nil {
		return Check{Name: "schedules", Level: LevelOK,
			Detail: "vault not initialized — schedules start with first use"}
	}
	var exists int
	if err := db.QueryRow(
		"SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='schedules'",
	).Scan(&exists); err != nil {
		return Check{Name: "schedules", Level: LevelFail, Detail: err.Error()}
	}
	if exists == 0 {
		return Check{Name: "schedules", Level: LevelOK,
			Detail: "schedules table not yet created"}
	}
	var n int
	if err := db.QueryRow("SELECT COUNT(*) FROM schedules").Scan(&n); err != nil {
		return Check{Name: "schedules", Level: LevelFail, Detail: err.Error()}
	}
	return Check{Name: "schedules", Level: LevelOK,
		Detail: fmt.Sprintf("%d scheduled task(s) stored", n)}
}

// checkWebUI verifies the embedded UI bundle is present in the binary.
// A source tree built without `bun run build` in web/ serves a broken
// GUI; the embed check works for installed binaries too.
func checkWebUI() Check {
	if webserver.UIEmbedded() {
		return Check{Name: "webui", Level: LevelOK, Detail: "embedded UI bundle present"}
	}
	return Check{Name: "webui", Level: LevelFail,
		Detail: "web UI not built — run 'bun run build' in web/"}
}

// AnyFail reports whether any check failed — the exit-code rule.
func AnyFail(checks []Check) bool {
	for _, c := range checks {
		if c.Level == LevelFail {
			return true
		}
	}
	return false
}
