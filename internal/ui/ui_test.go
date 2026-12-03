package ui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/gdamore/tcell/v3"
	"github.com/synthlike/hiss/internal/core"
	"github.com/synthlike/hiss/internal/lsp"
	"github.com/synthlike/hiss/internal/syntax"
	"github.com/synthlike/hiss/internal/text"
)

// grid is a fake Screen holding one rune per cell.
type grid struct {
	w, h   int
	cells  [][]rune
	styles [][]tcell.Style
}

func newGrid(w, h int) *grid {
	g := &grid{w: w, h: h}
	for range h {
		g.cells = append(g.cells, []rune(strings.Repeat(" ", w)))
		g.styles = append(g.styles, make([]tcell.Style, w))
	}
	return g
}

func (g *grid) Size() (int, int) { return g.w, g.h }

func (g *grid) Put(x, y int, str string, style tcell.Style) (string, int) {
	r, n := utf8.DecodeRuneInString(str)
	if x >= 0 && x < g.w && y >= 0 && y < g.h {
		g.cells[y][x], g.styles[y][x] = r, style
	}
	return str[n:], 1
}

func (g *grid) row(y int) string { return strings.TrimRight(string(g.cells[y]), " ") }

func TestDraw(t *testing.T) {
	ed := core.New(&core.Buffer{Path: "/p/a.go", Name: "a.go", Text: text.New([]byte("a\tb\nxy\n"))})
	ed.Resize(20, 6)
	ed.HandleKey("j")
	ed.HandleKey("l")
	g := newGrid(20, 6)
	Draw(g, ed)

	want := []string{"   1 a   b", "   2 xy", "   3", "~"}
	for y, w := range want {
		if got := g.row(y); got != w {
			t.Errorf("row %d = %q, want %q", y, got, w)
		}
	}
	if !g.styles[1][6].HasReverse() || g.styles[1][5].HasReverse() {
		t.Error("cursor not drawn on 'y'")
	}
	if got := g.row(4); !strings.HasPrefix(got, " NOR  a.go") || !strings.HasSuffix(got, "2:2") {
		t.Errorf("status = %q", got)
	}
}

func TestDrawEnv(t *testing.T) {
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, ".hissrun"), []byte("[env]\nname = dev\n"), 0o600)
	ed := core.New(&core.Buffer{Path: filepath.Join(root, "a.sql"), Name: "a.sql", Text: text.New(nil)})
	ed.Root = root
	ed.Resize(40, 6)
	g := newGrid(40, 6)
	Draw(g, ed)
	if got := g.row(4); !strings.HasSuffix(got, " dev   1:1") {
		t.Errorf("status = %q", got)
	}
	if x := strings.Index(g.row(4), "dev"); g.styles[4][x] != styleEnv {
		t.Error("the env isn't marked")
	}

	os.WriteFile(filepath.Join(root, ".hissrun"), []byte("[env]\nname = prod\nconfirm = true\n"), 0o600)
	ed = core.New(&core.Buffer{Path: filepath.Join(root, "a.sql"), Name: "a.sql", Text: text.New(nil)})
	ed.Root = root
	ed.Resize(40, 6)
	g = newGrid(40, 6)
	Draw(g, ed)
	row := g.row(4)
	if !strings.HasSuffix(row, " prod   1:1") {
		t.Fatalf("status = %q", row)
	}
	if x := strings.Index(row, "prod"); g.styles[4][x] != styleEnvConfirm {
		t.Error("an env that asks first isn't highlighted")
	}
}

func TestDrawDiagnostics(t *testing.T) {
	ed := core.New(&core.Buffer{Path: "/p/a.go", Name: "a.go", Text: text.New([]byte("ok\nvar x = y\n"))})
	ed.Resize(30, 6)
	rng := lsp.Range{Start: lsp.Position{Line: 1, Character: 8}, End: lsp.Position{Line: 1, Character: 9}}
	ed.SetDiagnostics(lsp.Diagnostics{Path: "/p/a.go", Version: -1, UTF8: true, Diags: []lsp.Diagnostic{
		{Range: rng, Severity: lsp.Error, Message: "undefined: y\ndetails"}}})
	g := newGrid(30, 6)
	Draw(g, ed)
	if got := g.row(1); got != "●  2 var x = y" {
		t.Errorf("row 1 = %q, want a mark in the gutter", got)
	}
	if st := g.styles[1][13]; st.GetUnderlineStyle() != tcell.UnderlineStyleCurly {
		t.Error("y isn't underlined")
	}
	if g.styles[1][11].HasUnderline() {
		t.Error("= is underlined")
	}
	if got := g.row(4); !strings.HasSuffix(got, "1 error  1:1") {
		t.Errorf("status = %q", got)
	}
	if got := g.row(5); got != "" {
		t.Errorf("message line = %q away from the diagnostic", got)
	}

	ed.HandleKey("j")
	g = newGrid(30, 6)
	Draw(g, ed)
	if got := g.row(5); got != "undefined: y" {
		t.Errorf("message line = %q, want the first line of the message", got)
	}
}

func TestKeyName(t *testing.T) {
	cases := []struct {
		ev   *tcell.EventKey
		want string
	}{
		{tcell.NewEventKey(tcell.KeyRune, "j", tcell.ModNone), "j"},
		{tcell.NewEventKey(tcell.KeyRune, "x", tcell.ModAlt), "A-x"},
		{tcell.NewEventKey(tcell.KeyRune, "d", tcell.ModCtrl), "C-d"},
		{tcell.NewEventKey(tcell.KeyEsc, "", tcell.ModNone), "esc"},
		{tcell.NewEventKey(tcell.KeyBackspace2, "", tcell.ModNone), "backspace"},
		{tcell.NewEventKey(tcell.KeyLeft, "", tcell.ModNone), "left"},
	}
	for _, c := range cases {
		if got := KeyName(c.ev); got != c.want {
			t.Errorf("KeyName(%s) = %q, want %q", c.ev.Name(), got, c.want)
		}
	}
}

func TestDrawHighlightsGo(t *testing.T) {
	ed := core.New(&core.Buffer{Path: "/p/a.go", Name: "a.go",
		Text: text.New([]byte("x := `raw\nstill raw` // c\nreturn 1\n"))})
	ed.Resize(40, 6)
	ed.HandleKey("j") // keep the cursor off the cells checked below
	ed.HandleKey("j")
	ed.HandleKey("l")
	g := newGrid(40, 6)
	Draw(g, ed)
	cases := []struct {
		x, y int
		want tcell.Style
	}{
		{5, 0, styleText},                     // x
		{10, 0, syntaxStyles[syntax.String]},  // `raw
		{5, 1, syntaxStyles[syntax.String]},   // still raw` (string continues)
		{17, 1, syntaxStyles[syntax.Comment]}, // // c
		{7, 2, syntaxStyles[syntax.Keyword]},  // return (the cursor is on its "e")
		{12, 2, syntaxStyles[syntax.Number]},  // 1
	}
	for _, c := range cases {
		if got := g.styles[c.y][c.x]; got != c.want {
			t.Errorf("(%d,%d) %q: style %v, want %v", c.x, c.y, g.cells[c.y][c.x], got, c.want)
		}
	}
}

func TestAgentStatus(t *testing.T) {
	ed := core.New(&core.Buffer{Path: "/p/a.go", Name: "a.go", Text: text.New([]byte("x\n"))})
	ed.Resize(60, 4)
	if got := agentStatus(ed); got != "" {
		t.Errorf("before any call: %q", got)
	}
	ed.CallFrom("s1")
	if got := agentStatus(ed); got != "○ claude-code" {
		t.Errorf("paired: %q", got)
	}
	ed.MarkAwaiting()
	g := newGrid(60, 4)
	Draw(g, ed)
	if got := g.row(2); !strings.HasSuffix(got, "◆ claude-code · review  1:1") {
		t.Errorf("status = %q", got)
	}
}

func TestFitStatus(t *testing.T) {
	right := []segment{
		{text: "12:5 "},
		{text: "1 error", short: "1E 0W", rank: 3},
		{text: "3 pending, set 1/3 reviewed", short: "3 pending, set 1/3", rank: 5},
		{text: " dev ", rank: 2},
		{text: "◆ claude-code · review", short: "◆ review", rank: 6},
	}
	texts := func(segs []segment) []string {
		var out []string
		for _, sg := range segs {
			out = append(out, sg.text)
		}
		return out
	}
	left, got := fitStatus(" NOR  ", "internal/core/navigate.go", " [+]", right, 120)
	if left != " NOR  internal/core/navigate.go [+]" || !slices.Equal(texts(got), texts(right)) {
		t.Errorf("wide: %q %q", left, texts(got))
	}
	_, got = fitStatus(" NOR  ", "internal/core/navigate.go", "", right, 90)
	if want := []string{"12:5 ", "1 error", "3 pending, set 1/3", " dev ", "◆ review"}; !slices.Equal(texts(got), want) {
		t.Errorf("90 columns: %q, want %q", texts(got), want)
	}
	left, got = fitStatus(" NOR  ", "internal/core/navigate.go", "", right, 40)
	if left != " NOR  …navigate.go" || !slices.Equal(texts(got), []string{"◆ review"}) {
		t.Errorf("40 columns: %q %q", left, texts(got))
	}
	for w := 24; w <= 120; w++ {
		left, got := fitStatus(" NOR  ", "internal/core/navigate.go", " [+]", right, w)
		need := utf8.RuneCountInString(left)
		for _, sg := range got {
			need += 2 + utf8.RuneCountInString(sg.text)
		}
		if need > w {
			t.Errorf("%d columns: %q and %q need %d", w, left, texts(got), need)
		}
	}
}

func TestSplash(t *testing.T) {
	ed := core.New(core.Scratch())
	ed.Splash = "Trust, but diff.\n— a reviewer"
	ed.Resize(40, 10)
	g := newGrid(40, 10)
	Draw(g, ed)
	var all string
	for y := range 8 {
		all += g.row(y) + "\n"
	}
	if !strings.Contains(all, "hiss") || !strings.Contains(all, "Trust, but diff.") {
		t.Errorf("no splash:\n%s", all)
	}
	ed.HandleKey("i")
	ed.HandleKey("x")
	g = newGrid(40, 10)
	Draw(g, ed)
	if strings.Contains(g.row(4), "Trust") {
		t.Error("splash should disappear once the buffer has text")
	}
	if !strings.Contains(g.row(8), "[scratch]") {
		t.Errorf("status = %q", g.row(8))
	}
}

func TestDrawWrapped(t *testing.T) {
	dir := t.TempDir()
	b, err := core.Open(dir + "/f.txt")
	if err != nil {
		t.Fatal(err)
	}
	b.Text = text.New([]byte("hello world again\nx\n"))
	ed := core.New(b)
	ed.Root = dir
	ed.Resize(15, 12) // 10 columns of text after the gutter
	g := newGrid(15, 12)
	Draw(g, ed)
	want := []string{"   1 hello", "     world", "     again", "   2 x", "   3"}
	for y, w := range want {
		if got := g.row(y); got != w {
			t.Errorf("row %d = %q, want %q", y, got, w)
		}
	}
}

func TestSpinner(t *testing.T) {
	ed := core.New(&core.Buffer{Path: "/p/a.go", Name: "a.go", Text: text.New([]byte("x\n"))})
	if tickFor(ed) != time.Second {
		t.Errorf("idle tick %s", tickFor(ed))
	}
	a := time.Unix(0, 0)
	if spinner(a) == spinner(a.Add(spinnerTick)) || spinner(a) != spinner(a.Add(time.Duration(len(spinnerFrames))*spinnerTick)) {
		t.Error("the spinner doesn't turn once per tick")
	}
}

func TestDrawControlCharacters(t *testing.T) {
	ed := core.New(&core.Buffer{Path: "/p/a.txt", Name: "a.txt", Text: text.New([]byte("x\ry\x1b[2Jz\n"))})
	ed.Resize(20, 8)
	ed.Msg = "one\n\ntwo"
	g := newGrid(20, 8)
	Draw(g, ed)
	for y := range g.h {
		for x, r := range g.cells[y] {
			if r < ' ' || r == 0x7f {
				t.Fatalf("cell %d,%d holds %q; row %q", x, y, r, g.row(y))
			}
		}
	}
	if got := g.row(0); got != "   1 x y [2Jz" {
		t.Errorf("text row = %q", got)
	}
}

func TestDrawWrappedMessage(t *testing.T) {
	ed := core.New(&core.Buffer{Path: "/p/a.go", Name: "a.go", Text: text.New([]byte("a\nb\nc\n"))})
	ed.Resize(20, 8)
	ed.Msg = "sending failed: Can not approve your own pull request"
	g := newGrid(20, 8)
	Draw(g, ed)
	want := []string{"sending failed: Can", "not approve your", "own pull request"}
	for i, w := range want {
		if got := g.row(5 + i); got != w {
			t.Errorf("message row %d = %q, want %q", i, got, w)
		}
	}
	if got := g.row(4); !strings.HasPrefix(got, " NOR  a.go") {
		t.Errorf("status = %q, want it above the message", got)
	}
}
