# hiss

A small modal terminal editor in Go where AI agents propose edits over MCP and the
user reviews them inline. Aim for 80/20: small, pleasant and useful beats complete.

## Layout

- `cmd/hiss`: entry point (`hiss [file]`, `hiss setup`, `hiss mcp`, `hiss hook`,
  `hiss hook watch`).
- `internal/text`: immutable piece table with per-piece authorship (`Origin`) and
  position mapping across edits.
- `internal/core`: the event loop. One goroutine owns all editor state; input, MCP,
  LSP, hooks and workers talk to it over channels and never touch state directly.
- `internal/rpc`: the unix sockets between editors and `hiss mcp`/`hiss hook`; one
  per hiss, and calls go to the hiss paired with their agent session.
- `internal/tools`: MCP tools, each defined once and run on the editor's loop.
- `internal/ui`: tcell drawing and key names.
- `internal/syntax`: a tiny lexer (comments, strings, numbers, keywords) for light highlighting.
- `internal/lsp`: a small LSP client: full-text sync, diagnostics, definitions,
  references, highlights and symbols. No completion, no rename.

## Rules

- Verify library APIs with `go doc` before using them; don't rely on memory.
- Ask before adding a dependency. Approved: `github.com/gdamore/tcell/v3`,
  `github.com/tree-sitter/go-tree-sitter` (+ grammars), `github.com/modelcontextprotocol/go-sdk`.
- Offsets in `internal/text` are byte offsets; rune/cell handling belongs to the UI.
- Work in small runnable steps: `go vet ./... && go test ./...` passes before each commit.
- Background goroutines read immutable `text.Text` snapshots only.
