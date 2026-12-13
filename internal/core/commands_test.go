package core

import "testing"

func hintKeys(e *Editor) []string {
	m := e.CommandHints()
	if m == nil {
		return nil
	}
	var ks []string
	for _, it := range m.Items {
		ks = append(ks, it.Key)
	}
	return ks
}

func TestCommandHints(t *testing.T) {
	e := newEditor(t, "a\n")
	cases := []struct {
		cmd  string
		want []string
	}{
		{"w", []string{"w / write [path]", "w! / write! [path]", "wq / write-quit"}},
		{"write-", []string{"wq / write-quit"}},
		{"hunk-", []string{"ha / hunk-accept", "hr / hunk-reject [reason]"}},
		{"hr why", []string{"hr / hunk-reject [reason]"}},
		{"comment why", []string{"c / comment <text>"}},
		{"zz", nil},
	}
	for _, c := range cases {
		e.Cmd = c.cmd
		if got := hintKeys(e); !equal(got, c.want) {
			t.Errorf("%q: hints %q, want %q", c.cmd, got, c.want)
		}
	}
	e.Cmd = ""
	if got := hintKeys(e); len(got) != len(commands) {
		t.Errorf("empty line: %d hints, want all %d", len(got), len(commands))
	}
}

func TestCompleteCommand(t *testing.T) {
	e := newEditor(t, "a\n")
	cases := []struct{ typed, want string }{
		{"hunk-acc", "hunk-accept"},
		{"co", "comment "}, // takes an argument
		{"trail", "trail-clear"},
		{"h", "h"},
		{"zz", "zz"},
	}
	for _, c := range cases {
		e.Mode, e.Cmd = Command, c.typed
		keys(e, "tab")
		if e.Cmd != c.want {
			t.Errorf("%q: completed to %q, want %q", c.typed, e.Cmd, c.want)
		}
	}
}

func TestCommandUsage(t *testing.T) {
	e := newEditor(t, "a\n")
	e.execute("e")
	if e.Msg != "usage: :e <path>" {
		t.Errorf("msg = %q", e.Msg)
	}
	e.execute("so")
	if e.Msg != "unknown command: so" {
		t.Errorf("msg = %q", e.Msg)
	}
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestCommandHistory(t *testing.T) {
	e := newEditor(t, "a\n")
	for _, c := range []string{"c one", "env", "c two"} {
		keys(e, ":")
		e.Cmd = c
		keys(e, "enter")
	}
	keys(e, ":")
	for _, c := range []struct{ key, want string }{
		{"up", "c two"},
		{"up", "env"},
		{"up", "c one"},
		{"up", "c one"}, // the oldest stays
		{"down", "env"},
		{"down", "c two"},
		{"down", ""}, // back to what was typed
	} {
		keys(e, c.key)
		if e.Cmd != c.want {
			t.Errorf("after %s: %q, want %q", c.key, e.Cmd, c.want)
		}
	}
	keys(e, "c up") // only lines starting with what's typed
	if e.Cmd != "c two" {
		t.Errorf("filtered: %q", e.Cmd)
	}
	keys(e, "up")
	if e.Cmd != "c one" {
		t.Errorf("filtered, older: %q", e.Cmd)
	}
}
