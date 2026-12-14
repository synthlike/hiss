package core

import (
	"fmt"
	"strings"
)

// The map indexes the ordered steps. Group headings never get a step
// number, so reorganizing a map cannot change a comment or a verdict.
type branch struct {
	step     int // -1 for a heading
	name     string
	parent   *branch
	children []*branch
	folded   bool
}

func (b *branch) add(child *branch) {
	child.parent = b
	b.children = append(b.children, child)
}

func (b *branch) group(name string) *branch {
	for _, c := range b.children {
		if c.step < 0 && c.name == name {
			return c
		}
	}
	c := &branch{step: -1, name: name}
	b.add(c)
	return c
}

type trailView struct {
	root                                  *branch
	stops                                 []*branch // in reading order
	hidePreview, hideSubtitles, hideNotes bool
	selected, top                         int
	widen                                 int // columns added to the map beside a preview
}

func (v *trailView) build(steps []StepInput) error {
	v.root = &branch{step: -1}
	ids := map[string]*branch{}
	flat := true
	for i, s := range steps {
		n := &branch{step: i}
		v.stops = append(v.stops, n)
		if s.Parent != "" {
			flat = false
		}
		if s.ID != "" {
			if ids[s.ID] != nil {
				return fmt.Errorf("duplicate step ID %q", s.ID)
			}
			ids[s.ID] = n
		}
	}
	for i, s := range steps {
		parent := v.root
		if flat && i > 0 {
			parent = v.stops[i-1]
		} else if s.Parent != "" {
			parent = ids[s.Parent]
			if parent == nil {
				return fmt.Errorf("step %d: unknown parent %q", i+1, s.Parent)
			}
		}
		parent.add(v.stops[i])
	}
	count := 0
	var visit func(*branch)
	visit = func(b *branch) {
		for _, c := range b.children {
			count++
			visit(c)
		}
	}
	visit(v.root)
	if count != len(steps) {
		return fmt.Errorf("cycle in trail parents")
	}
	return nil
}

// Add any stops not already linked by show_trail, including questions
// attached after the original walk and hunks discovered by Git.
func (e *Editor) openTrailMap() {
	e.openTrailPicker()
	p := e.Picker
	if p == nil || p.trail == nil {
		return
	}
	if p.trail.hunks > 0 {
		p.Title = p.trail.Title
		if p.trail.Omitted != "" {
			p.Title = p.trail.Omitted
		}
	}
	v := &p.trail.view
	if v.root == nil {
		v.root = &branch{step: -1}
	}
	for len(v.stops) < len(p.trail.Steps) {
		i := len(v.stops)
		s := p.trail.Steps[i]
		group := s.Group
		if group == "" {
			group = e.relName(s.Buf)
		}
		parent := v.root
		for _, part := range strings.Split(group, "/") {
			if part = strings.TrimSpace(part); part != "" {
				parent = parent.group(part)
			}
		}
		n := &branch{step: i}
		parent.add(n)
		v.stops = append(v.stops, n)
	}
	p.showMap(v.stops[p.Selected])
}

// Split leaves room for both the tree and a readable code column.
func (p *Picker) Split(w, h int) bool {
	return len(p.Map) > 0 && w >= 96 && h >= 5 && !p.trail.view.hidePreview
}

// StackDiff keeps the change visible below the map in narrow terminals.
func (p *Picker) StackDiff(w, h int) bool {
	return len(p.Map) > 0 && p.Map[p.Selected].Hunk && w < 96 && h >= 9 && !p.trail.view.hidePreview
}

func (p *Picker) MapStep() *Step {
	i := p.Map[p.Selected].Step
	if i < 0 {
		return nil
	}
	return p.trail.Steps[i]
}

// MapWidth is the map column width when previewing code; < and > change it.
func (p *Picker) MapWidth(w int) int {
	return max(16, min(min(w*2/5, 64)+p.trail.view.widen, w-32))
}

// Preview inserts the note immediately before the first marked line.
// Its rows scroll with the code. Long notes leave room for the start of
// the range and can be read from the beginning by scrolling up.
func (p *Picker) Preview(w, rows int) (top int, note []string) {
	s := p.MapStep()
	if !p.trail.view.hideNotes {
		width := max(1, w-p.MapWidth(w)-3)
		if text := strings.TrimSpace(s.Note); text != "" {
			for _, line := range strings.Split(text, "\n") {
				starts := wrapAt(line, width)
				for i, start := range starts {
					end := len(line)
					if i+1 < len(starts) {
						end = starts[i+1]
					}
					note = append(note, line[start:end])
				}
			}
		}
		for _, line := range threadLines(s.Thread, width) {
			note = append(note, line.Text)
		}
	}
	first := s.Line()
	marked := s.Last() - first + 1
	context := min(rows/4, max(0, rows-marked-len(note)))
	skip := max(0, len(note)-max(rows-marked, rows/2))
	limit := max(0, s.Buf.Text.LineCount()+len(note)-rows)
	base := max(0, min(first-context+skip, limit))
	return max(0, min(base+p.previewOffset, limit)), note
}

// MapNode is a visible row. Parent indexes another visible row.
type MapNode struct {
	Label, Subtitle, Location     string
	Parent, Step                  int
	Branch, Last, Folded, Heading bool
	Verdict                       Status
	Hunk                          bool
	entry                         *branch
}

func (p *Picker) showMap(selected *branch) {
	t := p.trail
	v := &t.view
	for b := selected.parent; b != nil; b = b.parent {
		b.folded = false
	}
	p.Map = p.Map[:0]
	var walk func(*branch, int) (int, int)
	walk = func(parent *branch, pos int) (done, total int) {
		for j, b := range parent.children {
			node := MapNode{
				entry: b, Step: b.step, Parent: pos, Heading: b.step < 0,
				Branch: len(parent.children) > 1 || parent.name != "" || b.step < 0,
				Last:   j == len(parent.children)-1, Folded: b.folded,
			}
			idx := len(p.Map)
			if b == selected {
				p.Selected = idx
			}
			if node.Heading {
				node.Label = b.name
			} else {
				s := t.Steps[b.step]
				node.Location = p.Items[b.step].location
				node.Label = s.Title
				if !v.hideSubtitles {
					node.Subtitle = s.Subtitle
				}
				if t.hunks > 0 && !v.hideSubtitles && node.Subtitle == "" {
					node.Subtitle = node.Location
				}
				if s.IsHunk() {
					total++
					if s.Verdict != "" {
						done++
					}
					node.Hunk = true
					node.Verdict = s.Verdict
					if node.Label == "" {
						node.Label = fmt.Sprintf("Line %d", s.Line()+1)
					}

				}
				if node.Label == "" {
					node.Label = oneLine(s.Note)
				}
				if node.Label == "" {
					node.Label = node.Location
				}
			}
			p.Map = append(p.Map, node)
			d, n := walk(b, idx)
			done += d
			total += n
			if node.Heading && n > 0 {
				p.Map[idx].Label += fmt.Sprintf("  %d/%d", d, n)
			}
			if b.folded {
				p.Map = p.Map[:idx+1]
			}
		}
		return
	}
	walk(v.root, -1)
}

// MapTop keeps the viewport stable across visits and terminal resizes.
func (p *Picker) MapTop(row, last, total, height int) int {
	v := &p.trail.view
	v.top = max(0, min(v.top, row, total-height), min(row, last-height+1))
	return v.top
}

func (e *Editor) trailKey(k string) {
	p := e.Picker
	v := &p.trail.view
	if p.Prompt != "" {
		e.mapPrompt(k)
		return
	}
	node := p.Map[p.Selected]
	b := node.entry
	s := p.MapStep()
	switch k {
	case "+", "-", "#":
		if s == nil {
			e.Msg = "choose a step first"
			return
		}
		if k == "#" {
			p.Prompt = k
			return
		}
		if !s.IsHunk() || p.trail.finished || s.Verdict != "" {
			e.Msg = "no pending change on this step"
			return
		}
		if k == "-" {
			p.Prompt = k
		} else {
			e.decideMapped(true, "")
		}
		return
	case "tab", "backtab":
		if s != nil && (p.Split(e.Width, e.screen) || p.StackDiff(e.Width, e.screen)) {
			p.PreviewFocus = !p.PreviewFocus
		}
	case "p":
		if e.Width < 96 && (s == nil || !s.IsHunk()) || e.screen < 5 {
			return
		}
		v.hidePreview = !v.hidePreview
		p.PreviewFocus = false
	case "<", ">":
		if !p.Split(e.Width, e.screen) || s == nil {
			return
		}
		now := p.MapWidth(e.Width)
		delta := 4
		if k == "<" {
			delta = -4
		}
		v.widen += delta
		// Past a limit the width stops changing; don't bank the extra presses.
		if p.MapWidth(e.Width) == now {
			v.widen -= delta
		}
		p.previewOffset = 0
	case "n":
		if p.Split(e.Width, e.screen) || p.StackDiff(e.Width, e.screen) {
			v.hideNotes = !v.hideNotes
			p.previewOffset = 0
		}
	case "s":
		v.hideSubtitles = !v.hideSubtitles
		p.showMap(b)
	case "esc", "C-c":
		e.Picker = nil
	case "enter":
		if s == nil {
			e.trailKey("l")
			return
		}
		e.Picker = nil
		e.goToStep(b.step)
	case "j", "down", "C-n", "k", "up", "C-p":
		delta := 1
		if k == "k" || k == "up" || k == "C-p" {
			delta = -1
		}
		if p.PreviewFocus {
			rows := e.screen - 2
			if s.IsHunk() {
				p.previewOffset = max(0, p.previewOffset+delta)
				return
			}
			top, _ := p.Preview(e.Width, rows)
			p.previewOffset += delta
			if next, _ := p.Preview(e.Width, rows); next == top {
				p.previewOffset -= delta
			}
			return
		}
		for j := p.Selected + delta; j >= 0 && j < len(p.Map); j += delta {
			if !p.Map[j].Heading || p.Map[j].Folded {
				p.Selected = j
				break
			}
		}
		p.previewOffset = 0
	case "h", "left", "l", "right":
		if p.PreviewFocus {
			return
		}
		fold := k == "h" || k == "left"
		if fold && (b.folded || len(b.children) == 0) && b.parent != v.root {
			b = b.parent
		}
		if len(b.children) > 0 {
			b.folded = fold
			if !fold && b.step < 0 {
				for b.step < 0 && !b.folded {
					b = b.children[0]
				}
			}
			p.showMap(b)
			p.previewOffset = 0
		}
	}
	if i := p.Map[p.Selected].Step; i >= 0 {
		v.selected = i
	}
}
