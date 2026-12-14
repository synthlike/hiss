package ui

import (
	"os"
	"os/exec"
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
	for _, k := range []string{"space", "m", "j", "j", "j"} {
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
	wide := newGrid(96, 12)
	Draw(wide, e)
	if !strings.Contains(wide.row(4), "└── Call 2 reverts") || !strings.Contains(wide.row(7), "Rollback batch") {
		t.Fatalf("split map: %q, %q", wide.row(4), wide.row(7))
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
	e.HandleKey("m")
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
	for _, k := range []string{"s", "enter", "space", "m"} {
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

func TestTrailSplitPreview(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "main.go"), filepath.Join(dir, "worker.go")
	if err := os.WriteFile(a, []byte("package main\n"), 0600); err != nil {
		t.Fatal(err)
	}
	code := "package worker\n\nfunc work() {\n    run()\n}\n\n// after\n// more\n"
	if err := os.WriteFile(b, []byte(code), 0600); err != nil {
		t.Fatal(err)
	}
	buf, err := core.Open(a)
	if err != nil {
		t.Fatal(err)
	}
	e := core.New(buf)
	e.Root = dir
	e.Resize(100, 8)
	if err := e.ShowTrail("agent", "flow", []core.StepInput{
		{Path: a, Title: "Main"}, {Path: b, Line: 3, End: 4, Title: "Work"},
	}); err != nil {
		t.Fatal(err)
	}
	sel := e.Sel
	press := func(keys ...string) {
		for _, key := range keys {
			e.HandleKey(key)
		}
	}
	g := newGrid(100, 8)
	press("space", "m")
	Draw(g, e)
	if !strings.Contains(g.row(1), "package main") {
		t.Fatal(g.row(1))
	}
	checkRange := func(first, last int) {
		t.Helper()
		for y := 1; y <= 6; y++ {
			for _, x := range []int{41, 44, 99} {
				if got := g.styles[y][x].GetBackground() == previewBackground; got != (y >= first && y <= last) {
					t.Fatalf("unexpected highlight at %d,%d", x, y)
				}
			}
		}
	}
	checkRange(1, 1)
	press("j")
	Draw(g, e)
	checkRange(2, 3)
	if g.styles[2][44].GetForeground() == styleText.GetForeground() {
		t.Fatal("highlight lost keyword colour")
	}
	if !strings.Contains(g.row(0), "worker.go:3-4") || !strings.Contains(g.row(2), "▸3 func work") || !strings.Contains(g.row(3), "│4     run()") {
		t.Fatalf("%q %q %q", g.row(0), g.row(2), g.row(3))
	}
	press("tab", "j")
	Draw(g, e)
	checkRange(1, 2)
	if !strings.Contains(g.row(1), "func work") || e.Picker.Selected != 1 {
		t.Fatal("preview scroll moved the map")
	}
	press("tab", "p")
	Draw(g, e)
	if strings.Contains(g.row(1), "func work") || e.Picker.Split(100, 8) {
		t.Fatal("preview still visible")
	}
	press("p", "tab")
	e.Resize(80, 8)
	Draw(newGrid(80, 8), e)
	press("k")
	if e.Picker.Selected != 0 || e.Picker.PreviewFocus {
		t.Fatal("narrow window kept preview focus")
	}
	e.Resize(100, 8)
	press("j")
	if err := os.WriteFile(b, []byte(code+"// changed\n"), 0600); err != nil {
		t.Fatal(err)
	}
	e.RefreshVisible()
	if e.Picker.MapStep().Buf.Text.LineCount() != 10 {
		t.Fatal("preview did not refresh")
	}
	press("esc")
	if e.Buf != buf || e.Sel != sel {
		t.Fatal("preview moved the editor")
	}
	press("space", "m", "enter")
	if line, _ := e.Cursor(); e.Buf.Path != b || line != 2 {
		t.Fatal("enter did not open selected range")
	}
}

func TestPreviewNote(t *testing.T) {
	path := filepath.Join(t.TempDir(), "flow.go")
	if err := os.WriteFile(path, []byte("start\nwork\nfinish\n"), 0600); err != nil {
		t.Fatal(err)
	}
	b, err := core.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	e := core.New(b)
	e.Resize(100, 8)
	if err := e.ShowTrail("agent", "flow", []core.StepInput{
		{Path: path, Title: "Start", Note: "Entry point"},
		{Path: path, Title: "Work", Line: 2, End: 3, Note: strings.Repeat("x", 57) + "wrap\nLast note line"},
	}); err != nil {
		t.Fatal(err)
	}
	g := newGrid(100, 8)
	press := func(keys ...string) {
		for _, key := range keys {
			e.HandleKey(key)
		}
		Draw(g, e)
	}
	press("space", "m")
	if !strings.Contains(g.row(1), "Entry point") || !strings.Contains(g.row(2), "▸1 start") {
		t.Fatal("missing single-line note")
	}
	press("j")
	if !strings.Contains(g.row(3), "wrap") || !strings.Contains(g.row(4), "Last note line") || !strings.Contains(g.row(5), "▸2 work") || !strings.Contains(g.row(6), "│3 finish") {
		t.Fatal("wrapped note or range misplaced")
	}
	press("n", "esc", "space", "m")
	if !strings.Contains(g.row(2), "▸2 work") || !strings.Contains(g.row(3), "│3 finish") {
		t.Fatal("note visibility lost")
	}
	e.Resize(100, 5)
	g = newGrid(100, 5)
	press("tab", "n")
	if !strings.Contains(g.row(1), "Last note line") || !strings.Contains(g.row(2), "▸2 work") {
		t.Fatal("long note obscures range")
	}
	press("k", "k")
	if !strings.Contains(g.row(1), strings.Repeat("x", 57)) || !strings.Contains(g.row(2), "wrap") {
		t.Fatal("cannot read beginning of note")
	}
}

func TestMixedMapPreview(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "price.go")
	write := func(src string) {
		if err := os.WriteFile(path, []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("package price\nvar price = 3\n")
	for _, args := range [][]string{{"init", "-q"}, {"add", "price.go"}, {"commit", "-qm", "first"}} {
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	write("package price\nvar price = 4\n")
	e := core.New(core.Scratch())
	e.Root = dir
	e.Resize(108, 15)
	_, _, err := e.ShowReview("agent", "price", "", nil, []core.StepInput{
		{Path: path, Context: true, Line: 1, Title: "Package", Group: "Price"},
		{Path: path, Line: 2, Title: "Raise price", Group: "Price", Note: "Check the price."},
	})
	if err != nil {
		t.Fatal(err)
	}
	g := newGrid(108, 15)
	draw := func(keys ...string) string {
		for _, k := range keys {
			e.HandleKey(k)
		}
		Draw(g, e)
		var rows []string
		for i := range g.h {
			rows = append(rows, g.row(i))
		}
		return strings.Join(rows, "\n")
	}
	check := func(screen string, want ...string) {
		t.Helper()
		for _, w := range want {
			if !strings.Contains(screen, w) {
				t.Fatalf("missing %q in\n%s", w, screen)
			}
		}
	}
	check(draw("space", "m"), "package price", "0/1 reviewed")
	check(draw("j"), "- var price = 3", "+ var price = 4", "Check the price.")
	check(draw("#", "w", "h", "y", "enter", "tab"), "pending", "why", "j/k scroll")
	check(draw("tab", "-"), "reject and restore")
	check(draw("esc", "h"), "▸ Price")
	e.Resize(72, 16)
	g = newGrid(72, 16)
	check(draw("l", "j"), "+ var price = 4", "- var price = 3")
	check(draw("+"), "1/1 reviewed", "✓ Raise price", "finished")
}

func TestMapWrapsLabels(t *testing.T) {
	path := filepath.Join(t.TempDir(), "wrap.go")
	if err := os.WriteFile(path, []byte("a\nb\n"), 0600); err != nil {
		t.Fatal(err)
	}
	b, err := core.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	e := core.New(b)
	e.Resize(30, 14)
	if err := e.ShowTrail("agent", "wrap", []core.StepInput{
		{Path: path, ID: "a", Title: "Start"},
		{Path: path, Parent: "a", Title: "Load the settings from the config file", Subtitle: "reads every layer before merging them", Line: 2},
	}); err != nil {
		t.Fatal(err)
	}
	e.HandleKey("space")
	e.HandleKey("m")
	g := newGrid(30, 14)
	Draw(g, e)
	var rows []string
	for y := 0; y < 14; y++ {
		rows = append(rows, g.row(y))
	}
	all := strings.Join(rows, "\n")
	for _, want := range []string{"config file", "merging them"} {
		if !strings.Contains(all, want) {
			t.Fatalf("label cut off, missing %q:\n%s", want, all)
		}
	}
}

func TestMapResize(t *testing.T) {
	path := filepath.Join(t.TempDir(), "size.go")
	if err := os.WriteFile(path, []byte("a\nb\n"), 0600); err != nil {
		t.Fatal(err)
	}
	b, err := core.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	e := core.New(b)
	e.Resize(120, 12)
	if err := e.ShowTrail("agent", "size", []core.StepInput{{Path: path, Title: "Start"}}); err != nil {
		t.Fatal(err)
	}
	e.HandleKey("space")
	e.HandleKey("m")
	p := e.Picker
	base := p.MapWidth(120)
	e.HandleKey(">")
	if got := p.MapWidth(120); got != base+4 {
		t.Fatalf("widen: %d, want %d", got, base+4)
	}
	for range 50 {
		e.HandleKey(">")
	}
	if got := p.MapWidth(120); got != 120-32 {
		t.Fatalf("max width: %d", got)
	}
	e.HandleKey("<")
	if got := p.MapWidth(120); got != 120-32-4 {
		t.Fatalf("extra presses were banked: %d", got)
	}
	for range 50 {
		e.HandleKey("<")
	}
	if got := p.MapWidth(120); got != 16 {
		t.Fatalf("min width: %d", got)
	}
	g := newGrid(120, 12)
	Draw(g, e)
	if !strings.Contains(g.row(1), "│") {
		t.Fatalf("no divider: %q", g.row(1))
	}
}

func TestFitHints(t *testing.T) {
	for _, c := range []struct {
		hints, title string
		w            int
		want         string
	}{
		{"j/k move · h/l fold · enter open", "", 40, "j/k move · h/l fold · enter open"},
		{"j/k move · h/l fold · enter open", "", 20, "j/k move · h/l fold"},
		{"j/k move · h/l fold · enter open", "Tempo", 28, "j/k move · h/l fold  Tempo"},
		{"j/k move · h/l fold", "Tempo", 5, "j/k move  Tempo"},
	} {
		if got := fitHints(c.hints, c.title, c.w); got != c.want {
			t.Errorf("fitHints(%q, %q, %d) = %q, want %q", c.hints, c.title, c.w, got, c.want)
		}
	}
}
