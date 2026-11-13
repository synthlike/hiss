package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/synthlike/hiss/internal/core"
	"github.com/synthlike/hiss/internal/text"
)

func TestDrawFileHints(t *testing.T) {
	root := t.TempDir()
	for _, f := range []string{"main.go", "docs/guide.md", "docs/env.md"} {
		os.MkdirAll(filepath.Join(root, filepath.Dir(f)), 0o755)
		os.WriteFile(filepath.Join(root, f), nil, 0o600)
	}
	t.Chdir(root)
	ed := core.New(&core.Buffer{Text: text.New(nil, text.Origin{})})
	ed.Root = root
	ed.Resize(60, 14)
	for _, k := range []string{":", "e", "space", "m", "d", "tab"} {
		ed.HandleKey(k)
	}
	g := newGrid(60, 14)
	Draw(g, ed)
	var rows []string
	for y := range 14 {
		rows = append(rows, g.row(y))
	}
	at := func(s string) int {
		for y, r := range rows {
			if strings.Contains(r, s) {
				return y
			}
		}
		t.Fatalf("%q not drawn", s)
		return 0
	}
	at("e / edit <path>")
	first, second := at("docs/env.md"), at("docs/guide.md")
	if g.styles[first][1].GetBackground() != styleSel.GetBackground() ||
		g.styles[second][1].GetBackground() == styleSel.GetBackground() {
		t.Error("the completion on the line isn't the one highlighted")
	}
}
