package core

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/synthlike/hiss/internal/text"
)

// Buffer is a file's contents as edited in hiss, plus the view state that is
// restored when the user switches back to it.
type Buffer struct {
	Path    string // absolute
	Name    string // as shown to the user
	Text    text.Text
	Version int       // bumped on every change
	saved   int       // Version at the last load or save
	output  bool      // a run's output (*out*): not a file, never unsaved
	disk    diskState // the file as hiss last read or wrote it

	log     []logged    // the latest edits, for checking proposals against old versions
	logFrom int         // the log holds every edit after this version
	pending []*Proposal // pending proposals, kept in step with edits
	applied []*Proposal // proposals applied without review, likewise
	anchors []*anchor   // offsets other things point at, kept in step with edits

	diags   []*Diag    // the language server's latest outside pending proposals, by start
	lspOpen bool       // the language server has the buffer open
	lspName string     // that server's name, once open
	lspKey  string     // syncKey when last sent
	lspSeq  int        // document version last sent
	diagSeq int        // document version the diagnostics are for
	sent    []sentText // texts sent to the server, oldest first, for placing its diagnostics

	sel        Selection
	top        int
	undo, redo []snapshot
	shown      bool // the user has had it on screen; agents' other buffers may be closed when idle
	used       int  // Editor.useSeq when last opened, shown or used by an agent
}

type logged struct {
	version int // Version after the edit
	edit    text.Edit
}

// Scratch returns an empty buffer without a file; :w <path> gives it one.
func Scratch() *Buffer {
	return &Buffer{Name: "[scratch]", Text: text.New(nil, text.Origin{})}
}

// Open reads path into a buffer. A missing file gives an empty buffer.
func Open(path string) (*Buffer, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(abs)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	b := &Buffer{Path: abs, Name: path, Text: text.New(data, text.Origin{})}
	b.disk = diskState{err == nil, sha256.Sum256(data)}
	return b, nil
}

// diskState is what a buffer's file held when hiss last read or wrote it.
type diskState struct {
	exists bool
	sum    [sha256.Size]byte
}

// synced records that data, the buffer's text, is what the file holds.
func (b *Buffer) synced(data []byte, exists bool) {
	b.saved = b.Version
	b.disk = diskState{exists, sha256.Sum256(data)}
}

// changedOnDisk explains how the file differs from what hiss last read or
// wrote, or returns "". A deleted file hasn't changed: saving loses nothing.
// Contents are compared, not mtimes, so a touch or a checkout of the same
// bytes doesn't count.
func (b *Buffer) changedOnDisk() string {
	data, err := os.ReadFile(b.Path)
	switch {
	case err != nil:
		return ""
	case !b.disk.exists:
		return "the file exists on disk (:w! overwrites it)"
	case sha256.Sum256(data) != b.disk.sum:
		return "changed on disk since hiss read it (:w! overwrites, :e! reloads)"
	}
	return ""
}

// PendingCount returns the number of pending proposals in the buffer.
func (b *Buffer) PendingCount() int { return len(b.pending) }

// Dirty reports whether the buffer has changes not written to disk.
func (b *Buffer) Dirty() bool { return !b.output && b.Version != b.saved }

// Replace edits the buffer and returns the edit for mapping positions.
// Pending proposals whose text the edit touches become stale, unless tweaked.
func (b *Buffer) Replace(start, end int, s []byte, o text.Origin) text.Edit {
	e := text.Edit{Start: start, End: end, Len: len(s)}
	if start == end && len(s) == 0 {
		return e
	}
	b.Text = b.Text.Replace(start, end, s, o)
	b.record(e)
	return e
}

// Restore replaces the whole text with t (for undo), recording the smallest
// edit that turns the old text into t.
func (b *Buffer) Restore(t text.Text) text.Edit {
	old, nw := b.Text.Bytes(), t.Bytes()
	p := 0
	for p < len(old) && p < len(nw) && old[p] == nw[p] {
		p++
	}
	s := 0
	for s < len(old)-p && s < len(nw)-p && old[len(old)-1-s] == nw[len(nw)-1-s] {
		s++
	}
	e := text.Edit{Start: p, End: len(old) - s, Len: len(nw) - p - s}
	b.Text = t
	b.record(e)
	return e
}

// anchor is an offset into a buffer that moves with edits.
type anchor struct{ off int }

func (b *Buffer) anchor(off int) *anchor {
	a := &anchor{off}
	b.anchors = append(b.anchors, a)
	return a
}

func (b *Buffer) release(a *anchor) {
	b.anchors = slices.DeleteFunc(b.anchors, func(x *anchor) bool { return x == a })
}

func (b *Buffer) record(e text.Edit) {
	b.Version++
	b.log = append(b.log, logged{b.Version, e})
	if len(b.log) >= 2*maxLog { // trimmed in batches, copying so the old array is freed
		b.log = slices.Clone(b.log[len(b.log)-maxLog:])
		b.logFrom = b.log[0].version - 1
	}
	for _, a := range b.anchors {
		a.off = e.Map(a.off, false) // text typed at an anchor goes after it
	}
	for _, p := range b.applied {
		p.trackApplied(e.Start, e.End, e.Len)
	}
	keep := b.pending[:0]
	for _, p := range b.pending {
		switch {
		case p.Tweaked && e.Start == p.End && p.End > p.Start && b.Text.Slice(p.End-1, p.End)[0] == '\n':
			// the start of the line after the proposal: not part of it
		case p.Tweaked && e.Start <= p.End && e.End >= p.Start: // the user is editing the proposal itself
			p.Start, p.End = min(p.Start, e.Start), max(p.End, e.End)+e.Len-(e.End-e.Start)
		case overlaps(e.Start, e.End, p.Start, p.End):
			p.Status, p.Reason = Stale, userEdited
			continue
		case e.End <= p.Start:
			d := e.Len - (e.End - e.Start)
			p.Start, p.End = p.Start+d, p.End+d
		}
		keep = append(keep, p)
	}
	clear(b.pending[len(keep):])
	b.pending = keep
}

// maxLog is how many edits a buffer's log keeps at least. Checking against
// an older version is refused: the agent re-reads. Checks cost up to the
// square of the log's length, so it's kept short.
const maxLog = 1000

// knows reports whether the log has every edit since version.
func (b *Buffer) knows(version int) bool { return version >= b.logFrom }

// ChangedSince reports whether any edit after version touched [start, end) of
// the current text. Version must be one the log knows.
func (b *Buffer) ChangedSince(version, start, end int) bool {
	for i, l := range b.log {
		if l.version <= version {
			continue
		}
		a, z := l.edit.Start, l.edit.Start+l.edit.Len
		for _, later := range b.log[i+1:] {
			a, z = later.edit.Map(a, false), later.edit.Map(z, true)
		}
		if overlaps(a, z, start, end) {
			return true
		}
	}
	return false
}

// mapFrom maps an offset in the text at version to the current text. For a
// version older than the log, it maps through the edits the log still has:
// close enough for placing diagnostics a far-behind server sent.
func (b *Buffer) mapFrom(version, off int, after bool) int {
	for _, l := range b.log {
		if l.version > version {
			off = l.edit.Map(off, after)
		}
	}
	return off
}

// overlaps reports whether range [a, b) touches [s, e). An empty range is a
// point: it touches a range it falls strictly inside, or an equal point.
func overlaps(a, b, s, e int) bool {
	switch {
	case a == b && s == e:
		return a == s
	case a == b:
		return s < a && a < e
	case s == e:
		return a < s && s < b
	}
	return a < e && b > s
}

// Refresh rereads the file if it has changed on disk and the buffer has no
// unsaved changes of its own. It returns the edit that took the buffer to the
// file's text, and whether there was one.
func (b *Buffer) Refresh() (text.Edit, bool) {
	if b.Path == "" || b.output || b.Dirty() {
		return text.Edit{}, false
	}
	return b.reload()
}

// reload replaces the text with the file's, discarding unsaved changes. A
// missing file leaves the buffer as it is.
func (b *Buffer) reload() (text.Edit, bool) {
	data, err := os.ReadFile(b.Path)
	if err != nil {
		return text.Edit{}, false
	}
	if bytes.Equal(data, b.Text.Bytes()) {
		b.synced(data, true)
		return text.Edit{}, false
	}
	e := b.Restore(text.New(data, text.Origin{}))
	b.synced(data, true)
	return e, true
}

// Save writes the buffer atomically, keeping the file's permissions. It
// refuses when the file changed on disk since hiss last read or wrote it, so
// a change made outside hiss is never lost silently.
func (b *Buffer) Save() error { return b.save(false) }

// Overwrite saves the buffer even if the file changed on disk.
func (b *Buffer) Overwrite() error { return b.save(true) }

func (b *Buffer) save(force bool) error {
	if b.Path == "" {
		return errors.New("no file name; use :w <path>")
	}
	if !force {
		if why := b.changedOnDisk(); why != "" {
			return errors.New(why)
		}
	}
	mode := fs.FileMode(0o644)
	if fi, err := os.Stat(b.Path); err == nil {
		mode = fi.Mode().Perm()
	}
	if err := os.MkdirAll(filepath.Dir(b.Path), 0o755); err != nil { // new files in new directories
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(b.Path), ".hiss-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name()) // no-op after a successful rename
	data := b.Text.Bytes()
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Chmod(mode); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(f.Name(), b.Path); err != nil {
		return err
	}
	b.synced(data, true)
	return nil
}

// Lines counts lines the way agents and cat -n do: a trailing newline ends
// the last line rather than starting an empty one.
func (b *Buffer) Lines() int {
	n := b.Text.LineCount()
	if b.Text.Len() > 0 && b.Text.LineStart(n-1) == b.Text.Len() {
		n--
	}
	return n
}
