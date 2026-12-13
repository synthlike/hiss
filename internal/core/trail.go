package core

import (
	"fmt"
	"strings"
)

// Trail is an ordered walk through anchored code locations and Git hunks.
// The list, map and inline discussions all refer to the same step numbers.
type Trail struct {
	view                  trailView
	Agent, Session, Title string
	Steps                 []*Step
	hunks                 int    // number of steps carrying a diff
	Omitted               string // files or hunks left out of a review
	current               int    // index of the step last visited, -1 before the first
	finished, told        bool   // the review is over; the agent has its report
	summary               string
}

// Step is one stop on a trail.
type Step struct {
	Title, Subtitle string
	N               int // 1-based position in the trail
	Buf             *Buffer
	at              *anchor // start of the step's line
	end             *anchor // end of a range's last line; nil for one line
	Note            string
	Thread          []Comment
	Question        bool // a user question outside the original steps

	// In a review:
	Group    string
	Patch    []string // original diff, retained even after a verdict
	Lines    int      // the lines of new text from the step's line
	Removed  []string // the lines they replaced, as drawn
	Offset   int      // where the changed lines start, from the step's line
	Old, New []string // the changed lines before and after
	OldNoEOL bool     // the old text ended the file without a newline
	Created  bool     // the change created the file
	Verdict  Status   // Accepted, Rejected or ""
	Reason   string   // why it was rejected
	Reverted bool     // rejecting it put the old text back
}

// IsHunk reports whether this stop carries a Git change to decide.
func (s *Step) IsHunk() bool { return s.Patch != nil }

// StepInput is a step as an agent describes it.
type StepInput struct {
	Context                     bool   // review note referring to unchanged code
	Group                       string // optional review map group
	ID, Parent, Title, Subtitle string
	Path                        string // absolute
	Line                        int    // 1-based
	End                         int    // 1-based last line of a range; 0 for just Line
	Note                        string
}

// Line returns the step's current 0-based line.
func (s *Step) Line() int { return s.Buf.Text.LineOf(s.at.off) }

// Last returns the step's current last 0-based line: the end of its range or
// of a review's added lines, or its line.
func (s *Step) Last() int {
	l := s.Line()
	last := l + max(s.Lines, 1) - 1
	if s.end != nil {
		last = max(last, s.Buf.Text.LineOf(s.end.off))
	}
	return last
}

// ranged reports whether the step points at more than one line of the trail's
// own (not a review's added lines).
func (s *Step) ranged() bool { return s.end != nil && s.Last() > s.Line() }

// ShowTrail replaces the current trail with one from an agent and, unless
// the user is busy typing or picking, takes them to its first step.
func (e *Editor) ShowTrail(agent, title string, steps []StepInput) error {
	if why := e.trailBusy(); why != "" {
		return fmt.Errorf("%s. Collect comments with await_review and wait for the user", why)
	}
	var view trailView
	if err := view.build(steps); err != nil {
		return err
	}
	t, err := e.newTrail(agent, title, steps)
	if err != nil {
		return err
	}
	t.view = view
	if s := e.Caller(); s != nil {
		t.Session = s.ID
	}
	e.setTrail(t)
	e.notify(agent, fmt.Sprintf("shared a trail: %s, %s (]s to walk it)", title, plural(len(steps), "step")))
	if e.idle() && len(t.Steps) > 0 {
		e.goToStep(0)
		e.scroll()
	}
	return nil
}

// newTrail builds a trail, opening the files it visits in the background.
func (e *Editor) newTrail(agent, title string, steps []StepInput) (*Trail, error) {
	t := &Trail{Agent: agent, Title: title, current: -1}

	for i, in := range steps {
		b, err := e.OpenBuffer(in.Path)
		if err != nil {
			t.release()
			return nil, err
		}
		line := min(max(in.Line-1, 0), b.Text.LineCount()-1)
		s := &Step{N: i + 1, Buf: b, at: b.anchor(b.Text.LineStart(line)), Note: in.Note, Title: oneLine(in.Title), Subtitle: oneLine(in.Subtitle), Group: oneLine(in.Group)}
		last := b.Text.LineCount() - 1
		if last > 0 && b.Text.LineStart(last) == b.Text.Len() {
			last-- // not the empty line after a final newline
		}
		if end := min(in.End-1, last); end > line {
			s.end = b.anchor(b.Text.LineEnd(end))
		}
		t.Steps = append(t.Steps, s)
	}
	return t, nil
}

func (e *Editor) setTrail(t *Trail) {
	if e.trail != nil {
		e.trail.release()
	}
	if e.Picker != nil && e.Picker.trail != nil {
		e.Picker = nil
	}
	e.trail = t
}

func (t *Trail) release() {
	for _, s := range t.Steps {
		s.Buf.release(s.at)
		if s.end != nil {
			s.Buf.release(s.end)
		}
	}
}

func (e *Editor) trailBusy() string {
	t := e.trail
	if t == nil {
		return ""
	}
	if t.hunks > 0 && !t.finished {
		return "unfinished review"
	}
	for _, s := range t.Steps {
		for _, c := range s.Thread {
			if c.Author == You && !c.delivered {
				return "pending comments"
			}
		}
	}
	return ""
}

func (e *Editor) confirmTrail(action func(*Editor)) {
	if why := e.trailBusy(); why != "" {
		e.Menu = &Menu{Title: "discard trail with " + why + "?", Items: []MenuItem{{"y", "discard", action}}}
		return
	}
	action(e)
}

func (e *Editor) clearTrail() {
	e.confirmTrail(func(e *Editor) { e.setTrail(nil); e.Msg = "cleared the trail" })
}

// TrailNotes returns the rows drawn above and below lines of the visible
// buffer for the trail: each step's note, removed lines, and comment thread.
// A step on a range of lines, and an undecided review hunk that adds lines,
// has its note (and the hunk its old lines) above it, and its thread under
// its last line.
func (e *Editor) TrailNotes() (above, below map[int][]NoteLine) {
	return e.trailRows()
}

// TrailRows returns the rows drawn under lines of the visible buffer.
func (e *Editor) TrailRows() map[int][]NoteLine {
	_, below := e.trailRows()
	return below
}

// TrailAbove returns the rows drawn above lines of the visible buffer.
func (e *Editor) TrailAbove() map[int][]NoteLine {
	above, _ := e.trailRows()
	return above
}

func (e *Editor) trailRows() (above, below map[int][]NoteLine) {
	rows := map[int][]NoteLine{}
	above = map[int][]NoteLine{}
	var steps []*Step
	if e.trail != nil {
		steps = e.trail.Steps
	}
	for _, s := range steps {
		if s.Buf != e.Buf {
			continue
		}
		l, note := s.Line(), s.Note
		if s.Verdict != "" {
			note += " · " + string(s.Verdict)
		}
		head := rows
		if s.Lines > 0 || s.ranged() {
			head = above
		}
		for _, t := range labeledLines(fmt.Sprintf("%d.", s.N), note, e.TextWidth()) {
			head[l] = append(head[l], NoteLine{Note: true, Text: t})
		}
		for _, r := range s.Removed {
			head[l] = append(head[l], NoteLine{Removed: true, Text: r})
		}
		if th := threadLines(s.Thread, e.TextWidth()); len(th) > 0 {
			rows[s.Last()] = append(rows[s.Last()], th...)
		}
	}
	if len(rows) == 0 {
		rows = nil
	}
	if len(above) == 0 {
		above = nil
	}
	return above, rows
}

func (e *Editor) openTrailPicker() {
	t := e.trail
	if t == nil {
		e.Msg = "no trail shared yet"
		return
	}
	p := &Picker{Title: t.Agent + ": " + t.Title}

	if t.Omitted != "" {
		p.Title += " · " + t.Omitted
	}
	for i, s := range t.Steps {
		detail := oneLine(s.Note)
		if s.Title != "" {
			detail = oneLine(s.Title + "  " + detail)
		}
		loc := e.relName(s.Buf) + ":" + s.lines()
		p.Items = append(p.Items, PickItem{
			Label: fmt.Sprintf("%d. %s", s.N, loc), Detail: detail,
			step: i, location: loc,
			Run: func(e *Editor) { e.goToStep(i) },
		})
	}
	if len(t.Steps) > 0 {
		p.trail = t
		p.Selected = t.view.selected
	}
	e.Picker = p
}

// stepTrail visits the next (dir 1) or previous (dir -1) step, wrapping around.
func (e *Editor) stepTrail(dir int) {
	t := e.trail
	if t == nil || len(t.Steps) == 0 {
		e.Msg = "no trail shared yet"
		return
	}
	n, i := len(t.Steps), t.current+dir
	if t.current < 0 && dir < 0 {
		i = n - 1
	}
	e.goToStep((i%n + n) % n)
}

func (e *Editor) goToStep(i int) {
	t := e.trail
	t.current = i
	t.view.selected = i
	s := t.Steps[i]
	e.pushJump()
	e.SwitchTo(s.Buf)
	line := s.Line()
	e.setHead(s.Buf.Text.LineStart(line))
	e.showLines(line, s.Last())
	e.Msg = fmt.Sprintf("step %d/%d: %s", s.N, len(t.Steps), oneLine(s.Note))
	if s.IsHunk() && !t.finished && s.Verdict == "" {
		e.Msg += " (+ accept · - reject · # comment)"
	}
}

// lines names the step's 1-based line, or its range of lines.
func (s *Step) lines() string {
	if s.ranged() {
		return fmt.Sprintf("%d-%d", s.Line()+1, s.Last()+1)
	}
	return fmt.Sprint(s.Line() + 1)
}

// TrailLines returns the lines of the visible buffer inside trail steps that
// cover a range, for the gutter.
func (e *Editor) TrailLines() map[int]bool {
	if e.trail == nil {
		return nil
	}
	lines := map[int]bool{}
	for _, s := range e.trail.Steps {
		if s.Buf == e.Buf && s.ranged() {
			for l := s.Line(); l <= s.Last(); l++ {
				lines[l] = true
			}
		}
	}
	return lines
}

// oneLine joins a note's lines and paragraphs, for places with room for one
// line (the message area wraps it, up to its few rows).
func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// toastRows is the height of the toast in the top-right corner.
const toastRows = 2

// showLines scrolls lines first..last, with the rows drawn around them, to
// the middle of the screen, clear of the toast when there is room. A block
// taller than the screen starts a quarter of the way down instead.
func (e *Editor) showLines(first, last int) {
	_, block := e.lineRows()
	rows := 0
	for l := first; l <= last; l++ {
		rows += block(l)
	}
	room := max((e.Height-rows)/2, min(toastRows, e.Height-rows))
	if rows > e.Height {
		room = e.Height / 4
	}
	e.Top, e.TopSub = first, 0
	for e.Top > 0 && block(e.Top-1) <= room {
		e.Top--
		room -= block(e.Top)
	}
}

// relName names a buffer relative to the project root when it's inside it.
func (e *Editor) relName(b *Buffer) string {
	if rel, ok := e.underRoot(b.Path); ok {
		return rel
	}
	return b.Name
}

func (e *Editor) stepAtCursor() *Step {
	if e.trail == nil {
		return nil
	}
	l := e.line()
	// A context range can overlap a hunk. Prefer the step we just opened.
	if i := e.trail.current; i >= 0 && i < len(e.trail.Steps) {
		s := e.trail.Steps[i]
		if s.Buf == e.Buf && s.Line() <= l && l <= s.Last() {
			return s
		}
	}
	for _, s := range e.trail.Steps {
		if s.Buf == e.Buf && s.Line() <= l && l <= s.Last() {
			return s
		}
	}
	return nil
}

// ReplyStep adds an agent's answer to a trail step's thread.
func (e *Editor) ReplyStep(agent string, n int, text string) error {
	if e.trail == nil || n < 1 || n > len(e.trail.Steps) {
		return fmt.Errorf("no trail step %d", n)
	}
	if strings.TrimSpace(text) == "" {
		return fmt.Errorf("empty reply")
	}
	s := e.trail.Steps[n-1]
	s.Thread = append(s.Thread, Comment{Author: agent, Text: text})
	e.notify(agent, fmt.Sprintf("replied on step %d: %s", n, text))
	return nil
}

// News is what await_review hands an agent: the user's new comments on what
// it shared and how a review ended, and what of its own is on screen.
type News struct {
	Comments []Delivery
	Showing  string // "trail" or "review"; "" when nothing the agent shared is shown
	Finished bool   // the review is over
}

// TakeNews returns the calling session's news and marks it delivered. A
// trail or review with no session (a hand-started :rv with no agent yet, or
// an agent without sessions) counts as the caller's.
func (e *Editor) TakeNews() News {
	id := ""
	if s := e.Caller(); s != nil {
		id = s.ID
	}
	var n News
	t := e.trail
	if t == nil || t.Session != "" && t.Session != id {
		return n
	}
	if t.Session == "" {
		t.Session = id // its comments go to this agent from now on
	}
	n.Comments, n.Showing = e.trailDeliveries(), "trail"
	if t.hunks > 0 {
		n.Showing, n.Finished = "review", t.finished
	}
	return n
}

// trailDeliveries returns the trail's undelivered comments, then a finished
// review's report, and marks them delivered.
func (e *Editor) trailDeliveries() []Delivery {
	t := e.trail
	var out []Delivery
	for _, s := range t.Steps {
		for i := range s.Thread {
			if c := &s.Thread[i]; c.Author == You && !c.delivered {
				c.delivered = true
				d := Delivery{Step: s, Text: c.Text}
				if t.hunks > 0 && !s.Question {
					d.Review = t.Title
				}
				out = append(out, d)
			}
		}
	}
	if t.finished && !t.told {
		t.told = true
		out = append(out, Delivery{Review: t.Title, Report: t.report(e)})
	}
	return out
}

// Trail returns the trail being shown, or nil.
func (e *Editor) Trail() *Trail { return e.trail }
