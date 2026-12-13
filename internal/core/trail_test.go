package core

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestTrail(t *testing.T) {
	e := newEditor(t, "a\nb\nc\n")
	e.Root = filepath.Dir(e.Buf.Path)
	f := e.Buf
	other := filepath.Join(e.Root, "g.txt")
	if err := os.WriteFile(other, []byte("g\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	e.CallFrom("s1")
	if err := e.ShowTrail("claude", "tour", []StepInput{
		{Path: f.Path, Line: 2, Note: "b matters"},
		{Path: other, Line: 1, Note: "then\n\ng"},
	}); err != nil {
		t.Fatal(err)
	}
	if rows := e.TrailRows(); len(rows[1]) != 1 || rows[1][0].Text != "1. b matters" || !rows[1][0].Note {
		t.Fatalf("rows = %+v", rows)
	}

	if l, _ := e.Cursor(); e.Buf != f || l != 1 || !strings.HasPrefix(e.Msg, "step 1/2") {
		t.Errorf("show_trail: %s line %d msg %q, want step 1", e.Buf.Name, l, e.Msg)
	}

	e.setHead(0)
	keys(e, "i z enter esc") // a new first line: step 1 must follow its text
	if l := e.trail.Steps[0].Line(); l != 2 {
		t.Fatalf("step 1 on line %d after an edit above, want 2", l)
	}

	keys(e, "] s")
	if e.Msg != "step 2/2: then g" {
		t.Errorf("a note's paragraphs should join on the message line: %q", e.Msg)
	}
	if e.Buf.Path != other {
		t.Errorf("second ]s went to %s", e.Buf.Name)
	}
	keys(e, "] s [ s") // wraps to step 1, then back to step 2
	if e.Buf.Path != other {
		t.Errorf("[s went to %s", e.Buf.Name)
	}

	keys(e, "[ s")
	e.execute("comment why b?")
	ds := sessionComments(e, "s1")
	if len(ds) != 1 || ds[0].Step == nil || ds[0].Step.N != 1 || len(sessionComments(e, "s1")) != 0 {
		t.Errorf("deliveries = %+v", ds)
	}
	if err := e.ReplyStep("claude", 1, "because"); err != nil {
		t.Fatal(err)
	}
	if rows := e.TrailRows()[2]; len(rows) != 3 || rows[2].Text != "claude: because" {
		t.Errorf("rows = %+v", rows)
	}

	e.execute("trail-clear")
	jumps := 0 // anchors the jump list keeps in f
	for _, p := range e.jumps.list {
		if p.buf == f {
			jumps++
		}
	}
	if e.trail != nil || len(f.anchors) != jumps {
		t.Errorf("clear: trail=%v anchors=%d, %d of them jumps", e.trail, len(f.anchors), jumps)
	}
	e.execute("comment anyone?")
	if e.trail == nil || !e.trail.Steps[0].Question {
		t.Errorf("msg = %q", e.Msg)
	}
}

func TestTrailNoteWraps(t *testing.T) {
	e := newEditor(t, "a\n")
	e.Width = 30 // 25 columns of text after the gutter
	if err := e.ShowTrail("claude", "tour", []StepInput{
		{Path: e.Buf.Path, Line: 1, Note: "the parser skips blank lines before reading the header"},
	}); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range e.TrailRows()[0] {
		got = append(got, r.Text)
	}
	want := []string{"1. the parser skips blank", "   lines before reading", "   the header"}
	if !slices.Equal(got, want) {
		t.Errorf("rows = %q, want %q", got, want)
	}
}

func TestTrailRange(t *testing.T) {
	e := newEditor(t, "a\nb\nc\nd\n")
	e.Root = filepath.Dir(e.Buf.Path)
	if err := e.ShowTrail("claude", "tour", []StepInput{
		{Path: e.Buf.Path, Line: 2, End: 3, Note: "b and c"},
		{Path: e.Buf.Path, Line: 4, End: 9, Note: "past the end"},
	}); err != nil {
		t.Fatal(err)
	}
	s := e.trail.Steps[0]
	if s.Line() != 1 || s.Last() != 2 {
		t.Fatalf("step 1 covers %d-%d, want 1-2", s.Line(), s.Last())
	}
	if s2 := e.trail.Steps[1]; s2.ranged() || s2.Last() != 3 {
		t.Errorf("a range past the end should clamp to one line: %d-%d", s2.Line(), s2.Last())
	}
	if above := e.TrailAbove(); len(above[1]) != 1 || above[1][0].Text != "1. b and c" {
		t.Errorf("a range's note goes above its first line: %+v", above)
	}
	if lines := e.TrailLines(); !lines[1] || !lines[2] || lines[0] || lines[3] {
		t.Errorf("gutter lines = %v", lines)
	}

	e.setHead(e.Buf.Text.LineStart(2))
	keys(e, "O x esc") // a line above the range's last: it grows
	if s.Last() != 3 {
		t.Errorf("range ends on line %d after an insert inside it, want 3", s.Last())
	}
	keys(e, "j o y esc") // a line below it: it doesn't
	if s.Last() != 3 {
		t.Errorf("range ends on line %d after an insert below it, want 3", s.Last())
	}
	keys(e, "k k")
	e.execute("comment why?")
	if len(s.Thread) != 1 {
		t.Fatalf("comment from inside the range didn't reach step 1: %q", e.Msg)
	}
	if rows := e.TrailRows()[3]; len(rows) != 1 || rows[0].Text != "you · pending: why?" {
		t.Errorf("thread goes under the range's last line: %+v", e.TrailRows())
	}

	keys(e, "space t")
	if p := e.Picker; p == nil || p.Items[0].Label != "1. f.txt:2-4" || p.Items[1].Label != "2. f.txt:6" {
		t.Errorf("picker = %+v", p)
	}
	keys(e, "esc")
	e.execute("trail-clear")
	keys(e, "y")
	if n := len(e.Buf.anchors); n > len(e.jumps.list) {
		t.Errorf("%d anchors left after clearing", n)
	}
}

func TestSessionlessCallerCannotHijackTrailNews(t *testing.T) {
	e := projectEditor(t, "a\nb\n")
	turn(e, "s1")
	if err := e.ShowTrail("claude", "walk", []StepInput{{Path: e.Buf.Path, Line: 1, Note: "hi"}}); err != nil {
		t.Fatal(err)
	}
	e.comment("question")
	turn(e, "")
	if n := e.TakeNews(); len(n.Comments) != 0 || n.Showing != "" {
		t.Errorf("sessionless caller took s1's news: %+v", n)
	}
	if ds := sessionComments(e, "s1"); len(ds) != 1 || ds[0].Text != "question" {
		t.Errorf("s1 comments = %+v", ds)
	}
}

func TestTrailMap(t *testing.T) {
	e := newEditor(t, "a\nb\nc\n")
	e.Root = filepath.Dir(e.Buf.Path)
	f := e.Buf.Path
	other := filepath.Join(filepath.Dir(f), "rollback.go")
	if err := os.WriteFile(other, []byte("a\nb\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := e.ShowTrail("agent", "batch", []StepInput{
		{Path: f, ID: "batch", Title: "Batch"},
		{Path: f, Parent: "batch", ID: "fail", Line: 2, Title: "Revert"},
		{Path: f, Parent: "batch", Line: 3, Title: "Success"},
		{Path: other, Parent: "fail", Line: 2, Title: "Rollback"},
	}); err != nil {
		t.Fatal(err)
	}
	keys(e, "space m j h esc space m")
	if p := e.Picker; len(p.Map) != 3 || !p.Map[1].Folded || p.Selected != 1 {
		t.Fatalf("fold: %+v", p)
	}
	keys(e, "l j m")
	if e.Picker.Map == nil {
		t.Fatal("m left map")
	}
	keys(e, "esc space t")
	if e.Picker.Map != nil || e.Picker.Selected != 3 {
		t.Fatal("lost reading order")
	}
	keys(e, "esc space m enter")
	if e.Buf.Path != other {
		t.Fatal("wrong file")
	}
	e.setHead(0)
	keys(e, "i z enter esc space m")
	if p := e.Picker; p.Selected != 2 || p.Map[2].Location != "rollback.go:3" {
		t.Fatalf("anchor: %+v", p.Map)
	}
	keys(e, "k h enter ] s ] s space m")
	if p := e.Picker; len(p.Map) != 4 || p.Map[p.Selected].Step != 3 {
		t.Fatal("hidden step not revealed")
	}
}

func TestFlatMap(t *testing.T) {
	e := newEditor(t, "one\ntwo")
	e.Root = filepath.Dir(e.Buf.Path)
	if err := e.ShowTrail("a", "t", []StepInput{{Path: e.Buf.Path, Note: "first"}, {Path: e.Buf.Path, Line: 2}}); err != nil {
		t.Fatal(err)
	}
	keys(e, "space t m")
	if e.Picker.Query != "m" || e.Picker.Map != nil {
		t.Fatal("m should filter list")
	}
	keys(e, "backspace down esc space m")
	if p := e.Picker; p.Selected != 1 || p.Map[0].Label != "first" || p.Map[1].Label != "f.txt:2" {
		t.Fatalf("%+v", p)
	}
	keys(e, "enter")
	if line, _ := e.Cursor(); line != 1 {
		t.Fatal("wrong selection")
	}
}

func TestInvalidMap(t *testing.T) {
	for _, steps := range [][]StepInput{
		{{ID: "a"}, {ID: "a"}}, {{Parent: "missing"}}, {{ID: "a", Parent: "b"}, {ID: "b", Parent: "a"}},
	} {
		var v trailView
		if v.build(steps) == nil {
			t.Fatalf("accepted %+v", steps)
		}
	}
}
