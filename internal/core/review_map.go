package core

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// Keep the editor cursor in place while deciding the selected step.
// Use the same reading order as ]s, unfolding the next pending hunk.
func (e *Editor) decideMapped(accept bool, reason string) {
	p := e.Picker
	s := p.MapStep()
	if !e.recordVerdict(s, accept, reason) {
		return
	}
	msg := e.Msg
	t := p.trail
	next := t.nextPending(s)
	if next == nil {
		e.finishReview("")
		e.Msg = msg + " · review finished"
		next = s
	}
	for i, step := range t.Steps {
		if step.Buf == s.Buf {
			p.Items[i].location = e.relName(s.Buf) + ":" + step.lines()
		}
	}
	t.view.selected = next.N - 1
	p.showMap(t.view.stops[t.view.selected])
	p.previewOffset = 0
	p.PreviewFocus = false
}

func (e *Editor) mapPrompt(k string) {
	m := e.Picker
	switch k {
	case "esc", "C-c":
		m.Prompt, m.Input = "", ""
	case "enter":
		text, reject := strings.TrimSpace(m.Input), m.Prompt == "-"
		m.Prompt, m.Input = "", ""
		if reject {
			e.decideMapped(false, text)
		} else if text != "" {
			e.commentOn(m.MapStep(), text)
		}
	case "backspace":
		_, size := utf8.DecodeLastRuneInString(m.Input)
		m.Input = m.Input[:len(m.Input)-size]
	case "space":
		m.Input += " "
	default:
		if utf8.RuneCountInString(k) == 1 {
			m.Input += k
		}
	}
}

func (p *Picker) ReviewProgress() string {
	t := p.trail
	if t.hunks == 0 {
		return ""
	}
	done := 0
	for _, s := range t.Steps {
		if s.Verdict != "" {
			done++
		}
	}
	text := fmt.Sprintf("%d/%d reviewed", done, t.hunks)
	if t.finished {
		text += " · finished"
	}
	return text
}

type ReviewLine struct{ Mark, Text string }

// DiffLines wraps the original Git patch, independent of later edits or reverts.
func (m *Picker) DiffLines(width int) []ReviewLine {
	s := m.MapStep()
	if s == nil {
		return nil
	}
	var out []ReviewLine
	add := func(mark, text string) {
		starts := wrapAt(text, width)
		for i, start := range starts {
			end := len(text)
			if i+1 < len(starts) {
				end = starts[i+1]
			}
			out = append(out, ReviewLine{mark, text[start:end]})
		}
	}
	if !m.trail.view.hideNotes && strings.TrimSpace(s.Note) != "" {
		for _, line := range strings.Split(s.Note, "\n") {
			add("▸", line)
		}
	}
	for _, line := range s.Patch {
		if len(line) > 0 {
			add(line[:1], line[1:])
		}
	}
	if !m.trail.view.hideNotes {
		for _, line := range threadLines(s.Thread, width) {
			add("┆", line.Text)
		}
	}
	return out
}

// DiffTop clamps the preview after a resize or a change to the thread.
func (p *Picker) DiffTop(total, rows int) int {
	p.previewOffset = max(0, min(p.previewOffset, total-rows))
	return p.previewOffset
}
