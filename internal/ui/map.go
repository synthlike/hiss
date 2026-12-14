package ui

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/gdamore/tcell/v3"
	"github.com/synthlike/hiss/internal/core"
)

func drawMap(s Screen, w, h int, p *core.Picker, msg string) {
	for y := 0; y < h; y++ {
		fill(s, 0, y, w, styleText)
	}
	if h < 3 || w < 2 {
		return
	}
	width, height := w, h
	step := p.MapStep()
	progress := p.ReviewProgress()
	hint := "j/k move · h/l fold · s subtitles · enter open"
	header, title := hint, p.Title
	footer := p.Map[p.Selected].Location
	if p.StackDiff(w, h) {
		cut := max(4, h*2/5)
		drawDiff(s, 0, cut, w, h, p)
		h = cut
	} else if p.Split(w, h) && step != nil {
		split := p.MapWidth(w)
		if step.IsHunk() {
			for y := 0; y < h; y++ {
				s.Put(split, y, "│", styleDim)
			}
			drawDiff(s, split+1, 0, w, h, p)
		} else {
			drawPreview(s, split, w, h, p)
		}
		w = split
		header, title = "j/k move · h/l fold · s subtitles · </> width", ""
		footer = p.Title
		if p.PreviewFocus {
			header = "tab map · enter open"
		}
	} else if w >= 96 {
		header = hint + " · p preview"
	}
	if progress != "" {
		header, title = progress, p.Title
		footer = "j/k move · h/l fold · enter open"
		if step != nil && step.IsHunk() {
			footer = "+ accept · - reject · # comment"
			if step.Verdict != "" {
				footer = string(step.Verdict) + " · # comment · enter open"
			}
			if !p.Split(width, height) && !p.StackDiff(width, height) {
				footer = "p preview · " + p.Map[p.Selected].Location
			}
		}
		if step == nil {
			footer = "j/k move · l expand"
		}
	}
	drawText(s, 1, 0, w, fitHints(header, title, w-2), 0, style(styleDim))
	// A point's label and subtitle wrap at the pane's edge; the label's first
	// row is y and its subtitle's last row is last.
	type point struct {
		x, y, axis, left, last, subX int
		label, sub                   []string
	}
	points := make([]point, len(p.Map))
	// Keep a chain on one axis. A branch starts a new axis under its label.
	row := 0
	for i, n := range p.Map {
		axis := min(13, w/3)
		if w < 50 || n.Heading {
			axis = min(5, w/3)
		}
		x, left := 1, 1
		if n.Parent >= 0 {
			axis = points[n.Parent].axis
			left = points[n.Parent].left
		}
		label := mapLabel(n)
		half := min(utf8.RuneCountInString(label)/2, 12)
		if n.Branch {
			if n.Parent < 0 {
				axis = 1
			}
			if n.Parent == i-1 && i > 0 && !p.Map[n.Parent].Heading {
				row++
			}
			x = min(axis+4, max(1, w-16))
			left = x
			axis = min(x+half, max(x, w-10))
			// In a narrow pane spend columns on labels, not indentation.
			if w < 50 || n.Heading {
				axis = x
			}
		} else {
			if i > 0 {
				row += 2
			}
			x = centered(left, axis, w, label)
		}
		pt := point{x: x, y: row, axis: axis, left: left}
		pt.label = core.WrapText(label, w-x)
		row += len(pt.label) - 1
		if n.Subtitle != "" {
			pt.subX = x
			if !n.Branch {
				pt.subX = centered(left, axis, w, n.Subtitle)
			}
			pt.sub = core.WrapText(n.Subtitle, w-pt.subX)
			row += len(pt.sub)
		}
		pt.last = row
		points[i] = pt
		row++
	}
	selected := points[p.Selected]
	top := p.MapTop(selected.y, selected.last, row, h-2)
	put := func(x, y int, label string) {
		if y >= top && y < top+h-2 {
			drawText(s, x, y-top+1, w, label, 0, style(styleDim))
		}
	}
	// Paint the branch stems first so a later sibling cannot cover a junction.
	for i, n := range p.Map {
		if !n.Branch || !n.Last {
			continue
		}
		start := point{axis: 1, last: -1}
		if n.Parent >= 0 {
			start = points[n.Parent]
		}
		for y := max(start.last+1, top); y < min(points[i].y, top+h-2); y++ {
			put(start.axis, y, "│")
		}
	}
	for i, n := range p.Map {
		pt := points[i]
		if n.Branch {
			axis := 1
			if n.Parent >= 0 {
				axis = points[n.Parent].axis
			}
			join := "├──"
			if n.Last {
				join = "└──"
			}
			if axis+3 <= pt.x {
				put(axis, pt.y, join)
			}
		} else if n.Parent >= 0 {
			put(pt.axis, pt.y-2, "│")
			put(pt.axis, pt.y-1, "▼")
		}
		for j, line := range pt.sub {
			put(pt.subX, pt.last-len(pt.sub)+1+j, line)
		}
		st := styleText
		if n.Heading {
			st = styleAgentNote.Bold(true)
		}
		if n.Verdict == core.Accepted {
			st = styleAdded
		}
		if n.Verdict == core.Rejected {
			st = styleRemoved
		}
		if i == p.Selected {
			st = styleSel
		}
		for j, line := range pt.label {
			if y := pt.y + j - top + 1; y >= 1 && y < h-1 {
				drawText(s, pt.x, y, w, line, 0, style(st))
			}
		}
	}
	if progress == "" {
		if i := p.Map[p.Selected].Step; i >= 0 {
			footer = fmt.Sprintf("%d/%d  %s", i+1, len(p.Items), footer)
		} else {
			footer = "l expand"
		}
	}
	drawText(s, 1, h-1, w, fitHints(footer, "", w-2), 0, style(styleText))
	if p.Prompt != "" || msg != "" {
		if p.Prompt != "" {
			label := "comment"
			if p.Prompt == "-" {
				label = "reject and restore · reason (optional)"
			}
			msg = label + " > " + p.Input + "▏"
			if r := []rune(msg); len(r) > width-1 {
				msg = string(r[len(r)-width+1:])
			}
		}
		fill(s, 0, height-1, width, styleText)
		drawText(s, 1, height-1, width, msg, 0, style(styleYourNote))
	}
}

func drawDiff(s Screen, x, y, w, h int, p *core.Picker) {
	step := p.MapStep()
	title := fmt.Sprintf("#%d  %s", step.N, p.Map[p.Selected].Location)
	if step.Verdict != "" {
		title += " · " + string(step.Verdict)
		if step.Verdict == core.Rejected && !step.Reverted {
			title += " (changed since, not restored)"
		}
	}
	drawText(s, x+1, y, w, title, 0, style(styleText.Bold(true)))
	rows := h - y - 2
	lines := p.DiffLines(max(1, w-x-4))
	top := p.DiffTop(len(lines), rows)
	for i, line := range lines[top:min(top+rows, len(lines))] {
		st := styleText
		switch line.Mark {
		case "+":
			st = styleAdded
		case "-":
			st = styleRemoved
		case "▸":
			st = styleAgentNote
		case "┆":
			st = styleYourNote
		}
		drawText(s, x+1, y+1+i, w, line.Mark+" "+line.Text, 0, style(st))
	}
	hint := "tab diff · p hide" + notesHint(step) + " · enter open"
	st := styleDim
	if p.PreviewFocus {
		hint = "j/k scroll · tab map · enter open"
		st = styleAgentNote
	}
	if len(lines) > rows {
		hint = fmt.Sprintf("%d/%d  %s", top+rows, len(lines), hint)
	}
	drawText(s, x+1, h-1, w, fitHints(hint, "", w-x-2), 0, style(st))
}

// drawPreview reads the anchored buffer directly. Browsing never switches the
// editor's buffer, cursor or jump history.
func drawPreview(s Screen, split, w, h int, p *core.Picker) {
	step := p.MapStep()
	t := step.Buf.Text
	rows := h - 2
	top, note := p.Preview(w, rows)
	first, last := step.Line(), step.Last()
	codeTop := top - min(len(note), max(0, top-first))
	syn := highlight(step.Buf.Lang(), t, codeTop, rows)
	gutter := len(fmt.Sprint(min(codeTop+rows, t.LineCount())))
	divider := styleDim
	hint := "tab code · p hide" + notesHint(step) + " · enter open"
	if p.PreviewFocus {
		divider = styleAgentNote
		hint = "j/k scroll · tab map · enter open"
	}
	for y := 0; y < h; y++ {
		s.Put(split, y, "│", divider)
	}
	drawText(s, split+2, 0, w, p.Map[p.Selected].Location, 0, style(styleText))
	for row := top; row < min(top+rows, t.LineCount()+len(note)); row++ {
		y := row - top + 1
		line := row
		if row >= first {
			if i := row - first; i < len(note) {
				mark := "┆"
				if i == 0 {
					mark = "▸"
				}
				s.Put(split+1, y, mark, styleAgentNote)
				drawText(s, split+3, y, w, note[i], 0, style(styleAgentNote))
				continue
			}
			line -= len(note)
		}
		st := styleDim
		codeStyle := syn
		if line >= first && line <= last {
			st = styleAgentNote.Background(previewBackground)
			fill(s, split+1, y, w-split-1, styleText.Background(previewBackground))
			codeStyle = func(off int) tcell.Style { return syn(off).Background(previewBackground) }
			mark := "│"
			if line == first {
				mark = "▸"
			}
			s.Put(split+1, y, mark, st)
		}
		drawText(s, split+2, y, w, fmt.Sprintf("%*d", gutter, line+1), 0, style(st))
		drawText(s, split+3+gutter, y, w, string(t.Line(line)), t.LineStart(line), codeStyle)
	}
	drawText(s, split+2, h-1, w, fitHints(hint, "", w-split-3), 0, style(divider))
}

// mapLabel is a node's label with its verdict and fold marks.
func mapLabel(n core.MapNode) string {
	label := n.Label
	if n.Hunk {
		mark := "○ "
		if n.Verdict == core.Accepted {
			mark = "✓ "
		}
		if n.Verdict == core.Rejected {
			mark = "✗ "
		}
		label = mark + label
	}
	if n.Folded {
		label = "▸ " + label
	}
	return label
}

// centered puts text under a chain's axis, or at the chain's left edge
// when it would not fit and has to wrap.
func centered(left, axis, w int, text string) int {
	n := utf8.RuneCountInString(text)
	x := max(left, axis-n/2)
	if x+n > w {
		return left
	}
	return x
}

// notesHint offers n when the step has a note or a thread to hide.
func notesHint(s *core.Step) string {
	if s.Note == "" && len(s.Thread) == 0 {
		return ""
	}
	return " · n notes"
}

// fitHints drops key hints from the end, a whole hint at a time, until the
// hints and the title after them fit in w columns. Groups such as the hints
// and the title are two spaces apart; a group's items are joined by " · ".
func fitHints(hints, title string, w int) string {
	join := func() string {
		if title == "" {
			return hints
		}
		return hints + "  " + title
	}
	for utf8.RuneCountInString(join()) > w {
		i := strings.LastIndex(hints, " · ")
		if i < 0 {
			break
		}
		hints = hints[:i]
	}
	return join()
}
