package core

import (
	"fmt"
	"strings"
)

// All indices refer to reading order, independent of display order.
type trailView struct {
	parent                                []int
	children                              [][]int
	roots                                 []int
	folded                                []bool
	hidePreview, hideSubtitles, hideNotes bool
	selected, top                         int
}

func (v *trailView) build(steps []StepInput) error {
	ids := map[string]int{}
	for i, s := range steps {
		if s.ID == "" {
			continue
		}
		if _, ok := ids[s.ID]; ok {
			return fmt.Errorf("duplicate step ID %q", s.ID)
		}
		ids[s.ID] = i
	}
	v.parent = make([]int, len(steps))
	v.children = make([][]int, len(steps))
	v.folded = make([]bool, len(steps))
	for i, s := range steps {
		v.parent[i] = -1
		if s.Parent == "" {
			v.roots = append(v.roots, i)
			continue
		}
		parent, ok := ids[s.Parent]
		if !ok {
			return fmt.Errorf("step %d: unknown parent %q", i+1, s.Parent)
		}
		v.parent[i] = parent
		v.children[parent] = append(v.children[parent], i)
	}
	if len(v.roots) == len(steps) && len(steps) > 0 {
		v.roots = v.roots[:1]
		for i := 1; i < len(steps); i++ {
			v.parent[i] = i - 1
			v.children[i-1] = []int{i}
		}
	}
	// Each node has at most one parent, so cycles are unreachable from roots.
	count := 0
	var visit func(int)
	visit = func(i int) {
		count++
		for _, j := range v.children[i] {
			visit(j)
		}
	}
	for _, i := range v.roots {
		visit(i)
	}
	if count != len(steps) {
		return fmt.Errorf("cycle in trail parents")
	}
	return nil
}

func (e *Editor) openTrailMap() {
	if e.trail != nil && e.trail.review {
		e.Msg = "use space t for review steps"
		return
	}
	e.openTrailPicker()
	if p := e.Picker; p != nil && p.trail != nil {
		p.showMap(p.Selected)
	}
}

// Split leaves room for both the tree and a readable code column.
func (p *Picker) Split(w, h int) bool {
	return len(p.Map) > 0 && w >= 96 && h >= 5 && !p.trail.view.hidePreview
}

func (p *Picker) MapStep() *Step {
	return p.trail.Steps[p.Map[p.Selected].Step]
}

// MapWidth is the map column width when previewing code.
func MapWidth(w int) int { return min(w*2/5, 64) }

// Preview inserts the note immediately before the first marked line.
// Its rows scroll with the code. Long notes leave room for the start of
// the range and can be read from the beginning by scrolling up.
func (p *Picker) Preview(w, rows int) (top int, note []string) {
	s := p.MapStep()
	if !p.trail.view.hideNotes && strings.TrimSpace(s.Note) != "" {
		width := max(1, w-MapWidth(w)-3)
		for _, line := range strings.Split(strings.TrimSpace(s.Note), "\n") {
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
	first := s.Line()
	marked := s.Last() - first + 1
	context := min(rows/4, max(0, rows-marked-len(note)))
	skip := max(0, len(note)-max(rows-marked, rows/2))
	limit := max(0, s.Buf.Text.LineCount()+len(note)-rows)
	base := max(0, min(first-context+skip, limit))
	return max(0, min(base+p.previewOffset, limit)), note
}

// MapNode is a visible stop. Parent indexes the visible nodes, or -1 for roots.
type MapNode struct {
	Label, Subtitle, Location string
	Parent                    int
	Branch, Last, Folded      bool
	Step                      int
}

func (p *Picker) showMap(selected int) {
	t := p.trail
	v := &t.view
	for i := v.parent[selected]; i >= 0; i = v.parent[i] {
		v.folded[i] = false
	}
	p.Map = p.Map[:0]
	var walk func([]int, int)
	walk = func(group []int, parent int) {
		for j, i := range group {
			s := t.Steps[i]
			loc := p.Items[i].location
			label := s.Title
			if label == "" {
				label = oneLine(s.Note)
			}
			if label == "" {
				label = loc
			}
			pos := len(p.Map)
			if i == selected {
				p.Selected = pos
			}
			node := MapNode{
				Label: label, Location: loc, Parent: parent, Step: i,
				Branch: len(group) > 1, Last: j == len(group)-1, Folded: v.folded[i],
			}
			if !v.hideSubtitles {
				node.Subtitle = s.Subtitle
			}
			p.Map = append(p.Map, node)
			if !v.folded[i] {
				walk(v.children[i], pos)
			}
		}
	}
	walk(v.roots, -1)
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
	i := p.Map[p.Selected].Step
	switch k {
	case "tab", "backtab":
		if p.Split(e.Width, e.screen) {
			p.PreviewFocus = !p.PreviewFocus
		}
	case "p":
		if e.Width < 96 || e.screen < 5 {
			return
		}
		v.hidePreview = !v.hidePreview
		p.PreviewFocus = false
	case "n":
		if p.Split(e.Width, e.screen) {
			v.hideNotes = !v.hideNotes
			p.previewOffset = 0
		}
	case "s":
		v.hideSubtitles = !v.hideSubtitles
		p.showMap(i)
	case "esc", "C-c":
		e.Picker = nil
	case "enter":
		e.Picker = nil
		e.goToStep(i)
	case "j", "down", "C-n", "k", "up", "C-p":
		delta := 1
		if k == "k" || k == "up" || k == "C-p" {
			delta = -1
		}
		if p.PreviewFocus {
			rows := e.screen - 2
			top, _ := p.Preview(e.Width, rows)
			p.previewOffset += delta
			if next, _ := p.Preview(e.Width, rows); next == top {
				p.previewOffset -= delta
			}
			return
		}
		p.Selected = max(0, min(p.Selected+delta, len(p.Map)-1))
		p.previewOffset = 0
	case "h", "left", "l", "right":
		if !p.PreviewFocus && len(v.children[i]) > 0 {
			v.folded[i] = k == "h" || k == "left"
			p.showMap(i)
		}
	}
	v.selected = p.Map[p.Selected].Step
}
