package core

import (
	"strings"
	"unicode/utf8"
)

// On a hunk, the message line says what it is: its id, agent, change set and
// rationale, and the keys that review it. That and a message wrap to up to
// infoRows rows, and the text area gives up the rows past the first.

const infoRows = 3

// MsgLines returns the message's rows, or nil when there is none or the
// command line shows instead.
func (e *Editor) MsgLines() []string {
	if e.Msg == "" || e.Mode == Command || e.Mode == Search {
		return nil
	}
	return e.infoRows(e.Msg)
}

// infoRows wraps info to the screen's width, in at most infoRows rows.
func (e *Editor) infoRows(info string) []string {
	if e.Width <= 0 {
		return []string{info}
	}
	starts := wrapAt(info, e.Width)
	var rows []string
	for i, a := range starts {
		b := len(info)
		if i+1 < len(starts) {
			b = starts[i+1]
		}
		row := strings.TrimRight(info[a:b], " ")
		if i == infoRows-1 && i+1 < len(starts) { // more than fits: end with an ellipsis
			if utf8.RuneCountInString(row) >= e.Width {
				_, n := utf8.DecodeLastRuneInString(row)
				row = row[:len(row)-n]
			}
			rows = append(rows, row+"…")
			break
		}
		rows = append(rows, row)
	}
	return rows
}

// MessageRows returns the rows under the status line: one, or more while
// the message or the hunk info wraps.
func (e *Editor) MessageRows() int { return max(len(e.MsgLines()), 1) }
