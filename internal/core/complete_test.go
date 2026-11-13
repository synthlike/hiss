package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/synthlike/hiss/internal/text"
)

// project makes a directory with files (not a git repository, so they're
// found by walking it), changes to it, and opens an editor rooted there.
func project(t *testing.T, files ...string) *Editor {
	t.Helper()
	root := t.TempDir()
	for _, f := range files {
		p := filepath.Join(root, f)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("one\ntwo\nthree\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(root)
	e := New(Scratch())
	e.Root = root
	e.Resize(80, 10)
	return e
}

func TestEditCompletesProjectFiles(t *testing.T) {
	e := project(t, "main.go", "sub/b.txt", "sub/bb.txt")
	keys(e, ": e space t x t")
	if got := hintKeys(e); !equal(got, []string{"sub/b.txt", "sub/bb.txt"}) {
		t.Fatalf("hints for txt = %q", got)
	}
	for _, c := range []struct{ key, want string }{
		{"tab", "e sub/b.txt"},
		{"tab", "e sub/bb.txt"},
		{"tab", "e sub/b.txt"}, // wraps
		{"up", "e sub/bb.txt"},
		{"down", "e sub/b.txt"},
	} {
		keys(e, c.key)
		if e.Cmd != c.want {
			t.Errorf("after %s: %q, want %q", c.key, e.Cmd, c.want)
		}
	}
	if m := e.CommandHints(); m.Current != 1 {
		t.Errorf("highlighted %d, want the first hint", m.Current)
	}
	keys(e, "backspace") // typing filters again: "sub/b.tx" matches both
	if got := hintKeys(e); len(got) != 2 || e.CommandHints().Current != 0 {
		t.Errorf("after typing: %q, highlighted %d", got, e.CommandHints().Current)
	}
	e.Cmd = "e sub/b.txt"
	keys(e, "enter")
	if !strings.HasSuffix(e.Buf.Path, filepath.Join("sub", "b.txt")) {
		t.Errorf("opened %q", e.Buf.Path)
	}
}

func TestPathCompletionListsDirectories(t *testing.T) {
	e := project(t, "sub/b.txt", "src/c.go")
	e.Mode, e.Cmd = Command, "e ./s"
	if got := hintKeys(e); !equal(got, []string{"./src/", "./sub/"}) {
		t.Errorf("hints = %q", got)
	}
	e.Cmd = "e ./sub/"
	keys(e, "tab")
	if e.Cmd != "e ./sub/b.txt" {
		t.Errorf("completed to %q", e.Cmd)
	}
}

func TestCommandsWithoutPathsKeepTheirHints(t *testing.T) {
	e := project(t, "a.txt")
	e.Mode, e.Cmd = Command, "comment a"
	if got := hintKeys(e); len(got) != 1 || !strings.HasPrefix(got[0], "c / comment") {
		t.Errorf("hints = %q", got)
	}
	keys(e, "tab")
	if e.Cmd != "comment a" {
		t.Errorf("tab changed the line to %q", e.Cmd)
	}
}

func TestGotoFile(t *testing.T) {
	e := project(t, "sub/b.txt", "notes.md")
	e.openFile("notes.md")
	e.Buf.Replace(0, e.Buf.Text.Len(), []byte("see (sub/b.txt:2:3), or nope.txt\n"), text.Origin{})
	e.Sel = Selection{6, 6} // on "sub"
	keys(e, "g f")
	if !strings.HasSuffix(e.Buf.Path, filepath.Join("sub", "b.txt")) || e.line() != 1 {
		t.Fatalf("at %s line %d (%s)", e.Buf.Path, e.line()+1, e.Msg)
	}
	if col := e.Sel.Head - e.Buf.Text.LineStart(1); col != 2 {
		t.Errorf("column %d, want 3rd byte", col+1)
	}
	keys(e, "C-o")
	e.Sel = Selection{30, 30} // on "nope.txt"
	keys(e, "g f")
	if e.Msg != "no file nope.txt" {
		t.Errorf("msg = %q", e.Msg)
	}
}

func TestReviewCompletesBranchesAndCommits(t *testing.T) {
	e := project(t, "a.txt")
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "first change"},
		{"branch", "fix-login"},
		{"-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "tidy the parser"},
	} {
		if _, err := git(e.Root, args...); err != nil {
			t.Fatal(err)
		}
	}
	e.Mode, e.Cmd = Command, "rv fix"
	if got := hintKeys(e); len(got) != 1 || got[0] != "fix-login" {
		t.Errorf("hints for fix = %q", got)
	}
	e.Cmd = "rv parser" // by subject: main's tip, and the commit itself
	m := e.CommandHints()
	if len(m.Items) != 2 || m.Items[0].Key != "main" || len(m.Items[1].Key) < 7 ||
		m.Items[1].Desc != "tidy the parser" {
		t.Errorf("hints for parser = %+v", m.Items)
	}
	e.Cmd = "rv main..fix"
	keys(e, "tab")
	if e.Cmd != "rv main..fix-login" {
		t.Errorf("range completed to %q", e.Cmd)
	}
}

func TestPRCompletionAsksGhOnce(t *testing.T) {
	e := project(t, "a.txt")
	calls := 0
	old := listPRs
	listPRs = func(string) ([]candidate, error) {
		calls++
		return []candidate{{"12", "Fix login (ann)"}, {"15", "Parser speedup (bo)"}}, nil
	}
	t.Cleanup(func() { listPRs = old })
	e.Mode, e.Cmd = Command, "pr speed"
	m := e.CommandHints()
	if len(m.Items) != 1 || m.Items[0].Key != "15" || m.Items[0].Desc != "Parser speedup (bo)" {
		t.Errorf("hints = %+v", m.Items)
	}
	e.Cmd = "pr #1"
	keys(e, "tab")
	if e.Cmd != "pr 12" || calls != 1 {
		t.Errorf("line %q after %d gh calls", e.Cmd, calls)
	}
}

func TestCommandHistory(t *testing.T) {
	e := project(t, "a.txt")
	for _, c := range []string{"n one", "env", "n two"} {
		keys(e, ":")
		e.Cmd = c
		keys(e, "enter")
	}
	keys(e, ":")
	for _, c := range []struct{ key, want string }{
		{"up", "n two"},
		{"up", "env"},
		{"up", "n one"},
		{"up", "n one"}, // the oldest stays
		{"down", "env"},
		{"down", "n two"},
		{"down", ""}, // back to what was typed
	} {
		keys(e, c.key)
		if e.Cmd != c.want {
			t.Errorf("after %s: %q, want %q", c.key, e.Cmd, c.want)
		}
	}
	keys(e, "n up") // only lines starting with what's typed
	if e.Cmd != "n two" {
		t.Errorf("filtered: %q", e.Cmd)
	}
	keys(e, "up")
	if e.Cmd != "n one" {
		t.Errorf("filtered, older: %q", e.Cmd)
	}
	keys(e, "esc : e space up") // an argument to complete wins over the history
	if !strings.HasPrefix(e.Cmd, "e ") || e.Cmd == "e " {
		t.Errorf("completion: %q", e.Cmd)
	}
}
