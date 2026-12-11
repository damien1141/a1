# Plan: settings editor → preact (web/ SPA), replacing config.html

Red-teamed 2026-12-11; executing. Server running: `a1 web` on :9001 (bg8,
fresh binary, config.html deleted). Test at http://127.0.0.1:9001/settings.

## Steps

- [x] 1. Scaffold: overlay kind, shell, lazy import, palette verb, deep link.
- [x] 2. i18n: 283 keys ported + 56 new keys (bridges/webGUI/MCP/personas,
      en+zh) — every old-page English-hardcoded label now translated.
- [x] 3. Data layer: configDoc.ts (faithful populate/buildPayload port) +
      editor wiring. Server round-trip verified (unchanged-doc save → doc
      identical).
- [x] 4. All groups ported + verified (headless DOM per #/group): overview
      stats, models + usage, behavior (perms/sandbox/bash/compaction/
      learning/sub-agents/JEV), capabilities (skills/semantic/search/browser
      + MCP manager, API round-trip verified), personal (memory/personal +
      personas manager, API round-trip verified), surfaces (bridges/webGUI/
      TUI). Hash routing; touched/orig row semantics preserved.
- [x] 5. Validation parity: validateForm port (model name, default key,
      positive ints) routes to the offending group + focuses the field.
      6-case bun test: all PASS (incl. empty-timeout-allowed semantics).
- [x] 6. Cutover: `a1 config` + TUI /config + permission flow rewired to
      webserver.Start + /settings; configserver.Handler is API-only;
      config.html + page tests deleted (nav/page_render/pagetheme);
      TestConfigTokenEnforcement dropped (token gate gone);
      TestConfigHandlerPageRetired added. Full go test ./... green.
      CHANGELOG: Added/Changed/Removed entries.
- [~] 7. Final verification: automated checks done (DOM per group, API
      round-trips, validation tests, full suite). REMAINING: user click-
      through (save round-trip, dirty dots, both themes, validation focus,
      MCP/persona add-remove, dark mode).

## Done this session (context for compaction)

- Vanilla /settings grouped-nav page (superseded; its IA/dicts/dirty model
  carried into the port).
- PBT hardening pass (6 suites, 3 bug fixes) — notes/pbt-self-hardening.md.
- claude-code MCP self-config (a1 mcp add -t/-e/-H/-s) — done.
- Notes: notes/settings-preact-port.md (full progress + verification
  recipes), notes/web-settings-redesign.md (vanilla-page inventory).