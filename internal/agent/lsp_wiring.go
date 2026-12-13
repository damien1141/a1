package agent

import (
	"github.com/damien1141/a1/internal/lsp"
)

// SetLspManager attaches the session's language-server manager. The
// manager rides the tool-call context (lsp.WithManager) so LSP tools
// resolve their server at call time; nil disables code intelligence.
func (e *Executor) SetLspManager(m *lsp.Manager) {
	e.lspManager = m
}
