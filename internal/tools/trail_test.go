package tools

import (
	"strings"
	"testing"

	"github.com/synthlike/hiss/internal/core"
)

func TestShowTrailAndStepComments(t *testing.T) {
	cs, reqs := setup(t, "package main\n\nfunc main() {}\n")
	res := call(t, cs, "show_trail", map[string]any{"title": "entry point", "steps": []map[string]any{
		{"path": "main.go", "line": 3, "note": "main"},
		{"path": "main.go", "note": "the package"},
	}})
	if res.IsError || !strings.Contains(text(res), "trail of 2 steps") {
		t.Fatalf("show_trail: %s", text(res))
	}
	onEditor(reqs, func(ed *core.Editor) {
		ed.Resize(80, 24) // threads wrap to the screen width
		for _, k := range []string{"space", "t"} {
			ed.HandleKey(k)
		}
		p := ed.Picker
		if p == nil || p.Title != "test-agent: entry point" || len(p.Items) != 2 ||
			p.Items[0].Label != "1. main.go:3" || p.Items[0].Detail != "main" || p.Items[1].Label != "2. main.go:1" {
			t.Fatalf("picker = %+v", p)
		}
		ed.HandleKey("enter")
		if l, _ := ed.Cursor(); l != 2 {
			t.Errorf("jumped to line %d, want 2", l)
		}
		ed.HandleKey(":")
		ed.Cmd = "comment why here?"
		ed.HandleKey("enter")
	})

	res = call(t, cs, "await_review", map[string]any{"timeout_seconds": 1})
	if got := text(res); !strings.Contains(got, "step 1 of your trail") || !strings.Contains(got, "> why here?") {
		t.Errorf("await_review = %q", got)
	}
	if res = call(t, cs, "reply", map[string]any{"step": 1, "text": "it starts here"}); res.IsError {
		t.Errorf("reply: %s", text(res))
	}
	if res = call(t, cs, "reply", map[string]any{"step": 9, "text": "x"}); !res.IsError {
		t.Error("reply to a missing step should fail")
	}
	onEditor(reqs, func(ed *core.Editor) {
		rows := ed.TrailRows()[2]
		if len(rows) != 3 || rows[0].Text != "1. main" || rows[2].Text != "test-agent: it starts here" {
			t.Errorf("rows under line 3 = %+v", rows)
		}
	})

	res = call(t, cs, "show_trail", map[string]any{"title": "x", "steps": []map[string]any{{"path": "nope.go"}}})
	if !res.IsError || !strings.Contains(text(res), "nope.go") {
		t.Errorf("missing path: IsError=%v %s", res.IsError, text(res))
	}

	res = call(t, cs, "show_trail", map[string]any{"title": "block", "steps": []map[string]any{
		{"path": "main.go", "line": 1, "end_line": 3, "note": "the file"},
	}})
	if res.IsError {
		t.Fatalf("show_trail with a range: %s", text(res))
	}
	onEditor(reqs, func(ed *core.Editor) {
		if s := ed.Trail().Steps[0]; s.Line() != 0 || s.Last() != 2 {
			t.Errorf("range = %d-%d, want 0-2", s.Line(), s.Last())
		}
	})
	res = call(t, cs, "show_trail", map[string]any{"title": "x", "steps": []map[string]any{
		{"path": "main.go", "line": 3, "end_line": 2},
	}})
	if !res.IsError || !strings.Contains(text(res), "end_line 2 is before line 3") {
		t.Errorf("backwards range: IsError=%v %s", res.IsError, text(res))
	}
}

func TestQuestionWithoutTrail(t *testing.T) {
	cs, reqs := setup(t, "package main\nfunc main() {}\n")
	onEditor(reqs, func(ed *core.Editor) {
		ed.Resize(80, 24)
		for _, k := range []string{"v", "j", "#", "w", "h", "y", "enter"} {
			ed.HandleKey(k)
		}
		if rows := ed.TrailRows()[1]; len(rows) != 1 || !strings.Contains(rows[0].Text, "pending") {
			t.Errorf("question rows %+v", rows)
		}
	})
	res := call(t, cs, "show_trail", map[string]any{"title": "replacement", "steps": []map[string]any{{"path": "main.go", "line": 1, "note": "example"}}})
	if !res.IsError || !strings.Contains(text(res), "pending comments") {
		t.Fatal(text(res))
	}
	res = call(t, cs, "await_review", map[string]any{"timeout_seconds": 1})
	if !strings.Contains(text(res), "main.go:1-2") || !strings.Contains(text(res), "why") {
		t.Fatal(text(res))
	}
	if res = call(t, cs, "reply", map[string]any{"step": 1, "text": "because"}); res.IsError {
		t.Fatal(text(res))
	}
	onEditor(reqs, func(ed *core.Editor) {
		if rows := ed.TrailRows()[1]; len(rows) != 2 || rows[0].Text != "you: why" || rows[1].Text != "test-agent: because" {
			t.Errorf("thread %+v", rows)
		}
	})
}

func TestShowTrailMap(t *testing.T) {
	cs, reqs := setup(t, "package main\n")
	res := call(t, cs, "show_trail", map[string]any{"title": "flow", "steps": []map[string]any{
		{"path": "main.go", "id": "start", "title": "Start"},
		{"path": "main.go", "parent": "start", "title": "Finish", "subtitle": "Send response"},
	}})
	if res.IsError {
		t.Fatal(text(res))
	}
	onEditor(reqs, func(e *core.Editor) {
		e.HandleKey("space")
		e.HandleKey("m")
		if p := e.Picker; p == nil || len(p.Map) != 2 || p.Map[1].Label != "Finish" || p.Map[1].Subtitle != "Send response" || p.Map[1].Parent != 0 {
			t.Errorf("map: %+v", p)
		}
	})
}
