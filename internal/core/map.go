package core

import (
	"fmt"
)

// All indices refer to reading order, independent of display order.
type trailView struct {
	parent                 []int
	children               [][]int
	roots                  []int
	folded                 []bool
	diagram, hideSubtitles bool
	selected, top          int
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
		v.diagram = true
	}
	if !v.diagram && len(steps) > 0 {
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

func (p *Picker) HasMap() bool { return p.trail != nil }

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
	v.diagram = true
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

func (e *Editor) trailKey(k string) bool {
	p := e.Picker
	v := &p.trail.view
	if p.Map == nil {
		if k == "/" && p.Query == "" && !p.Filtering {
			p.Filtering = true
			return true
		}
		if k == "backspace" && p.Query == "" {
			p.Filtering = false
		}
		if k == "m" && (p.Query != "" || p.Filtering) {
			return false
		}
		if k != "m" && k != "esc" && k != "C-c" {
			return false
		}
		if ms := p.Matches(); len(ms) > 0 {
			v.selected = ms[p.Selected].step
			if k == "m" {
				p.showMap(v.selected)
				return true
			}
		}
		return false
	}
	i := p.Map[p.Selected].Step
	switch k {
	case "s":
		v.hideSubtitles = !v.hideSubtitles
		p.showMap(i)
	case "m":
		v.diagram = false
		p.Map = nil
		p.Selected = i
	case "esc", "C-c":
		e.Picker = nil
	case "enter":
		e.Picker = nil
		e.goToStep(i)
	case "j", "down", "C-n", "tab":
		p.Selected = min(p.Selected+1, len(p.Map)-1)
	case "k", "up", "C-p", "backtab":
		p.Selected = max(p.Selected-1, 0)
	case "h", "left", "l", "right":
		if len(v.children[i]) > 0 {
			v.folded[i] = k == "h" || k == "left"
			p.showMap(i)
		}
	}
	if p.Map != nil {
		v.selected = p.Map[p.Selected].Step
	}
	return true
}
