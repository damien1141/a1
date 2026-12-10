# AUDIT fixes

- [x] Fix #1 (major): synthetic harness notes leak into memory consolidation as fake user turns
- [x] Fix engine.go minors: #2 ContextTokens comment, #3 overflow-streak comment, #4 EmitTurnEnd comment, #5 registry doc, #6 SetPersona silent-miss log, #8 evidence-ledger note, #9 resetTurnState helper, #10 retry-ladder comment, #11 prose drift, #12 schema-bytes note
- [x] Verify #14 is a false positive (personalConfig nil-delegates)
- [x] Verify #3 is a false positive (sub-agent inverted the progress-gate condition; streak increments on every retry)
- [x] Fix configserver: #15 dup comment, #16 0644→0600, #17 auth decision
- [x] Fix artifacts #18: evict failure reporting
- [x] Fix permission #19: sensitive-path deny for a1.db
- [x] Fix theme #20: document Kind==0 contract
- [x] Add memstore doc.go (#21)
- [x] Fix proc.go #22: TOCTOU comment
- [x] Run tests for all touched packages
- [x] Update AUDIT.md with fix status
