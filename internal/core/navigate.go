package core

import (
	"fmt"
	"os"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/synthlike/hiss/internal/lsp"
	"github.com/synthlike/hiss/internal/text"
)

// gd and gr ask the language server about the symbol under the cursor;
// space s lists the file's symbols. Answers are given in the text the server
// was last sent and mapped through later edits. Waiting happens on a
// goroutine; the answer is dropped if the user has moved on by the time it
// arrives.

// lookupTimeout bounds the wait; gopls can be slow while it loads a workspace.
const lookupTimeout = 10 * time.Second

func (e *Editor) gotoDefinition() { e.lookup("definition") }
func (e *Editor) findReferences() { e.lookup("references") }

// bufServer syncs the buffer on screen with its language server and returns
// the server and the text it now has. Without a server it says why and
// returns nil.
func (e *Editor) bufServer() (langServer, sentText) {
	b := e.Buf
	if b.Path == "" {
		e.Msg = "no language server for this file"
		return nil, sentText{}
	}
	srv, err := e.serverFor(b.Path)
	if err != nil {
		e.Msg = err.Error()
		return nil, sentText{}
	}
	if e.Post == nil {
		return nil, sentText{}
	}
	e.SyncLSP()
	c := e.servers[srv.Name()]
	if c == nil || !b.lspOpen {
		e.Msg = srv.Name() + " isn't available"
		return nil, sentText{}
	}
	if err := c.Err(); err != nil {
		e.Msg = "the language server stopped: " + err.Error()
		return nil, sentText{}
	}
	return c, b.sent[len(b.sent)-1]
}

// unmoved returns a check that the user is still where they were: same
// buffer, cursor and mode, and nothing open over the text.
func (e *Editor) unmoved() func(*Editor) bool {
	b, sel, mode := e.Buf, e.Sel, e.Mode
	return func(e *Editor) bool {
		return e.Buf == b && e.Sel == sel && e.Mode == mode &&
			e.Picker == nil && e.Menu == nil && e.Asking == nil
	}
}

func (e *Editor) lookup(what string) {
	c, s := e.bufServer()
	if c == nil {
		return
	}
	b := e.Buf
	off := e.Sel.Head
	utf8 := c.UTF8()
	pos := position(s.text, off, utf8)
	sent := map[string]sentText{}
	for _, x := range e.Bufs {
		if x.lspOpen && len(x.sent) > 0 {
			sent[x.Path] = x.sent[len(x.sent)-1]
		}
	}
	still := e.unmoved()
	go func() {
		var locs []lsp.Location
		var err error
		if what == "references" {
			locs, err = c.References(b.Path, pos, lookupTimeout)
		} else {
			locs, err = c.Definition(b.Path, pos, lookupTimeout)
		}
		e.Post(func(e *Editor) {
			if still(e) {
				e.showLocations(what, locs, err, sent, utf8)
			}
		})
	}()
}

// position converts a byte offset in t to an LSP position.
func position(t text.Text, off int, utf8 bool) lsp.Position {
	line := t.LineOf(off)
	start := t.LineStart(line)
	if utf8 {
		return lsp.Position{Line: line, Character: off - start}
	}
	units := 0
	for _, r := range string(t.Slice(start, off)) {
		units += max(utf16.RuneLen(r), 1)
	}
	return lsp.Position{Line: line, Character: units}
}

// place is where a location is now.
type place struct {
	buf  *Buffer // nil for a file that isn't open
	path string
	off  int    // in buf, or in the file on disk
	line string // the location's line, for the picker
	err  error
}

// where finds a location given in the sent texts (or, for files that weren't
// open, on disk). files caches the files read.
func (e *Editor) where(l lsp.Location, sent map[string]sentText, utf8 bool, files map[string]text.Text) place {
	pl := place{path: l.Path, buf: e.Find(l.Path)}
	s, ok := sent[l.Path]
	switch {
	case pl.buf != nil && ok:
		so := offset(s.text, l.Range.Start, utf8)
		pl.line = lineText(s.text, so)
		pl.off = min(pl.buf.mapFrom(s.version, so, false), pl.buf.Text.Len())
	case pl.buf != nil: // opened since: the server saw the file on disk
		pl.off = offset(pl.buf.Text, l.Range.Start, utf8)
		pl.line = lineText(pl.buf.Text, pl.off)
	default:
		t, ok := files[l.Path]
		if !ok {
			data, err := os.ReadFile(l.Path)
			if err != nil {
				pl.err = err
				return pl
			}
			t = text.New(data)
			if files != nil {
				files[l.Path] = t
			}
		}
		pl.off = offset(t, l.Range.Start, utf8)
		pl.line = lineText(t, pl.off)
	}
	return pl
}

func lineText(t text.Text, off int) string {
	return strings.TrimSpace(string(t.Line(t.LineOf(off))))
}

// showLocations jumps to a lone definition and lists anything else in a picker.
func (e *Editor) showLocations(what string, locs []lsp.Location, err error, sent map[string]sentText, utf8 bool) {
	switch {
	case err != nil:
		e.Msg = failed("finding "+what, err)
		return
	case len(locs) == 0:
		e.Msg = "no " + what + " found"
		return
	case len(locs) == 1 && what == "definition":
		e.goPlace(e.where(locs[0], sent, utf8, nil))
		return
	}
	p := &Picker{Title: what}
	files := map[string]text.Text{}
	for _, l := range locs {
		pl := e.where(l, sent, utf8, files)
		if pl.err != nil {
			continue
		}
		name := e.shortPath(pl.path)
		if pl.buf != nil {
			name = pl.buf.Name
		}
		line := l.Range.Start.Line + 1
		detail := pl.line
		if pl.buf != nil {
			line = pl.buf.Text.LineOf(pl.off) + 1
		}
		p.Items = append(p.Items, PickItem{Label: fmt.Sprintf("%s:%d", name, line), Detail: detail,
			Run: func(e *Editor) { e.goPlace(e.where(l, sent, utf8, nil)) }})
	}
	if len(p.Items) == 0 {
		e.Msg = "no " + what + " found"
		return
	}
	e.Picker = p
}

// openSymbolPicker lists the buffer's symbols; enter jumps to one.
func (e *Editor) openSymbolPicker() {
	c, s := e.bufServer()
	if c == nil {
		return
	}
	path, utf8, still := e.Buf.Path, c.UTF8(), e.unmoved()
	sent := map[string]sentText{path: s}
	go func() {
		syms, err := c.Symbols(path, lookupTimeout)
		e.Post(func(e *Editor) {
			if still(e) {
				e.showSymbols(path, syms, err, sent, utf8)
			}
		})
	}()
}

func (e *Editor) showSymbols(path string, syms []lsp.Symbol, err error, sent map[string]sentText, utf8 bool) {
	switch {
	case err != nil:
		e.Msg = failed("listing symbols", err)
		return
	case len(syms) == 0:
		e.Msg = "no symbols"
		return
	}
	p := &Picker{Title: "symbols"}
	for _, sym := range syms {
		l := lsp.Location{Path: path, Range: sym.Range}
		detail := lsp.KindName(sym.Kind)
		p.Items = append(p.Items, PickItem{Label: sym.Name, Detail: detail,
			Run: func(e *Editor) { e.goPlace(e.where(l, sent, utf8, nil)) }})
	}
	e.Picker = p
}

func (e *Editor) goPlace(pl place) {
	switch {
	case pl.err != nil:
		e.Msg = failed("opening "+e.shortPath(pl.path), pl.err)
		return
	case pl.buf == nil:
		e.openFile(pl.path)
		if e.Buf.Path != pl.path {
			return // it couldn't be opened; openFile said why
		}
	default:
		e.pushJump()
		e.SwitchTo(pl.buf)
	}
	e.setHead(min(pl.off, e.Buf.Text.Len()))
	e.revealLine(e.line())
}
