package core

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestFilePicker(t *testing.T) {
	e := newEditor(t, "x\n") // f.txt in a temp dir, which is not a git repository
	e.Root = filepath.Dir(e.Buf.Path)
	for _, f := range []string{"a.go", "sub/b.go", ".hidden/c.go"} {
		p := filepath.Join(e.Root, f)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("package x\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	keys(e, "space f")
	if e.Picker == nil {
		t.Fatalf("no picker: %q", e.Msg)
	}
	var labels []string
	for _, it := range e.Picker.Items {
		labels = append(labels, it.Label)
	}
	slices.Sort(labels)
	if want := []string{"a.go", "f.txt", filepath.Join("sub", "b.go")}; !slices.Equal(labels, want) {
		t.Errorf("files = %v, want %v", labels, want)
	}
	keys(e, "s u b enter")
	if e.Buf.Name != filepath.Join("sub", "b.go") || e.Buf.Text.String() != "package x\n" {
		t.Errorf("opened %q: %q", e.Buf.Name, e.Buf.Text.String())
	}
}

func TestBufferPicker(t *testing.T) {
	e := newEditor(t, "x\n")
	e.Root = filepath.Dir(e.Buf.Path)
	first := e.Buf
	if _, err := e.OpenBuffer(filepath.Join(e.Root, "new.go")); err != nil {
		t.Fatal(err)
	}
	keys(e, "space b")
	if e.Picker == nil || len(e.Picker.Items) != 2 {
		t.Fatalf("picker = %+v", e.Picker)
	}
	keys(e, "n e w enter")
	if e.Buf.Name != "new.go" {
		t.Errorf("switched to %q", e.Buf.Name)
	}
	keys(e, "space b enter") // first item: the original buffer
	if e.Buf != first {
		t.Errorf("switched to %q", e.Buf.Name)
	}
}

func TestPickerCachesMatches(t *testing.T) {
	p := &Picker{Items: []PickItem{{Label: "a"}, {Label: "b"}}}
	if len(p.Matches()) != 2 {
		t.Fatal("want all items for an empty query")
	}
	p.Query = "b"
	if ms := p.Matches(); len(ms) != 1 || ms[0].Label != "b" {
		t.Errorf("matches for b = %+v", ms)
	}
}

func TestUnderRoot(t *testing.T) {
	e := &Editor{Root: "/p/root"}
	for _, c := range []struct {
		path, rel string
		ok        bool
	}{
		{"/p/root", ".", true},
		{"/p/root/a/b.go", "a/b.go", true},
		{"/p/root/..x/f", "..x/f", true}, // a name starting with "..", not a parent
		{"/p", "..", false},
		{"/p/other/f", "../other/f", false},
	} {
		rel, ok := e.underRoot(c.path)
		if ok != c.ok || ok && rel != c.rel {
			t.Errorf("underRoot(%q) = %q, %v; want %q, %v", c.path, rel, ok, c.rel, c.ok)
		}
	}
	if _, ok := (&Editor{}).underRoot("/p/root/f"); ok {
		t.Error("no root: path counted as inside it")
	}
}

func TestGotoFile(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "sub"), 0o755)
	os.WriteFile(filepath.Join(root, "sub/b.txt"), []byte("one\ntwo\nthree\n"), 0o600)
	os.WriteFile(filepath.Join(root, "notes.md"), []byte("see (sub/b.txt:2:3), or nope.txt\n"), 0o600)
	t.Chdir(root)
	e := New(Scratch())
	e.Root = root
	e.Resize(80, 10)
	e.openFile("notes.md")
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
