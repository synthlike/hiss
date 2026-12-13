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
	Text    string
}

// Delivery is a user comment handed to an agent.
type Delivery struct {
	Step   *Step
	Text   string
	Review string // what the user was reviewing, for a step of a review
	Report string // how a review ended; set without Step
}

func (e *Editor) startComment() {
	if e.Buf.Path == "" && e.stepAtCursor() == nil {
		e.Msg = "open a file to ask about code"
		return
	}
	e.Mode, e.Cmd = Command, "c "
}

// A question uses the same anchors and delivery as an agent's trail.
func (e *Editor) question() *Step {
	if e.Buf.Path == "" {
		return nil
	}
	if e.trail == nil {
		t := &Trail{Title: "Questions", Agent: DefaultAgent, current: -1}
		if ss := e.Sessions(); len(ss) > 0 {
			t.Session = ss[0].ID
		}
		e.setTrail(t)
	}
	t := e.trail
	b := e.Buf
	from, to := e.selRange()
	first, last := b.Text.LineOf(from), b.Text.LineOf(max(from, to-1))
	s := &Step{N: len(t.Steps) + 1, Buf: b, at: b.anchor(b.Text.LineStart(first)), Question: true, Note: "Question"}
	if last > first {
		s.end = b.anchor(b.Text.LineEnd(last))
	}
	t.current = len(t.Steps)
	t.Steps = append(t.Steps, s)
	return s
}

func (e *Editor) comment(text string) {
	if text == "" {
		e.Msg = "empty comment"
		return
	}
	s := e.stepAtCursor()
	if s == nil {
		s = e.question()
	}
	if s == nil {
		e.Msg = "open a file to ask about code"
		return
	}
	s.Thread = append(s.Thread, Comment{Author: You, Text: text})
	e.Msg = fmt.Sprintf("commented on step %d; awaiting pickup", s.N)
	if e.trail.Session == "" {
		e.Msg = fmt.Sprintf("commented on step %d; no agent is here to see it", s.N)
	}
}

// threadLines wraps a thread to width columns, each comment led by its author.
func threadLines(thread []Comment, width int) []NoteLine {
	var out []NoteLine
	for _, c := range thread {
		mine := c.Author == You
		author := c.Author
		if mine && !c.delivered {
			author += " · pending"
		}
		for _, l := range labeledLines(author+":", c.Text, width) {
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
