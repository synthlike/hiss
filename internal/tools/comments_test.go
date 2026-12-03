package tools

import (
	"strings"
	"testing"
)

func TestCommentsText(t *testing.T) {
	got := CommentsText([]CommentInfo{
		{Step: 1, Path: "/p/a.go", LineNo: 3, Text: "why?"},
		{Step: 2, Path: "/p/c.go", LineNo: 7, Text: "safe?", Review: "abc123 fix it"},
	})
	for _, want := range []string{
		"step 1 of your trail (/p/a.go:3):\n> why?\n",
		"step 2 of the review of abc123 fix it (/p/c.go:7):\n> safe?\n",
		"reply tool (step)",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}
