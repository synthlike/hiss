package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/synthlike/hiss/internal/core"
)

func TestDrawTrail(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(path, []byte("one\ntwo\nthree\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	b, err := core.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ed := core.New(b)
	ed.Root = dir
	ed.Resize(40, 8)
	if err := ed.ShowTrail("claude", "tour", []core.StepInput{{Path: path, Line: 2, Note: "the middle"}}); err != nil {
		t.Fatal(err)
	}
	if err := ed.ReplyStep("claude", 1, "it's two"); err != nil {
		t.Fatal(err)
	}
	ed.Toast = core.Toast{}
	g := newGrid(40, 8)
	Draw(g, ed)
	for y, want := range []string{"   1 one", "   2 two", "▸    1. the middle", "┆    claude: it's two", "   3 three"} {
		if got := g.row(y); got != want {
			t.Errorf("row %d = %q, want %q", y, got, want)
		}
	}

	if err := ed.ShowTrail("claude", "tour", []core.StepInput{{Path: path, Line: 2, End: 3, Note: "the end"}}); err != nil {
		t.Fatal(err)
	}
	ed.Toast = core.Toast{}
	g = newGrid(40, 8)
	Draw(g, ed)
	for y, want := range []string{"   1 one", "▸    1. the end", "│  2 two", "│  3 three"} {
		if got := g.row(y); got != want {
			t.Errorf("range: row %d = %q, want %q", y, got, want)
		}
	}

	for k := range strings.FieldsSeq(": t c enter") {
		ed.HandleKey(k)
	}
	g = newGrid(40, 8)
	Draw(g, ed)
	if strings.Contains(g.row(2), "middle") {
		t.Error("trail still drawn after :tc")
	}
}

func TestDrawTrailMap(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tx.go")
	if err := os.WriteFile(path, []byte("a\nb\n"), 0600); err != nil {
		t.Fatal(err)
	}
	b, err := core.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	e := core.New(b)
	e.Root = filepath.Dir(path)
	e.Resize(60, 12)
	if err := e.ShowTrail("agent", "Tempo", []core.StepInput{
		{Path: path, ID: "batch", Title: "Batch checkpoint"},
		{Path: path, Parent: "batch", Title: "Call 1 succeeds"},
		{Path: path, Parent: "batch", ID: "fail", Title: "Call 2 reverts"},
		{Path: path, Parent: "fail", Line: 2, Title: "Rollback batch"},
	}); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"space", "t", "j", "j", "j"} {
		e.HandleKey(k)
	}
	g := newGrid(60, 12)
	Draw(g, e)
	for y, want := range map[int]string{1: "Batch checkpoint", 2: "│", 3: "├── Call 1 succeeds", 4: "└── Call 2 reverts", 5: "│", 6: "▼", 7: "Rollback batch", 11: "4/4  tx.go:2"} {
		if !strings.Contains(g.row(y), want) {
			t.Errorf("row %d: %q, want %q", y, g.row(y), want)
		}
	}
	for y, row := range g.styles {
		if y == 7 { // selected node
			continue
		}
		for x, st := range row {
			if st.GetBackground() != styleText.GetBackground() {
				t.Fatalf("unexpected map background at (%d,%d)", x, y)
			}
		}
	}
	g = newGrid(35, 5)
	Draw(g, e)
	if !strings.Contains(g.row(3), "Rollback batch") {
		t.Errorf("scrolled selection: %q", g.row(3))
	}
}

func TestMapSubtitles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "flow.go")
	if err := os.WriteFile(path, []byte("a\nb\n"), 0600); err != nil {
		t.Fatal(err)
	}
	b, err := core.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	e := core.New(b)
	e.Resize(50, 8)
	if err := e.ShowTrail("agent", "flow", []core.StepInput{
		{Path: path, ID: "a", Title: "Run", Subtitle: "Event\nloop"},
		{Path: path, Parent: "a", Title: "Draw", Subtitle: "Render frame", Line: 2},
	}); err != nil {
		t.Fatal(err)
	}
	e.HandleKey("space")
	e.HandleKey("t")
	g := newGrid(50, 8)
	Draw(g, e)
	if !strings.Contains(g.row(2), "Event loop") || g.styles[2][13] != styleDim || !strings.Contains(g.row(3), "│") || !strings.Contains(g.row(4), "▼") {
		t.Fatal("subtitle overlaps connector or has wrong style")
	}
	e.HandleKey("j")
	g = newGrid(50, 5)
	Draw(g, e)
	if !strings.Contains(g.row(2), "Draw") || !strings.Contains(g.row(3), "Render frame") {
		t.Fatal("selected subtitle scrolled out of view")
	}
	for _, k := range []string{"s", "enter", "space", "t"} {
		e.HandleKey(k)
	}
	g = newGrid(50, 8)
	Draw(g, e)
	if e.Picker.Selected != 1 || !strings.Contains(g.row(4), "Draw") || !strings.Contains(g.row(2), "│") {
		t.Fatal("compact view or selection lost")
	}
	e.HandleKey("s")
	Draw(g, e)
	if !strings.Contains(g.row(6), "Render frame") {
		t.Fatal("subtitle not restored")
	}
}
