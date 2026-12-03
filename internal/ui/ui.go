// Package ui draws the editor with tcell and feeds it terminal events.
package ui

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gdamore/tcell/v3"
	"github.com/gdamore/tcell/v3/color"
	"github.com/synthlike/hiss/internal/core"
	"github.com/synthlike/hiss/internal/lsp"
)

// Screen is the part of tcell.Screen that drawing needs; tests fake it.
type Screen interface {
	Put(x, y int, str string, style tcell.Style) (string, int)
	Size() (width, height int)
}

var (
	styleText      = tcell.StyleDefault
	styleCursor    = tcell.StyleDefault.Reverse(true)
	styleStatus    = tcell.StyleDefault.Reverse(true)
	styleDim       = tcell.StyleDefault.Dim(true)
	styleSel       = tcell.StyleDefault.Background(color.Navy)
	styleMatch     = tcell.StyleDefault.Background(color.Olive).Foreground(color.Black)
	styleRelated   = tcell.StyleDefault.Background(tcell.NewRGBColor(0x44, 0x44, 0x44)) // only its background is used
	styleMenu      = tcell.StyleDefault.Background(color.DarkSlateGray)
	styleMenuKey   = styleMenu.Bold(true).Foreground(color.Yellow)
	styleRemoved   = tcell.StyleDefault.Foreground(color.Red)
	styleAdded     = tcell.StyleDefault.Foreground(color.Green)
	styleYourNote  = tcell.StyleDefault.Foreground(color.Yellow)
	styleAgentNote = tcell.StyleDefault.Foreground(color.Teal)
	styleGitHub    = tcell.StyleDefault.Foreground(tcell.NewRGBColor(0xa3, 0x71, 0xf7)) // draft PR comments
	styleError     = tcell.StyleDefault.Foreground(color.Red)
	styleWarning   = tcell.StyleDefault.Foreground(color.Yellow)
	styleInfo      = tcell.StyleDefault.Foreground(color.Teal)

	styleEnv        = tcell.StyleDefault.Background(color.Teal).Foreground(color.White).Bold(true)
	styleEnvConfirm = tcell.StyleDefault.Background(color.Maroon).Foreground(color.White).Bold(true)
)

func diagStyle(severity int) tcell.Style {
	switch severity {
	case lsp.Error:
		return styleError
	case lsp.Warning:
		return styleWarning
	}
	return styleInfo
}

// underline marks text in a diagnostic: curly for errors and warnings,
// dotted for the rest.
func underline(st tcell.Style, severity int) tcell.Style {
	u := tcell.UnderlineStyleCurly
	if severity > lsp.Warning {
		u = tcell.UnderlineStyleDotted
	}
	return st.Underline(u, diagStyle(severity).GetForeground())
}

// Run draws and handles events until the editor quits. Work sent on reqs runs on
// this goroutine, which owns the editor.
func Run(ed *core.Editor, scr tcell.Screen, reqs <-chan func(*core.Editor)) {
	every := time.Second // redraw time-based state such as agent status; faster while a spinner turns
	tick := time.NewTicker(every)
	defer tick.Stop()
	scr.EnableFocus()
	defer ed.SaveProposals() // the last event may have resolved them
	for !ed.Quit {
		ed.SaveProposals()
		if notices := ed.TakeNotices(); len(notices) > 0 && ed.Unfocused { // the toast is enough when the user is looking
			for _, n := range notices {
				scr.ShowNotification("hiss: "+n.Title, n.Text)
			}
			// The bell is what terminals make noticeable: Ghostty bounces the
			// dock icon and marks the tab with 🔔 until it is focused again.
			scr.Beep()
		}
		ed.CloseIdle()
		ed.SyncLSP()
		ed.UpdateRelated()
		scr.Clear()
		Draw(scr, ed)
		scr.Show()
		if d := tickFor(ed); d != every {
			every = d
			tick.Reset(every)
		}
		select {
		case <-tick.C:
		case ev := <-scr.EventQ():
			switch ev := ev.(type) {
			case *tcell.EventFocus:
				ed.SetFocused(ev.Focused)
			case *tcell.EventResize:
				ed.Resize(ev.Size())
				scr.Sync()
			case *tcell.EventKey:
				if k := KeyName(ev); k != "" {
					ed.HandleKey(k)
				}
			}
		case f := <-reqs:
			f(ed)
		}
	}
}

// KeyName converts a key event to the editor's key names: "x", "C-x", "A-x",
// "esc", "enter", "backspace", "tab", "left", ...
func KeyName(ev *tcell.EventKey) string {
	mods := ""
	if ev.Modifiers()&tcell.ModCtrl != 0 {
		mods += "C-"
	}
	if ev.Modifiers()&tcell.ModAlt != 0 {
		mods += "A-"
	}
	k := ev.Key()
	switch {
	case k == tcell.KeyRune && ev.Str() == " ":
		return mods + "space"
	case k == tcell.KeyRune:
		return mods + ev.Str()
	case k >= tcell.KeyCtrlA && k <= tcell.KeyCtrlZ:
		return "C-" + string(rune('a'+k-tcell.KeyCtrlA))
	}
	if name, ok := keyNames[k]; ok {
		return mods + name
	}
	return ""
}

var keyNames = map[tcell.Key]string{
	tcell.KeyEsc: "esc", tcell.KeyEnter: "enter", tcell.KeyTab: "tab",
	tcell.KeyBacktab: "backtab", tcell.KeyBackspace: "backspace",
	tcell.KeyBackspace2: "backspace", tcell.KeyDelete: "del",
	tcell.KeyLeft: "left", tcell.KeyRight: "right", tcell.KeyUp: "up", tcell.KeyDown: "down",
	tcell.KeyHome: "home", tcell.KeyEnd: "end", tcell.KeyPgUp: "pgup", tcell.KeyPgDn: "pgdn",
}

// Draw paints the editor onto s, which the caller has cleared.
func Draw(s Screen, ed *core.Editor) {
	w, h := s.Size()
	t := ed.Buf.Text
	hunks := ed.Hunks()
	trailRows, trailAbove := ed.TrailRows(), ed.TrailAbove()
	reviewed := ed.ReviewLines() // lines a review hunk added
	syn := highlight(ed.Lang(), t, ed.Top, h)
	cursor := ed.Sel.Head
	curLine, _ := ed.Cursor()
	diffRow := ed.DiffRow()
	if diffRow != 0 {
		cursor = -1 // the cursor is on a diff line drawn below or above the buffer line
	}
	from, to := ed.SelRange()
	matches := ed.Matches(t.LineStart(ed.Top), t.LineEnd(min(ed.Top+h, t.LineCount()-1)))
	inMatch := func(off int) bool { return inSpans(matches, off) }
	related := ed.Related()
	diags := ed.Buf.Diags()
	changed := ed.ChangedLines()
	ranged := ed.TrailLines() // lines inside trail steps on a range
	lineSeverity := map[int]int{} // the most severe diagnostic starting on each line
	for _, d := range diags {
		start, _ := d.Range()
		if l := t.LineOf(start); lineSeverity[l] == 0 || d.Severity < lineSeverity[l] {
			lineSeverity[l] = d.Severity
		}
	}
	// diagAt returns the most severe diagnostic over off, or 0.
	diagAt := func(off int) int {
		sev := 0
		for _, d := range diags {
			start, end := d.Range()
			if start > off {
				break
			}
			if off < max(end, start+1) && (sev == 0 || d.Severity < sev) {
				sev = d.Severity
			}
		}
		return sev
	}
	// The hunks starting on each line, and the one each line is in.
	starting, hunkOn := map[int][]*core.Hunk{}, map[int]*core.Hunk{}
	for i := range hunks {
		hk := &hunks[i]
		starting[hk.First] = append(starting[hk.First], hk)
		for l := max(hk.First, ed.Top); l <= hk.Last && l < ed.Top+h; l++ {
			hunkOn[l] = hk
		}
	}
	g := ed.Gutter() // a mark column, the line number and a space
	panel := ed.PanelRows()
	status := h - 1 - ed.MessageRows() // the status line's row, above the message area
	textH := status - panel            // rows for text, above the panel
	row, line := 0, ed.Top
	for row < textH {
		if line >= t.LineCount() {
			s.Put(0, row, "~", styleDim)
			row, line = row+1, line+1
			continue
		}
		skip := 0 // rows of this line's block scrolled past: notes above it, the line, then its diff
		if line == ed.Top {
			skip = ed.TopSub
		}
		k := 0 // rows of this line's block so far
		// visible reports whether to draw the block's next row.
		visible := func() bool {
			k++
			return k > skip && row < textH
		}
		for _, hk := range starting[line] {
			for _, n := range hk.Above {
				if visible() {
					drawHunkNote(s, row, g, n)
					row++
				}
			}
			for i, a := range hk.Removed { // a tweaked hunk's old lines
				dl := diffLine{mark: "-", text: a, segs: ed.Wrap(a), style: styleRemoved,
					cursor: line == curLine && i-len(hk.Removed) == diffRow}
				for j := range dl.segs {
					if visible() {
						drawDiffLine(s, row, w, g, dl, j)
						row++
					}
				}
			}
		}
		for _, n := range trailAbove[line] {
			if visible() {
				drawTrailRow(s, row, w, g, n)
				row++
			}
		}
		base, mark := styleText, " "
		hunk := hunkOn[line]
		switch {
		case hunk != nil && hunk.Removes:
			base, mark = styleRemoved, "-"
		case hunk != nil && hunk.Tweaked, hunk == nil && reviewed[line]:
			base, mark = styleAdded, "+"
		}
		start, end := t.LineStart(line), t.LineEnd(line)
		str := string(t.Slice(start, end))
		segs := ed.Wrap(str)
		for i, a := range segs {
			if !visible() {
				continue
			}
			if i == 0 {
				if sev := lineSeverity[line]; sev != 0 && mark == " " {
					s.Put(0, row, diagMark(sev), diagStyle(sev))
				} else if mark == " " && ranged[line] {
					s.Put(0, row, "│", styleAgentNote)
				} else if mark == " " && changed[line] {
					s.Put(0, row, "▏", styleDim)
				} else {
					s.Put(0, row, mark, base)
				}
				num := styleDim
				if line == curLine {
					num = styleText
				}
				putString(s, 1, row, fmt.Sprintf("%*d", g-2, line+1), num)
			}
			b := len(str)
			if i+1 < len(segs) {
				b = segs[i+1]
			}
			x := drawText(s, g, row, w, str[a:b], start+a, func(off int) tcell.Style {
				st := base
				switch {
				case off == cursor:
					st = styleCursor
				case off >= from && off < to:
					st = styleSel
				case inMatch(off):
					st = styleMatch
				default:
					if base == styleText {
						st = syn(off) // plain lines get syntax colours; diff lines keep theirs
					}
					if inSpans(related, off) {
						st = st.Background(styleRelated.GetBackground())
					}
				}
				if sev := diagAt(off); sev != 0 {
					st = underline(st, sev)
				}
				return st
			})
			if i == len(segs)-1 && end == cursor && x < w { // cursor on the newline or end of file
				s.Put(x, row, " ", styleCursor)
			}
			row++
		}
		if hunk != nil && line == hunk.Last {
			for i, a := range hunk.Added {
				dl := diffLine{mark: "+", text: a, segs: ed.Wrap(a), style: styleAdded,
					cursor: line == curLine && i+1 == diffRow,
					diags:  rowDiags(hunk.AddedDiags, i), related: rowSpans(hunk.Related, i)}
				for j := range dl.segs {
					if visible() {
						drawDiffLine(s, row, w, g, dl, j)
						row++
					}
				}
			}
			for _, n := range hunk.Notes {
				if visible() {
					drawHunkNote(s, row, g, n)
					row++
				}
			}
		}
		for _, n := range trailRows[line] {
			if visible() {
				drawTrailRow(s, row, w, g, n)
				row++
			}
		}
		line++
	}
	if panel > 0 {
		drawPanel(s, w, textH, panel, ed)
	}
	if ed.Splash != "" && ed.Buf.Path == "" && t.Len() == 0 {
		drawSplash(s, w, textH, ed.Splash)
	}
	drawStatus(s, ed, w, status)
	drawMessage(s, ed, w, status+1)
	if t := ed.ActiveToast(); t != nil {
		drawToast(s, w, t)
	}
	if ed.Menu != nil {
		drawMenu(s, w, status, ed.Menu, false)
	}
	if ed.Mode == core.Command {
		if m := ed.CommandHints(); m != nil {
			drawMenu(s, w, status, m, true) // by the command line it completes
		}
	}
	if ed.Picker != nil {
		drawPicker(s, w, h, ed.Picker)
	}
	if ed.Asking != nil {
		drawAsk(s, w, h, ed.Asking)
	}
}

// drawStatus draws the status line on row status.
func drawStatus(s Screen, ed *core.Editor, w, status int) {
	dirty := ""
	if ed.Buf.Dirty() {
		dirty = " [+]"
	}
	left, right := fitStatus(fmt.Sprintf(" %s  ", ed.Mode), ed.Buf.Name, dirty, statusRight(ed), w)
	fill(s, 0, status, w, styleStatus)
	putString(s, 0, status, left, styleStatus)
	x := w
	for _, sg := range right { // right to left
		x -= utf8.RuneCountInString(sg.text)
		putString(s, x, status, sg.text, sg.style)
		x -= 2
	}
}

// drawMessage draws the command line, or the message area from row msg.
func drawMessage(s Screen, ed *core.Editor, w, msg int) {
	switch {
	case ed.Mode == core.Command:
		putString(s, 0, msg, ":"+ed.Cmd, styleText)
	case ed.Mode == core.Search:
		putString(s, 0, msg, "/"+ed.Cmd, styleText)
	case ed.Msg != "":
		for i, l := range ed.MsgLines() {
			putString(s, 0, msg+i, l, styleText)
		}
	default:
		if ss := ed.Sessions(); len(ss) > 0 && ss[0].State == core.Waiting && ss[0].Note != "" {
			putString(s, 0, msg, core.HookAgent+": "+ss[0].Note, styleDim)
		}
		if info := ed.HunkInfo(); info != nil { // on a hunk's own lines, its info wins; on its proposed lines, their problems
			for i, l := range info {
				fill(s, 0, msg+i, w, styleText)
				putString(s, 0, msg+i, l, styleDim)
			}
		} else if d := ed.DiagAtCursor(); d != nil {
			fill(s, 0, msg, w, styleText)
			putString(s, 0, msg, d.Summary(), diagStyle(d.Severity))
		}
	}
}

// diffLine is a line of a hunk that isn't in the buffer.
type diffLine struct {
	mark, text string
	segs       []int // where its rows start, from Wrap
	style      tcell.Style
	cursor     bool             // the cursor is on it: drawn reversed
	diags      []core.AddedDiag // its problems, marked after mark and underlined
	related    [][2]int         // the columns of its related highlights
}

// drawDiffLine draws row j of dl.
func drawDiffLine(s Screen, row, w, g int, dl diffLine, j int) {
	st := dl.style
	if dl.cursor {
		st = st.Reverse(true)
	}
	fill(s, 0, row, w, st)
	if j == 0 {
		s.Put(0, row, dl.mark, st)
	}
	sevAt := func(col int) int {
		sev := 0
		for _, d := range dl.diags {
			if col >= d.Start && col < max(d.End, d.Start+1) && (sev == 0 || d.Severity < sev) {
				sev = d.Severity
			}
		}
		return sev
	}
	if len(dl.diags) > 0 && j == 0 {
		sev := dl.diags[0].Severity
		for _, d := range dl.diags[1:] {
			sev = min(sev, d.Severity)
		}
		s.Put(1, row, diagMark(sev), diagStyle(sev)) // the mark column holds the + already
	}
	from, to := dl.segs[j], len(dl.text)
	if j+1 < len(dl.segs) {
		to = dl.segs[j+1]
	}
	drawText(s, g, row, w, dl.text[from:to], from, func(col int) tcell.Style {
		st := st
		if !dl.cursor && inSpans(dl.related, col) {
			st = st.Background(styleRelated.GetBackground())
		}
		if sev := sevAt(col); sev != 0 {
			return underline(st, sev)
		}
		return st
	})
}

// inSpans reports whether off is in one of the sorted [start, end) ranges.
func inSpans(spans [][2]int, off int) bool {
	i := sort.Search(len(spans), func(i int) bool { return spans[i][1] > off })
	return i < len(spans) && spans[i][0] <= off
}

// drawTrailRow draws a row of the trail: a step's note, a reviewed hunk's old
// line, or a comment.
func drawTrailRow(s Screen, row, w, g int, n core.NoteLine) {
	mark, st := "┆", styleAgentNote
	switch {
	case n.Note:
		mark = "▸"
	case n.Removed:
		mark, st = "-", styleRemoved
	case n.GitHub:
		mark, st = "▌", styleGitHub
	case n.Mine:
		st = styleYourNote
	}
	s.Put(0, row, mark, st)
	drawText(s, g, row, w, n.Text, 0, style(st))
}

// rowSpans returns the columns of the spans on Added line row, sorted.
func rowSpans(ss []core.AddedSpan, row int) [][2]int {
	var out [][2]int
	for _, s := range ss {
		if s.Row == row {
			out = append(out, [2]int{s.Start, s.End})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i][0] < out[j][0] })
	return out
}

// rowDiags returns the problems on Added line row.
func rowDiags(ds []core.AddedDiag, row int) []core.AddedDiag {
	var out []core.AddedDiag
	for _, d := range ds {
		if d.Row == row {
			out = append(out, d)
		}
	}
	return out
}

// diagMark is the gutter mark for a line's most severe problem.
func diagMark(severity int) string {
	if severity <= lsp.Warning {
		return "●"
	}
	return "•"
}

// drawPanel draws the output panel's title on row y and the end of *out*
// on the rows below it, rows in all.
func drawPanel(s Screen, w, y, rows int, ed *core.Editor) {
	title := " *out*"
	if r := ed.OutInfo(); r != "" {
		title += "  " + r
	}
	keys := "space o open · esc hide "
	fill(s, 0, y, w, styleMenu)
	putString(s, 0, y, title, styleMenu.Bold(true))
	if kw := utf8.RuneCountInString(keys); len(title)+kw+2 <= w {
		putString(s, w-kw, y, keys, styleMenu)
	}
	t := ed.OutText()
	n := t.LineCount()
	if n > 1 && t.LineStart(n-1) == t.Len() {
		n-- // the empty line after the final newline
	}
	first := max(n-(rows-1), 0)
	syn := highlight(ed.OutLang(), t, first, rows-1)
	for i := first; i < n; i++ {
		start, end := t.LineStart(i), t.Len()
		if i+1 < t.LineCount() {
			end = t.LineStart(i+1) - 1
		}
		fill(s, 0, y+1+i-first, w, styleText)
		drawText(s, 1, y+1+i-first, w, string(t.Slice(start, end)), start, syn)
	}
}

// drawHunkNote draws a hunk's rationale or a comment in its review thread.
func drawHunkNote(s Screen, row, g int, n core.NoteLine) {
	mark, style := "┆", styleAgentNote
	switch {
	case n.Note:
		mark = "▸" // the proposal's rationale
	case n.Mine:
		style = styleYourNote
	}
	s.Put(0, row, mark, styleDim)
	putString(s, g, row, n.Text, style)
}

// diagSummary reads like "2 errors, 1 warning".
func diagSummary(errs, warns int) string {
	var parts []string
	for _, c := range []struct {
		n    int
		name string
	}{{errs, "error"}, {warns, "warning"}} {
		switch {
		case c.n == 1:
			parts = append(parts, "1 "+c.name)
		case c.n > 1:
			parts = append(parts, fmt.Sprintf("%d %ss", c.n, c.name))
		}
	}
	return strings.Join(parts, ", ")
}

// segment is a part of the status line.
type segment struct {
	text  string
	style tcell.Style
	short string // a shorter text for a narrow window; "" if there is none
	rank  int    // narrow windows drop the lowest first
}

// statusRight returns the status line's right side, from the right: the
// cursor, problems, pending hunks, questions, the env, the run going and
// the agent. What matters most when the window is narrow ranks highest:
// the agent's state and pending hunks.
func statusRight(ed *core.Editor) []segment {
	line, col := ed.Cursor()
	segs := []segment{{text: fmt.Sprintf("%d:%d ", line+1, col+1), style: styleStatus}}
	add := func(text, short string, rank int) {
		segs = append(segs, segment{text, styleStatus, short, rank})
	}
	if errs, warns := ed.Buf.DiagCounts(); errs+warns > 0 {
		add(diagSummary(errs, warns), fmt.Sprintf("%dE %dW", errs, warns), 3)
	}
	if n := ed.PendingCount(); n > 0 {
		pending := fmt.Sprintf("%d pending", n)
		short := pending
		if r, t := ed.HalfReviewed(); t > 0 {
			pending += fmt.Sprintf(", set %d/%d reviewed", r, t) // the rest may be needed to build
			short += fmt.Sprintf(", set %d/%d", r, t)
		}
		add(pending, short, 5)
	}
	if n := ed.QuestionCount(); n > 0 && ed.Asking == nil {
		noun := "questions"
		if n == 1 {
			noun = "question"
		}
		add(fmt.Sprintf("%d %s (:an)", n, noun), fmt.Sprintf("%d? :an", n), 4)
	}
	if env, confirm := ed.EnvName(); env != "" {
		st := styleEnv
		if confirm { // staging or prod: runs there ask first
			st = styleEnvConfirm
		}
		segs = append(segs, segment{" " + env + " ", st, "", 2})
	}
	if r := ed.RunTitle(); r != "" {
		add(spinner(ed.Now())+" "+r+" (C-c)", spinner(ed.Now())+" run", 1)
	}
	if a := agentStatus(ed); a != "" {
		short := strings.Replace(a, " "+core.HookAgent+" · ", " ", 1) // "◆ review"
		add(a, strings.Replace(short, " "+core.HookAgent, "", 1), 6)
	}
	return segs
}

// minName is how far fitStatus shortens the file name, in cells.
const minName = 12

// fitStatus fits the status line into w cells: mode is the left side's
// start, then the file name and dirty mark; right is from statusRight.
// While the two sides would meet, it uses short forms from the agent's end,
// then cuts the name from the front, then drops the lowest-ranked segments.
func fitStatus(mode, name, dirty string, right []segment, w int) (string, []segment) {
	right = slices.Clone(right)
	width := func(s string) int { return utf8.RuneCountInString(s) }
	fits := func() bool {
		need := width(mode) + width(name) + width(dirty) + 2 // two cells between the sides
		for _, sg := range right {
			need += width(sg.text) + 2
		}
		return need-2 <= w
	}
	for i := len(right) - 1; i >= 0 && !fits(); i-- {
		if right[i].short != "" {
			right[i].text = right[i].short
		}
	}
	for !fits() && width(name) > minName {
		r := []rune(name)
		name = "…" + string(r[len(r)-minName+1:])
	}
	for !fits() && len(right) > 0 {
		low := 0
		for i, sg := range right {
			if sg.rank < right[low].rank {
				low = i
			}
		}
		right = slices.Delete(right, low, low+1)
	}
	return mode + name + dirty, right
}

// spinnerFrames turn while something is going; a frame lasts spinnerTick.
var spinnerFrames = []rune("⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏")

const spinnerTick = 100 * time.Millisecond

func spinner(now time.Time) string {
	return string(spinnerFrames[now.UnixMilli()/spinnerTick.Milliseconds()%int64(len(spinnerFrames))])
}

// tickFor returns how often to redraw: often while a spinner turns.
func tickFor(ed *core.Editor) time.Duration {
	if animating(ed) {
		return spinnerTick
	}
	return time.Second
}

// animating reports whether the status line has a spinner turning.
func animating(ed *core.Editor) bool {
	if ed.RunTitle() != "" {
		return true
	}
	ss := ed.Sessions()
	return len(ss) > 0 && ss[0].State == core.Working && !ss[0].Awaiting(ed.Now())
}

// agentStatus describes the most recently active agent session for the
// status line, or "": a spinner while it works, then what it waits for.
func agentStatus(ed *core.Editor) string {
	ss := ed.Sessions()
	if len(ss) == 0 {
		return ""
	}
	s := ss[0]
	var out string
	switch {
	case s.Awaiting(ed.Now()):
		out = "◆ " + core.HookAgent + " · review"
	case s.State == core.Working:
		out = spinner(ed.Now()) + " " + core.HookAgent
	case s.State == core.Waiting:
		out = "● " + core.HookAgent + " · needs you"
	default:
		out = "○ " + core.HookAgent
	}
	if len(ss) > 1 {
		out += fmt.Sprintf(" +%d", len(ss)-1)
	}
	return out
}

// drawMenu draws a menu's key hints in a box ending just above row bottom, at
// the right edge or, if left is set, the left.
func drawMenu(s Screen, w, bottom int, m *core.Menu, left bool) {
	keyWidth := 0
	for _, it := range m.Items {
		keyWidth = max(keyWidth, len(it.Key))
	}
	width := len(m.Title) + 2
	for _, it := range m.Items {
		width = max(width, keyWidth+len(it.Desc)+4)
	}
	x, y := max(w-width-1, 0), max(bottom-len(m.Items)-1, 0)
	if left {
		x = 0
	}
	fill(s, x, y, width, styleMenu)
	putString(s, x+1, y, m.Title, styleMenu.Bold(true))
	for i, it := range m.Items {
		if y+1+i >= bottom {
			break
		}
		st, key := styleMenu, styleMenuKey
		if i+1 == m.Current {
			st, key = styleSel, styleSel.Bold(true)
		}
		fill(s, x, y+1+i, width, st)
		putString(s, x+1, y+1+i, it.Key, key)
		putString(s, x+3+keyWidth, y+1+i, it.Desc, st)
	}
}

// drawText draws str from column x until width, styling each character by its
// byte offset (str starts at off). It returns the column after the text.
func drawText(s Screen, x, row, width int, str string, off int, styleAt func(int) tcell.Style) int {
	col := 0 // column within the text, for tab stops
	for str != "" && x < width {
		style := styleAt(off)
		if str[0] == '\t' {
			n := core.TabWidth - col%core.TabWidth
			fill(s, x, row, min(n, width-x), style)
			str, off, x, col = str[1:], off+1, x+n, col+n
			continue
		}
		if control(str[0]) {
			s.Put(x, row, " ", style)
			str, off, x, col = str[1:], off+1, x+1, col+1
			continue
		}
		rest, cw := s.Put(x, row, str, style)
		if len(rest) == len(str) { // nothing consumed; skip a byte to make progress
			rest = str[1:]
		}
		off += len(str) - len(rest)
		str, x, col = rest, x+cw, col+cw
	}
	return x
}

// control reports whether c, a string's first byte, is a control character,
// drawn as a blank. tcell joins one to the character after it in a cell and
// writes both out, so a newline in a note would move the terminal's cursor
// mid-frame and scatter the rest of the screen.
func control(c byte) bool { return c < ' ' || c == 0x7f }

func fill(s Screen, x, y, n int, style tcell.Style) {
	for i := range n {
		s.Put(x+i, y, " ", style)
	}
}

func putString(s Screen, x, y int, str string, style tcell.Style) {
	for str != "" {
		if control(str[0]) {
			s.Put(x, y, " ", style)
			str, x = str[1:], x+1
			continue
		}
		rest, w := s.Put(x, y, str, style)
		if len(rest) == len(str) {
			rest = str[1:]
		}
		str, x = rest, x+w
	}
}
