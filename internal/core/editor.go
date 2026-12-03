// Package core holds all editor state. It is owned by a single goroutine: other
// goroutines send it work as func(*Editor) values over a channel.
package core

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/synthlike/hiss/internal/text"
)

type Mode int

const (
	Normal Mode = iota
	Insert
	Select
	Command
	Search
)

func (m Mode) String() string { return [...]string{"NOR", "INS", "SEL", "CMD", "FND"}[m] }

// You is the author of the user's comments.
const You = "you"

// Selection runs from Anchor to Head; Head is where the cursor is. Outside
// Insert mode it includes the character under the head, as in Helix.
type Selection struct{ Anchor, Head int }

// Menu is a prefix key's table of follow-up keys, shown as hints while open.
type Menu struct {
	Title   string
	Items   []MenuItem
	Current int                         // 1 + the index of the highlighted item, or 0
	Else    func(e *Editor, key string) // for any other key; nil to just close
}

type MenuItem struct {
	Key, Desc string
	Run       func(*Editor)
}

type snapshot struct {
	text text.Text
	sel  Selection
}

type Editor struct {
	Root   string    // project root; agents' relative paths resolve against it
	Bufs   []*Buffer // open buffers, including ones agents opened
	Buf    *Buffer   // the buffer on screen
	Sel    Selection
	Mode   Mode
	Top    int    // first visible line
	TopSub int    // rows of the Top line's block (notes above it, the line, its diff) scrolled past
	Width  int    // columns, for wrapping review threads
	Height int    // rows available for text
	screen int    // rows of the whole screen
	Cmd    string // command line contents in Command mode
	Msg    string // one-line message for the user
	Menu   *Menu  // open prefix menu, if any
	Splash string // shown on an empty scratch buffer
	Toast  Toast  // notice in the top-right corner
	// Unfocused is set while the terminal reports that hiss isn't focused.
	Unfocused bool
	Quit      bool
	Picker    *Picker   // open fuzzy picker, if any
	Asking    *Question // open question popup, if any
	// Post runs work on the editor goroutine; background goroutines such as
	// language servers use it to hand results back.
	Post func(func(*Editor))

	goal      int // preferred column for vertical moves, -1 if none
	register  string
	sessions  map[string]*Session
	compl     *completion      // the : line's argument completion, while stepping through it
	cmdFiles  []string         // the project's files, listed once per : line for completion
	cmdRevs   []candidate      // branches and commits, listed once per : line for :rv
	prs       prList           // open PRs for :pr, kept a while
	cmdHist   []string         // : lines run this session, oldest first
	histAt    int              // the history entry on the line, or -1
	histTyped string           // what was typed before stepping through the history
	started   time.Time        // when the editor started, to pair new sessions with the newest hiss
	caller    string           // session ID of the current or latest hiss tool call
	now       func() time.Time // replaced in tests
	notices   []Toast          // raised since the UI last took them
	trail     *Trail           // the trail an agent shared, if any
	pr        *pullRequest     // the PR :pr checked out, if any
	prBusy    bool             // :pr is fetching one
	search    searchState
	jumps     jumpList
	questions []*Question // agents' questions, oldest first, until their agents collect the answers
	nextQ     int
	servers   map[string]langServer // by name; nil if it failed to start
	installed map[string]bool       // language servers looked up on PATH, by name
	related   relatedState
	runs      runState
	useSeq    int // bumped each time a buffer is used; see Buffer.used
}

func New(b *Buffer) *Editor {
	b.shown = true
	return &Editor{Bufs: []*Buffer{b}, Buf: b, goal: -1,
		sessions: map[string]*Session{}, now: time.Now, started: time.Now(), histAt: -1}
}

// Resize records the text area height and keeps the cursor visible.
func (e *Editor) Resize(width, height int) {
	e.Width, e.screen = width, height
	e.scroll()
}

// HandleKey applies one key, named like "j", "C-s", "A-x", "esc", "enter", "left".
func (e *Editor) HandleKey(k string) {
	e.Msg = ""
	defer func() {
		e.scroll()
		e.openQuestion() // a question that arrived while the user was busy
	}()
	switch {
	case e.Asking != nil:
		e.askKey(k)
	case e.Picker != nil:
		e.pickerKey(k)
	case e.Menu != nil:
		m := e.Menu
		e.Menu = nil
		i := slices.IndexFunc(m.Items, func(it MenuItem) bool { return it.Key == k })
		switch {
		case i >= 0:
			m.Items[i].Run(e)
		case m.Else != nil:
			m.Else(e, k)
		}
	case e.Mode == Insert:
		e.insertKey(k)
	case e.Mode == Command:
		e.commandKey(k)
	case e.Mode == Search:
		e.searchKey(k)
	default:
		if f, ok := normalKeys[k]; ok {
			f(e)
		}
	}
}

var normalKeys = map[string]func(*Editor){
	"h": (*Editor).left, "left": (*Editor).left,
	"l": (*Editor).right, "right": (*Editor).right,
	"j": func(e *Editor) { e.moveLines(1) }, "down": func(e *Editor) { e.moveLines(1) },
	"k": func(e *Editor) { e.moveLines(-1) }, "up": func(e *Editor) { e.moveLines(-1) },
	"C-d": func(e *Editor) { e.moveLines(max(e.Height/2, 1)) },
	"C-u": func(e *Editor) { e.moveLines(-max(e.Height/2, 1)) },
	"w":   (*Editor).wordNext, "b": (*Editor).wordPrev, "e": (*Editor).wordEnd,
	"x":   (*Editor).selectLine,
	"%":   (*Editor).selectAll,
	"f":   func(e *Editor) { e.awaitChar("find", func(e *Editor, c string) { e.findChar(c, false, false) }) },
	"t":   func(e *Editor) { e.awaitChar("till", func(e *Editor, c string) { e.findChar(c, true, false) }) },
	"F":   func(e *Editor) { e.awaitChar("find back", func(e *Editor, c string) { e.findChar(c, false, true) }) },
	"T":   func(e *Editor) { e.awaitChar("till back", func(e *Editor, c string) { e.findChar(c, true, true) }) },
	";":   func(e *Editor) { e.Sel.Anchor = e.Sel.Head },
	"v":   (*Editor).toggleSelect,
	"esc": func(e *Editor) { e.Mode, e.search.shown, e.runs.panel = Normal, false, false },
	"/":   (*Editor).startSearch,
	"n":   func(e *Editor) { e.searchNext(1) },
	"N":   func(e *Editor) { e.searchNext(-1) },
	"*":   (*Editor).searchSelection,
	"C-o": (*Editor).jumpBack,
	"C-i": (*Editor).jumpForward, "tab": (*Editor).jumpForward, // terminals often send C-i as tab

	"d": func(e *Editor) { e.checkpoint(); e.deleteSelection() },
	"c": func(e *Editor) { e.checkpoint(); e.deleteSelection(); e.Mode = Insert },
	"y": func(e *Editor) { e.yank(); e.Msg = "yanked" },
	"p": func(e *Editor) { e.paste(true) },
	"P": func(e *Editor) { e.paste(false) },
	"i": func(e *Editor) { from, _ := e.selRange(); e.startInsert(from) },
	"a": func(e *Editor) { _, to := e.selRange(); e.startInsert(to) },
	"A": func(e *Editor) { e.startInsert(e.Buf.Text.LineEnd(e.line())) },
	"I": func(e *Editor) { first, _ := e.selLines(); e.startInsert(e.firstNonBlank(first)) },
	"o": (*Editor).openBelow,
	"O": (*Editor).openAbove,
	"r": func(e *Editor) { e.awaitChar("replace with", (*Editor).replaceChars) },
	">": func(e *Editor) { e.indentLines(true) },
	"<": func(e *Editor) { e.indentLines(false) },
	"J": (*Editor).joinLines,
	"u": (*Editor).undoOnce,
	"U": (*Editor).redoOnce,

	"+": func(e *Editor) { e.reviewHunk(true, "") },
	"-": (*Editor).startReject,
	"#": (*Editor).startComment,

	"g":     func(e *Editor) { e.Menu = &gotoMenu },
	"m":     func(e *Editor) { e.Menu = &matchMenu },
	"]":     func(e *Editor) { e.Menu = &nextMenu },
	"[":     func(e *Editor) { e.Menu = &prevMenu },
	"space": func(e *Editor) { e.Menu = &spaceMenu },
	":": func(e *Editor) {
		e.Mode, e.Cmd, e.compl, e.cmdFiles, e.cmdRevs, e.histAt = Command, "", nil, nil, nil, -1
	},

	"enter": (*Editor).runAtCursor,
	"C-c":   (*Editor).cancelRun,
}

var gotoMenu = Menu{Title: "goto", Items: []MenuItem{
	{"g", "file start", (*Editor).fileStart},
	{"e", "file end", (*Editor).fileEnd},
	{"h", "line start", func(e *Editor) { e.setHead(e.Buf.Text.LineStart(e.line())) }},
	{"l", "line end", func(e *Editor) { e.setHead(e.Buf.Text.LineEnd(e.line())) }},
	{"s", "first non-blank", func(e *Editor) { e.setHead(e.firstNonBlank(e.line())) }},
	{"d", "definition", (*Editor).gotoDefinition},
	{"f", "file under the cursor", (*Editor).gotoFile},
	{"r", "references", (*Editor).findReferences},
}}

var nextMenu, prevMenu = jumpMenu(1), jumpMenu(-1)

// jumpMenu is the menu of ] (dir 1) or [ (dir -1).
func jumpMenu(dir int) Menu {
	m := Menu{Title: direction(dir)}
	for _, j := range []struct {
		key, desc string
		jump      func(*Editor, int)
	}{
		{"s", "step", (*Editor).stepTrail},
		{"d", "diagnostic", (*Editor).jumpDiag},
		{"r", "run", (*Editor).stepRun},
		{"f", "function", (*Editor).jumpFunc},
		{"e", "entry", (*Editor).jumpEntry},
	} {
		m.Items = append(m.Items, MenuItem{j.key, j.desc, func(e *Editor) { j.jump(e, dir) }})
	}
	return m
}

var matchMenu = Menu{Title: "match", Items: []MenuItem{
	{"m", "matching bracket", (*Editor).matchBracket},
}}

var spaceMenu = Menu{Title: "space", Items: []MenuItem{
	{"f", "files", (*Editor).openFilePicker},
	{"b", "buffers", (*Editor).openBufferPicker},
	{"t", "steps", (*Editor).openTrailPicker},
	{"s", "symbols", (*Editor).openSymbolPicker},
	{"n", "notes", (*Editor).openNotePicker},
	{"r", "saved runs", (*Editor).openRunPicker},
	{"o", "output", (*Editor).openOutput},
}}

func (e *Editor) toggleSelect() {
	if e.Mode == Select {
		e.Mode = Normal
	} else {
		e.Mode = Select
	}
}

func (e *Editor) insertKey(k string) {
	t := e.Buf.Text
	at := e.Sel.Head
	switch k {
	case "esc":
		e.Mode = Normal
	case "enter":
		e.insert("\n" + e.indent(e.line()))
	case "tab":
		e.insert("\t")
	case "backspace":
		if at > 0 {
			e.edit(e.prevRune(at), at, "")
		}
	case "del":
		if at < t.Len() {
			e.edit(at, e.nextRune(at), "")
		}
	case "left", "right", "up", "down":
		normalKeys[k](e)
	default:
		if utf8.RuneCountInString(k) == 1 {
			e.insert(k)
		} else if k == "space" {
			e.insert(" ")
		}
	}
}

func (e *Editor) commandKey(k string) {
	switch k {
	case "tab", "backtab":
		e.histAt = -1
	case "down", "up":
	default:
		e.compl, e.histAt = nil, -1 // the line changes; candidates follow it again
	}
	switch k {
	case "esc", "C-c":
		e.Mode = Normal
	case "enter":
		e.Mode = Normal
		e.remember(e.Cmd)
		e.execute(e.Cmd)
	case "backspace":
		if e.Cmd == "" {
			e.Mode = Normal
			return
		}
		_, n := utf8.DecodeLastRuneInString(e.Cmd)
		e.Cmd = e.Cmd[:len(e.Cmd)-n]
	case "space":
		e.Cmd += " "
	case "tab":
		if !e.stepCompletion(1) {
			e.completeCommand()
		}
	case "backtab":
		e.stepCompletion(-1)
	case "up", "down": // the history, unless there's an argument to complete
		dir := map[string]int{"up": -1, "down": 1}[k]
		if e.histAt >= 0 || !e.stepCompletion(dir) {
			e.stepHistory(dir)
		}
	default:
		if utf8.RuneCountInString(k) == 1 {
			e.Cmd += k
		}
	}
}

// saveAs gives the buffer a file name and writes it. Unless forced, it
// refuses to overwrite another file that exists.
func (e *Editor) saveAs(path string, force bool) {
	abs, err := filepath.Abs(path)
	if err != nil {
		e.Msg = failed("saving "+path, err)
		return
	}
	if b := e.Find(abs); b != nil && b != e.Buf {
		e.Msg = path + " is already open"
		return
	}
	b := e.Buf
	oldPath, oldName, oldDisk := b.Path, b.Name, b.disk
	if abs != b.Path {
		b.Path, b.Name, b.disk = abs, path, diskState{}
	}
	if !e.save(force) {
		b.Path, b.Name, b.disk = oldPath, oldName, oldDisk
	}
}

// write saves the buffer, as path if given, for :w and :w!.
func (e *Editor) write(path string, force bool) {
	if path == "" {
		e.save(force)
	} else {
		e.saveAs(path, force)
	}
}

// reloadFile rereads the buffer's file, discarding unsaved changes; undo
// brings them back.
func (e *Editor) reloadFile() {
	b := e.Buf
	if b.Path == "" || b.output {
		e.Msg = "no file to reload"
		return
	}
	if _, err := os.Stat(b.Path); err != nil {
		e.Msg = failed("reloading "+b.Name, err)
		return
	}
	e.checkpointBuf(b)
	if ed, ok := b.reload(); ok {
		e.moveCursor(b, ed)
		e.Msg = "reloaded " + b.Name + " (u brings your version back)"
		return
	}
	b.undo = b.undo[:len(b.undo)-1]
	e.Msg = b.Name + " is unchanged on disk"
}

// openFile shows the file at path, opening it if needed. An untouched
// scratch buffer is closed rather than kept around.
func (e *Editor) openFile(path string) {
	abs, err := filepath.Abs(path)
	if err != nil {
		e.Msg = failed("opening "+path, err)
		return
	}
	b, err := e.OpenBuffer(abs)
	if err != nil {
		e.Msg = failed("opening "+e.shortPath(abs), err)
		return
	}
	old := e.Buf
	e.pushJump()
	e.SwitchTo(b)
	if old != b && old.Path == "" && !old.Dirty() && old.Text.Len() == 0 {
		for i, x := range e.Bufs {
			if x == old {
				e.Bufs = append(e.Bufs[:i], e.Bufs[i+1:]...)
				break
			}
		}
	}
}

// save writes the buffer; forced, even over changes made on disk.
func (e *Editor) save(force bool) bool {
	write := e.Buf.Save
	if force {
		write = e.Buf.Overwrite
	}
	if err := write(); err != nil {
		e.Msg = failed("saving "+e.Buf.Name, err)
		return false
	}
	e.rulesChanged(e.Buf.Path)
	e.Msg = fmt.Sprintf("wrote %s (%d bytes)", e.Buf.Name, e.Buf.Text.Len())
	return true
}

// failed reads like "saving x.go failed: permission denied". what names the
// file, relative to the project root, so the absolute path an os error
// repeats is dropped.
func failed(what string, err error) string {
	if pe, ok := errors.AsType[*fs.PathError](err); ok {
		err = pe.Err
	}
	return what + " failed: " + err.Error()
}

// shortPath returns path relative to the project root if it's inside it.
func (e *Editor) shortPath(path string) string {
	if rel, ok := e.underRoot(path); ok {
		return rel
	}
	return path
}

// edit replaces [start, end) with s as the user and leaves the cursor after s.
func (e *Editor) edit(start, end int, s string) {
	e.Buf.Replace(start, end, []byte(s))
	e.Sel = Selection{start + len(s), start + len(s)}
	e.goal = -1
}

func (e *Editor) insert(s string) { e.edit(e.Sel.Head, e.Sel.Head, s) }

func (e *Editor) startInsert(at int) {
	e.checkpoint()
	e.Sel = Selection{at, at}
	e.Mode = Insert
}

func (e *Editor) deleteSelection() {
	from, to := e.selRange()
	e.yank()
	e.edit(from, to, "")
	if e.Mode == Select {
		e.Mode = Normal
	}
}

func (e *Editor) yank() {
	from, to := e.selRange()
	e.register = string(e.Buf.Text.Slice(from, to))
}

func (e *Editor) paste(after bool) {
	if e.register == "" {
		return
	}
	e.checkpoint()
	from, to := e.selRange()
	at := from
	if after {
		at = to
	}
	e.Buf.Replace(at, at, []byte(e.register))
	e.Sel = Selection{at, e.prevRune(at + len(e.register))}
}

func (e *Editor) openBelow() {
	line := e.line()
	e.startInsert(e.Buf.Text.LineEnd(line))
	e.insert("\n" + e.indent(line))
}

func (e *Editor) openAbove() {
	line := e.line()
	ind := e.indent(line)
	e.startInsert(e.Buf.Text.LineStart(line))
	e.insert(ind + "\n")
	e.Sel = Selection{e.Sel.Head - 1, e.Sel.Head - 1}
}

// indent returns the leading spaces and tabs of line.
func (e *Editor) indent(line int) string {
	b := e.Buf.Text.Line(line)
	return string(b[:len(b)-len(strings.TrimLeft(string(b), " \t"))])
}

// checkpoint records the state before a change for undo.
func (e *Editor) checkpoint() { e.checkpointBuf(e.Buf) }

func (e *Editor) undoOnce() {
	b := e.Buf
	if len(b.undo) == 0 {
		e.Msg = "nothing to undo"
		return
	}
	b.redo = append(b.redo, snapshot{b.Text, e.Sel})
	e.restore(&b.undo)
}

func (e *Editor) redoOnce() {
	b := e.Buf
	if len(b.redo) == 0 {
		e.Msg = "nothing to redo"
		return
	}
	b.undo = append(b.undo, snapshot{b.Text, e.Sel})
	e.restore(&b.redo)
}

func (e *Editor) restore(stack *[]snapshot) {
	s := (*stack)[len(*stack)-1]
	*stack = (*stack)[:len(*stack)-1]
	e.Buf.Restore(s.text)
	e.Sel = s.sel
}

// SwitchTo shows b, saving the current buffer's view.
func (e *Editor) SwitchTo(b *Buffer) {
	b.shown = true
	e.use(b)
	if b == e.Buf {
		return
	}
	e.Buf.sel, e.Buf.top = e.Sel, e.Top
	e.Buf, e.Sel, e.Top, e.TopSub = b, b.sel, b.top, 0
	e.Mode, e.goal = Normal, -1
	e.refresh(b)
}

// refresh rereads b's file if it changed on disk and b has no unsaved
// changes, keeping b's cursor on the same text.
func (e *Editor) refresh(b *Buffer) {
	if ed, ok := b.Refresh(); ok {
		e.moveCursor(b, ed)
	}
}

// Find returns the open buffer for an absolute path, or nil.
func (e *Editor) Find(path string) *Buffer {
	for _, b := range e.Bufs {
		if b.Path == path {
			return b
		}
	}
	return nil
}

// OpenBuffer returns the buffer for path, opening it in the background if needed.
func (e *Editor) OpenBuffer(path string) (*Buffer, error) {
	if b := e.Find(path); b != nil {
		e.refresh(b)
		e.use(b)
		return b, nil
	}
	b, err := Open(path)
	if err != nil {
		return nil, err
	}
	if rel, ok := e.underRoot(path); ok {
		b.Name = rel
	}
	e.Bufs = append(e.Bufs, b)
	e.use(b)
	return b, nil
}

// checkpointBuf records b's state for undo, whether or not it is on screen.
func (e *Editor) checkpointBuf(b *Buffer) {
	sel := b.sel
	if b == e.Buf {
		sel = e.Sel
	}
	b.undo, b.redo = append(b.undo, snapshot{b.Text, sel}), nil
}

// moveCursor keeps b's cursor in the text through edit ed.
func (e *Editor) moveCursor(b *Buffer, ed text.Edit) {
	sel := &b.sel
	if b == e.Buf {
		sel = &e.Sel
	}
	sel.Anchor, sel.Head = ed.Map(sel.Anchor, false), ed.Map(sel.Head, false)
}

// RefreshVisible rereads the visible buffer's file if it changed on disk and
// the buffer has no unsaved changes, as when an agent edits it with its own
// tools. Other buffers are reread when they are shown.
func (e *Editor) RefreshVisible() { e.refresh(e.Buf) }
