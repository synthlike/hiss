package ui

import (
	"fmt"
	"unicode/utf8"

	"github.com/synthlike/hiss/internal/core"
)

func drawMap(s Screen, w, h int, p *core.Picker) {
	for y := 0; y < h; y++ {
		fill(s, 0, y, w, styleText)
	}
	if h < 3 || w < 2 {
		return
	}
	drawText(s, 1, 0, w, "m list · s subtitles · j/k move · h/l fold · enter open   "+p.Title, 0, style(styleDim))
	type point struct{ x, y, axis, left, last int }
	points := make([]point, len(p.Map))
	// Keep a chain on one axis. A branch starts a new axis under its label.
	row := 0
	for i, n := range p.Map {
		axis := min(13, w/3)
		x, left := 1, 1
		if n.Parent >= 0 {
			axis = points[n.Parent].axis
			left = points[n.Parent].left
		}
		half := min(utf8.RuneCountInString(n.Label)/2, 12)
		if n.Branch {
			if n.Parent < 0 {
				axis = 1
			}
			if n.Parent == i-1 && i > 0 {
				row++
			}
			x = min(axis+4, max(1, w-16))
			left = x
			axis = min(x+half, max(x, w-10))
		} else {
			if i > 0 {
				row += 2
			}
			x = max(left, axis-half)
		}
		y := row
		if n.Subtitle != "" {
			row++
		}
		points[i] = point{x, y, axis, left, row}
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
			put(axis, pt.y, join)
		} else if n.Parent >= 0 {
			put(pt.axis, pt.y-2, "│")
			put(pt.axis, pt.y-1, "▼")
		}
		if n.Subtitle != "" {
			x := pt.x
			if !n.Branch {
				x = max(pt.left, pt.axis-utf8.RuneCountInString(n.Subtitle)/2)
			}
			put(x, pt.last, n.Subtitle)
		}
		y := pt.y - top + 1
		if y < 1 || y >= h-1 {
			continue
		}
		st := styleText
		if i == p.Selected {
			st = styleSel
		}
		label := n.Label
		if n.Folded {
			label = "▸ " + label
		}
		drawText(s, pt.x, y, w, label, 0, style(st))
	}
	i := p.Map[p.Selected].Step
	drawText(s, 1, h-1, w, fmt.Sprintf("%d/%d  %s", i+1, len(p.Items), p.Map[p.Selected].Location), 0, style(styleText))
}
