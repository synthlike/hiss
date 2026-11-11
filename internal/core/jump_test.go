package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// otherFile writes g.txt next to e's buffer and returns its path.
func otherFile(t *testing.T, e *Editor, content string) string {
	t.Helper()
	path := filepath.Join(e.Root, "g.txt")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestHeldProposalTakesIdleUserToIt(t *testing.T) {
	e := projectEditor(t, "a\n")
	f := e.Buf
	other := otherFile(t, e, "x\ny\nz\n")
	hold := func(old, new string) {
		t.Helper()
		ps, err := e.ProposeEdit("claude", other, old, new, false, nil, "")
		if err != nil {
			t.Fatal(err)
		}
		e.Settle("claude", ps, true)
	}
	hold("z", "Z")
	if e.Buf.Path != other || e.line() != 2 {
		t.Fatalf("on %s line %d, want the first held hunk", e.Buf.Name, e.line())
	}
	e.SwitchTo(f)
	hold("x", "X") // one is pending already: the status line says it
	if e.Buf != f {
		t.Errorf("moved to %s with a hunk already pending", e.Buf.Name)
	}

	e = projectEditor(t, "a\n")
	f = e.Buf
	other = otherFile(t, e, "x\ny\nz\n")
	keys(e, "i")
	hold("z", "Z")
	if e.Buf != f || e.Mode != Insert {
		t.Errorf("moved to %s while typing", e.Buf.Name)
	}
}

func TestShowTrailOpensFirstStep(t *testing.T) {
	e := projectEditor(t, "a\nb\nc\n")
	f := e.Buf
	other := otherFile(t, e, "g\nh\n")
	if err := e.ShowTrail("claude", "tour", []StepInput{{Path: other, Line: 2, Note: "h"}}); err != nil {
		t.Fatal(err)
	}
	if e.Buf.Path != other || e.line() != 1 {
		t.Fatalf("on %s line %d, want step 1", e.Buf.Name, e.line())
	}
	e.SwitchTo(f)
	keys(e, "i")
	if err := e.ShowTrail("claude", "tour", []StepInput{{Path: other, Line: 1, Note: "g"}}); err != nil {
		t.Fatal(err)
	}
	if e.Buf != f || e.Mode != Insert {
		t.Errorf("moved to %s while typing", e.Buf.Name)
	}
}

func TestShowReviewOpensFirstHunk(t *testing.T) {
	e, _, _ := gitRepo(t)
	f := e.Buf
	path := filepath.Join(e.Root, "a.txt")
	os.WriteFile(path, []byte(strings.Replace(tenLines, "two\n", "TWO\n", 1)), 0o600)
	keys(e, "i")
	if _, _, err := e.ShowReview("claude", "t", "", nil, nil); err != nil {
		t.Fatal(err)
	}
	if e.Buf != f {
		t.Errorf("moved to %s while typing", e.Buf.Name)
	}
	keys(e, "esc")
	if _, _, err := e.ShowReview("claude", "t", "", nil, nil); err != nil {
		t.Fatal(err)
	}
	if e.Buf.Path != path || e.line() != 1 {
		t.Errorf("on %s line %d, want hunk 1", e.Buf.Name, e.line())
	}
}
