package core

import (
	"testing"
)

func TestFuzzy(t *testing.T) {
	cases := []struct {
		q, s string
		ok   bool
	}{
		{"", "anything", true},
		{"edg", "editor.go", true},
		{"EDG", "editor.go", true},
		{"gde", "editor.go", false},
	}
	for _, c := range cases {
		if _, ok := fuzzy(c.q, c.s); ok != c.ok {
			t.Errorf("fuzzy(%q, %q) ok = %v", c.q, c.s, ok)
		}
	}
	tight, _ := fuzzy("go", "go.mod")
	loose, _ := fuzzy("go", "a_g_x_o")
	if tight >= loose {
		t.Errorf("adjacent early match should score better: %d vs %d", tight, loose)
	}
}
