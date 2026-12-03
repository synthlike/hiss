package core

import (
	"cmp"
	"fmt"
	"slices"
)

// maxIdle is how many idle buffers stay open: ones trails and reviews opened
// that the user hasn't looked at and that hold nothing to show or save. Beyond it
// the least recently used are closed, so the language server and the
// per-event scans don't grow with every file an agent reads.
const maxIdle = 10

// use marks b as the most recently used buffer.
func (e *Editor) use(b *Buffer) {
	e.useSeq++
	b.used = e.useSeq
}

// closeBuffer is :bc: it closes the buffer on screen and shows the one used
// before it, unless closing would lose unsaved changes or trail steps.
func (e *Editor) closeBuffer() {
	b := e.Buf
	if why := e.holds(b); why != "" {
		e.Msg = fmt.Sprintf("%s has %s", b.Name, why)
		return
	}
	next := e.lastUsed(b)
	if next == nil {
		next = Scratch()
		e.Bufs = append(e.Bufs, next)
	}
	e.SwitchTo(next)
	e.close(b)
	e.Msg = "closed " + b.Name
}

// holds says what closing b would lose, or "".
func (e *Editor) holds(b *Buffer) string {
	switch {
	case b.Dirty():
		return "unsaved changes (:w, or :e! to drop them)"
	case e.inTrail(b):
		return "trail steps (:tc clears the trail)"
	}
	return ""
}

func (e *Editor) inTrail(b *Buffer) bool {
	return e.trail != nil && slices.ContainsFunc(e.trail.Steps, func(s *Step) bool { return s.Buf == b })
}

// lastUsed returns the most recently used buffer other than b, or nil.
func (e *Editor) lastUsed(b *Buffer) *Buffer {
	var best *Buffer
	for _, x := range e.Bufs {
		if x != b && (best == nil || x.used > best.used) {
			best = x
		}
	}
	return best
}

// close drops b from the open buffers and tells its language server.
func (e *Editor) close(b *Buffer) {
	e.Bufs = slices.DeleteFunc(e.Bufs, func(x *Buffer) bool { return x == b })
	if b.lspOpen {
		if c := e.servers[b.lspName]; c != nil {
			c.Close(b.Path)
		}
		b.lspOpen = false
	}
	if e.related.buf == b || e.related.want.buf == b {
		e.related = relatedState{}
	}
}

// CloseIdle closes the least recently used idle buffers beyond maxIdle. The
// UI calls it between events, when no tool is midway through opening files.
func (e *Editor) CloseIdle() {
	var idle []*Buffer
	for _, b := range e.Bufs {
		if !b.shown && !b.output && b != e.Buf && e.holds(b) == "" {
			idle = append(idle, b)
		}
	}
	if len(idle) <= maxIdle {
		return
	}
	slices.SortFunc(idle, func(a, b *Buffer) int { return cmp.Compare(a.used, b.used) })
	for _, b := range idle[:len(idle)-maxIdle] {
		e.close(b)
	}
}
