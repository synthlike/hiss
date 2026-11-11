package core

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// openFiles writes n files next to the editor's file and opens them as an
// agent would, in the background.
func openFiles(t *testing.T, e *Editor, n int) []*Buffer {
	t.Helper()
	var bs []*Buffer
	for i := range n {
		path := filepath.Join(filepath.Dir(e.Buf.Path), fmt.Sprintf("o%d.txt", i))
		if err := os.WriteFile(path, []byte("x\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		b, err := e.OpenBuffer(path)
		if err != nil {
			t.Fatal(err)
		}
		bs = append(bs, b)
	}
	return bs
}

func TestCloseBuffer(t *testing.T) {
	e := newEditor(t, "a\n")
	first := e.Buf
	bs := openFiles(t, e, 2)
	e.SwitchTo(bs[1])
	e.SwitchTo(bs[0])
	e.execute("bc")
	if slices.Contains(e.Bufs, bs[0]) || e.Buf != bs[1] {
		t.Fatalf(":bc should close the buffer and show the last used one; on %s, msg %q", e.Buf.Name, e.Msg)
	}
	e.execute("bc")
	if e.Buf != first {
		t.Fatalf("second :bc shows %s, want %s", e.Buf.Name, first.Name)
	}
	e.execute("bc")
	if len(e.Bufs) != 1 || e.Buf.Path != "" {
		t.Fatalf("closing the last buffer should leave a scratch buffer, have %d buffers, on %q", len(e.Bufs), e.Buf.Name)
	}
}

func TestCloseBufferRefuses(t *testing.T) {
	e := newEditor(t, "a\n")
	openFiles(t, e, 1)
	e.Buf.Replace(0, 0, []byte("x"), You)
	e.execute("bc")
	if !slices.Contains(e.Bufs, e.Buf) || !strings.Contains(e.Msg, "unsaved changes") {
		t.Errorf(":bc on a dirty buffer: msg %q", e.Msg)
	}
	e.execute("w")
	propose(t, e, "xa", "y")
	e.execute("bc")
	if !slices.Contains(e.Bufs, e.Buf) || !strings.Contains(e.Msg, "1 pending hunk") {
		t.Errorf(":bc with a pending hunk: msg %q", e.Msg)
	}
}

func TestCloseBufferTellsLanguageServer(t *testing.T) {
	e := newGoEditor(t, "package a\n")
	f, _ := fakeLSP(t, e)
	e.SyncLSP()
	path := e.Buf.Path
	e.execute("bc")
	if last := f.sent[len(f.sent)-1]; last.op != "close" || last.text != path {
		t.Errorf("last sent %+v, want a close of %s", last, path)
	}
}

func TestCloseIdle(t *testing.T) {
	e := newEditor(t, "a\n")
	bs := openFiles(t, e, maxIdle+3)
	e.SwitchTo(bs[0]) // seen: stays
	e.SwitchTo(e.Bufs[0])
	if _, err := e.ProposeEdit("claude", bs[1].Path, "x", "y", false, nil, ""); err != nil {
		t.Fatal(err)
	}
	e.CloseIdle()
	// Idle are bs[1:] less bs[1], which has a pending proposal: maxIdle+1 of
	// them, so the oldest, bs[2], is closed.
	for i, b := range bs {
		if open := slices.Contains(e.Bufs, b); open == (i == 2) {
			t.Errorf("%s open = %v", b.Name, open)
		}
	}
}

func TestReopenedBufferRefusesOldVersions(t *testing.T) {
	e := newEditor(t, "a\n")
	b := openFiles(t, e, 1)[0]
	e.SwitchTo(b)
	b.Replace(0, 0, []byte("y"), You)
	e.execute("w")
	old := b.Version
	e.execute("bc")
	base := old
	_, err := e.ProposeEdit("claude", b.Path, "yx", "z", false, &base, "")
	if err == nil || !strings.Contains(err.Error(), "re-read") {
		t.Errorf("base version %d from before the close: err %v", base, err)
	}
	r, err := e.Load(b.Path)
	if err != nil {
		t.Fatal(err)
	}
	base = r.Version
	if _, err := e.ProposeEdit("claude", b.Path, "yx", "z", false, &base, ""); err != nil {
		t.Errorf("base version %d read after the close: %v", base, err)
	}
}
