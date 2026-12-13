package core

import (
	"strings"
	"testing"
)

func TestTakeNews(t *testing.T) {
	e := newEditor(t, "a\nb\n")
	e.CallFrom("s1")
	if n := e.TakeNews(); n.Showing != "" || len(n.Comments) != 0 {
		t.Fatalf("no trail: %+v", n)
	}
	if err := e.ShowTrail("claude", "tour", []StepInput{{Path: e.Buf.Path, Line: 2, Note: "b"}}); err != nil {
		t.Fatal(err)
	}
	e.execute("comment why b?")
	e.CallFrom("s2")
	if n := e.TakeNews(); n.Showing != "" || len(n.Comments) != 0 {
		t.Errorf("another session took s1's news: %+v", n)
	}
	e.CallFrom("s1")
	n := e.TakeNews()
	if n.Showing != "trail" || len(n.Comments) != 1 || n.Comments[0].Text != "why b?" || n.Comments[0].Step.N != 1 {
		t.Fatalf("news = %+v", n)
	}
	if n := e.TakeNews(); len(n.Comments) != 0 {
		t.Error("a comment delivered twice")
	}
	e.execute("trail-clear")
	if n := e.TakeNews(); n.Showing != "" {
		t.Errorf("after :tc: %+v", n)
	}
}

func TestThreadLinesWrap(t *testing.T) {
	ls := threadLines([]Comment{{Author: "you", delivered: true, Text: "one two three four five six seven"}}, 20)
	got := make([]string, len(ls))
	for i, l := range ls {
		got[i] = l.Text
		if len(l.Text) > 20 {
			t.Errorf("line %q longer than 20", l.Text)
		}
	}
	want := "you: one two three|     four five six|     seven" // continuation lines align under "one"
	if strings.Join(got, "|") != want {
		t.Errorf("got %q", strings.Join(got, "|"))
	}
}

func TestLabeledLinesKeepLineBreaks(t *testing.T) {
	got := labeledLines("draft:", "Try this:\n\n```suggestion\n\tx := 2\n```\na long line that has to wrap here", 30)
	want := []string{
		"draft: Try this:",
		"       ```suggestion",
		"       x := 2",
		"       ```",
		"       a long line that has to",
		"       wrap here",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if got := labeledLines("x:", "", 30); len(got) != 1 || got[0] != "x:" {
		t.Errorf("empty text: %q", got)
	}
}
