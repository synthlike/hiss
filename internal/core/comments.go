package core

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// Status is a review hunk's verdict.
type Status string

const (
	Accepted Status = "accepted"
	Rejected Status = "rejected"
)

// Comment is one message in a trail step's thread.
type Comment struct {
	Author    string // "you" or the agent
	Text      string
	delivered bool // for the user's comments: the agent has been given it
}

// NoteLine is one drawn row of a thread.
type NoteLine struct {
	Mine    bool // written by the user
	Note    bool // a trail step's note rather than a comment
	Removed bool // a line a reviewed hunk removed
	GitHub  bool // a draft official comment on a PR
	Text    string
}

// Delivery is a user comment handed to an agent.
type Delivery struct {
	Step   *Step
	Text   string
	Review string // what the user was reviewing, for a step of a review
	Report string // how a review ended; set without Step
}

const nothingToComment = "nothing to comment on here: move to a trail step"

// startComment opens the command line on ":c " if there is a trail step
// under the cursor to comment on.
func (e *Editor) startComment() {
	if e.stepAtCursor() == nil {
		e.Msg = nothingToComment
		return
	}
	e.Mode, e.Cmd = Command, "c "
}

// comment adds the user's comment to the trail step on the cursor's line.
func (e *Editor) comment(text string) {
	s := e.stepAtCursor()
	switch {
	case s == nil:
		e.Msg = nothingToComment
	case text == "":
		e.Msg = "empty comment"
	default:
		s.Thread = append(s.Thread, Comment{Author: You, Text: text})
		e.Msg = fmt.Sprintf("commented on step %d; %s will see it", s.N, e.trail.Agent)
		if e.trail.Session == "" {
			e.Msg = fmt.Sprintf("commented on step %d; no agent is here to see it", s.N)
		}
	}
}

// threadLines wraps a thread to width columns, each comment led by its author.
func threadLines(thread []Comment, width int) []NoteLine {
	var out []NoteLine
	for _, c := range thread {
		mine := c.Author == You
		for _, l := range labeledLines(c.Author+":", c.Text, width) {
			out = append(out, NoteLine{Mine: mine, Text: l})
		}
	}
	return out
}

// labeledLines wraps text at spaces to width columns after lead, indenting
// the rows after the first to line up with the text. Each of text's lines
// starts a row, so lists and suggestion blocks keep their shape; blank lines
// are dropped.
func labeledLines(lead, text string, width int) []string {
	width = max(width, 20)
	indent := strings.Repeat(" ", utf8.RuneCountInString(lead))
	var out []string
	line, empty := lead, true
	for l := range strings.Lines(text) {
		if strings.TrimSpace(l) == "" {
			continue
		}
		if !empty {
			out = append(out, line)
			line, empty = indent, true
		}
		for w := range strings.FieldsSeq(l) {
			if !empty && utf8.RuneCountInString(line)+1+utf8.RuneCountInString(w) > width {
				out = append(out, line)
				line = indent
			}
			line += " " + w
			empty = false
		}
	}
	return append(out, line)
}
