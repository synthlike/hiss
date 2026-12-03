package core

import (
	"fmt"
	"slices"
)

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
