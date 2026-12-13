package core

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// A review walks a change that has already landed, as a trail with a step for
// each hunk: uncommitted changes, else the last commit, or a revision or range.
// An agent sends one with show_review, naming the files and adding notes, or
// the user starts one with :review. A step sits on the new text, drawn as
// added, with its note and the lines it replaced above. Accepting a hunk
// leaves it; rejecting one puts the old text back in the working tree,
// whatever the change was, and tells the agent at once. Comments reach it the
// same way. The review finishes when every hunk is decided, or with :rf, and
// the agent gets a report.

const (
	maxReviewSteps = 500
	maxRemoved     = 12 // removed lines shown for a hunk
)

// diffHunk is a hunk of a diff, in terms of the new file.
type diffHunk struct {
	path    string
	line    int // 1-based: its first added line, or the one above what it removed
	lines   int // lines from there to its last added line; 0 if it adds none
	added   int
	patch   []string // original unified diff, including context between edits
	removed []string

	start    int      // 1-based: where the changed lines begin
	old, new []string // the changed lines, with the unchanged ones among them
	oldNoEOL bool     // the old text ended the file without a newline
	created  bool     // the diff creates the file
}

// hunkHeader matches "@@ -old[,n] +new[,n] @@".
var hunkHeader = regexp.MustCompile(`^@@ -\d+(?:,(\d+))? \+(\d+)(?:,(\d+))? @@`)

// parseDiff reads git's unified diff, made with --no-prefix, and also returns
// which files it deleted. Hunks are read by their line counts, because a
// removed "-- x" reads just like a file header.
func parseDiff(diff string) (hunks []diffHunk, deleted []string) {
	lines := strings.Split(diff, "\n")
	count := func(s string) int {
		if s == "" {
			return 1
		}
		n, _ := strconv.Atoi(s)
		return n
	}
	path, created := "", false
	header := ""
	for i := 0; i < len(lines); {
		l := lines[i]
		i++
		if names, ok := strings.CutPrefix(l, "diff --git "); ok {
			header = names
			path = ""
			continue
		}
		// Empty and binary deletions have no ---/+++ pair. With --no-prefix
		// the old and new names in a deletion header are identical, even with spaces.
		if strings.HasPrefix(l, "deleted file mode ") && header != "" {
			deleted = append(deleted, diffPath(header[:len(header)/2]))
			continue
		}
		if name, ok := strings.CutPrefix(l, "--- "); ok {
			created = diffPath(name) == "/dev/null"
			continue
		}
		if name, ok := strings.CutPrefix(l, "+++ "); ok {
			path = diffPath(name)
			if path == "/dev/null" {
				path = ""
			}
			continue
		}
		m := hunkHeader.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		oldLeft, newLeft := count(m[1]), count(m[3])
		at, _ := strconv.Atoi(m[2])
		if newLeft == 0 {
			at++ // git gives the line before an empty range
		}
		h := diffHunk{path: path, created: created}
		body := i
		firstAdd, lastAdd, removedAt := 0, 0, 0
		var between []string // unchanged lines since the last change
		changed := func() {
			if h.start == 0 {
				h.start = at
			}
			h.old, h.new = append(h.old, between...), append(h.new, between...)
			between = nil
		}
		for (oldLeft > 0 || newLeft > 0) && i < len(lines) {
			b := lines[i]
			i++
			switch {
			case strings.HasPrefix(b, "-"):
				if removedAt == 0 {
					removedAt = at
				}
				changed()
				h.removed = append(h.removed, b[1:])
				h.old = append(h.old, b[1:])
				oldLeft--
			case strings.HasPrefix(b, "+"):
				if firstAdd == 0 {
					firstAdd = at
				}
				changed()
				lastAdd = at
				h.added++
				h.new = append(h.new, b[1:])
				at++
				newLeft--
			case strings.HasPrefix(b, `\`): // no newline at end of file
				h.oldNoEOL = h.oldNoEOL || strings.HasPrefix(lines[i-2], "-") || strings.HasPrefix(lines[i-2], " ")
			default:
				between = append(between, strings.TrimPrefix(b, " "))
				at++
				oldLeft--
				newLeft--
			}
		}
		if i < len(lines) && strings.HasPrefix(lines[i], "\\") {
			i++
		}
		h.patch = lines[body:i:i]
		if firstAdd > 0 {
			h.line, h.lines = firstAdd, lastAdd-firstAdd+1
		} else {
			h.line = max(removedAt-1, 1)
		}
		if path != "" {
			hunks = append(hunks, h)
		}
	}
	return hunks, deleted
}

// diffPath reads a path from a "+++" line: git ends one holding spaces with a
// tab, and quotes one holding tabs, quotes or newlines.
func diffPath(s string) string {
	s = strings.TrimRight(s, "\t")
	if strings.HasPrefix(s, `"`) {
		if u, err := strconv.Unquote(s); err == nil {
			return u
		}
	}
	return s
}

// gitDiff returns the arguments that make git cmd print a diff of rev for
// parseDiff.
func gitDiff(rev string, cmd ...string) []string {
	args := append([]string{"-c", "core.quotePath=false"}, cmd...)
	return append(args, "-U0", "--inter-hunk-context=3", "--no-color", "--no-ext-diff", "--no-textconv",
		"--no-prefix", "--relative", rev, "--")
}

// git runs git in dir without a terminal to prompt on, returning its trimmed
// stdout.
func git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	var out, errBuf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errBuf
	if err := cmd.Run(); err != nil {
		if msg := strings.TrimSpace(errBuf.String()); msg != "" {
			return "", errors.New(msg)
		}
		return "", err
	}
	return strings.TrimRight(out.String(), "\r\n"), nil
}

// revDiff returns the diff of rev: a range, or one commit against its first
// parent.
func revDiff(root, rev string) (string, error) {
	if strings.Contains(rev, "..") {
		return git(root, gitDiff(rev, "diff")...)
	}
	return git(root, gitDiff(rev, "show", "--format=", "--diff-merges=first-parent")...)
}

// reviewScope says what a review covers.
type reviewScope struct {
	Agent, Title string
	Rev          string      // "" for uncommitted changes, or the last commit if there are none
	Paths        []string    // absolute files or directories; none for all
	Notes        []StepInput // notes for the hunks holding these lines or overlapping these ranges
}

func (r *reviewScope) covers(path string) bool {
	return len(r.Paths) == 0 || slices.ContainsFunc(r.Paths, func(p string) bool {
		return path == p || strings.HasPrefix(path, p+string(filepath.Separator))
	})
}

// noteFor returns the notes for hunk h of the file at path, and marks them
// used: those on a line of the hunk, or on a range overlapping it.
func (r *reviewScope) noteFor(path string, h diffHunk, used map[int]bool) (note, group, title string, order int) {
	order = len(r.Notes)
	var notes []string
	for i, n := range r.Notes {
		if n.Context {
			continue
		}
		lo, hi := n.Line, max(n.End, n.Line)
		if n.Path == path && (lo <= h.line && h.line <= hi || h.start <= hi && lo < h.start+len(h.new)) {
			order = min(order, i)
			if n.Note != "" {
				notes = append(notes, n.Note)
			}
			if group == "" {
				group = oneLine(n.Group)
			}
			if title == "" {
				title = oneLine(n.Title)
			}
			used[i] = true
		}
	}
	return strings.Join(notes, "; "), group, title, order
}

// reviewDiffOf returns the diff of r.Rev and a title for it.
func (e *Editor) reviewDiffOf(r *reviewScope) (diff, title string, err error) {
	rev, title := r.Rev, r.Rev
	if rev == "" {
		title = "uncommitted changes"
		if diff, err = git(e.Root, gitDiff("HEAD", "diff")...); err != nil {
			return "", "", errors.New("no commits to compare with")
		}
		if diff != "" {
			return diff, title, nil
		}
		rev = "HEAD"
	}
	if diff, err = revDiff(e.Root, rev); err != nil {
		return "", "", errors.New("git can't show " + rev)
	}
	if s, err := git(e.Root, "log", "-1", "--format=%h %s", rev, "--"); err == nil && s != "" && !strings.Contains(rev, "..") {
		title = s
	}
	return diff, title, nil
}

// buildReview makes the trail for r, without showing it. unmatched counts notes for no hunk.
func (e *Editor) buildReview(r *reviewScope) (t *Trail, unmatched int, err error) {
	switch {
	case e.Root == "":
		return nil, 0, errors.New("no project")
	case strings.HasPrefix(r.Rev, "-"):
		return nil, 0, errors.New(r.Rev + " isn't a revision")
	}
	diff, title, err := e.reviewDiffOf(r)
	if err != nil {
		return nil, 0, err
	}
	hunks, deleted := parseDiff(diff)
	var omitted []string
	countFiles := func(paths []string, kind string) {
		count := 0
		for _, name := range paths {
			if name != "" && r.covers(filepath.Join(e.Root, name)) {
				count++
			}
		}
		if count > 0 {
			omitted = append(omitted, plural(count, kind+" file"))
		}
	}
	if r.Rev == "" {
		names, err := git(e.Root, "ls-files", "--others", "--exclude-standard", "-z", "--")
		if err != nil {
			return nil, 0, err
		}
		countFiles(strings.Split(names, "\x00"), "untracked")
	}
	countFiles(deleted, "deleted")
	var steps []StepInput
	var kept []diffHunk
	var order []int
	mixed := false
	used := map[int]bool{}
	missing, over := 0, 0
	for _, h := range hunks {
		path := filepath.Join(e.Root, h.path)
		if !r.covers(path) {
			continue
		}
		if _, err := os.Stat(path); err != nil && e.Find(path) == nil {
			missing++
			continue
		}
		if len(steps) == maxReviewSteps {
			over++
			continue
		}
		note := fmt.Sprintf("+%d -%d", h.added, len(h.removed))
		n, group, label, rank := r.noteFor(path, h, used)
		order = append(order, rank)
		mixed = mixed || group != ""
		if n != "" {
			note += ": " + n
		}
		steps = append(steps, StepInput{Path: path, Line: h.line, Note: note, Group: group, Title: label})
		kept = append(kept, h)
	}
	if missing > 0 {
		omitted = append(omitted, plural(missing, "hunk")+" with no file")
	}
	if over > 0 {
		omitted = append(omitted, plural(over, "extra hunk"))
	}
	if len(steps) == 0 {
		if len(omitted) > 0 {
			return nil, 0, fmt.Errorf("nothing to review in %s but %s", title, strings.Join(omitted, ", "))
		}
		return nil, 0, errors.New("nothing to review in " + title)
	}
	for i, n := range r.Notes {
		if n.Context {
			if len(steps) >= maxReviewSteps {
				return nil, 0, fmt.Errorf("too many steps including context (limit %d)", maxReviewSteps)
			}
			if _, err := os.Stat(n.Path); err != nil && e.Find(n.Path) == nil {
				return nil, 0, fmt.Errorf("context: %w", err)
			}
			mixed = true
			order = append(order, i)
			steps = append(steps, n)
			used[i] = true
		}
	}
	if r.Title != "" {
		title = r.Title
	}
	if t, err = e.newTrail(r.Agent, title, steps); err != nil {
		return nil, 0, err
	}
	t.hunks = len(kept)
	s := e.Caller()
	if ss := e.Sessions(); s == nil && len(ss) > 0 {
		s = ss[0]
	}
	if s != nil {
		t.Session = s.ID
	}
	for i, s := range t.Steps[:t.hunks] {
		h := kept[i]
		s.Patch = h.patch
		s.Lines, s.Removed = h.lines, h.removed
		s.Offset, s.Old, s.New, s.OldNoEOL, s.Created = h.start-h.line, h.old, h.new, h.oldNoEOL, h.created
		if n := len(s.Removed) - maxRemoved; n > 0 {
			s.Removed = append(s.Removed[:maxRemoved:maxRemoved], fmt.Sprintf("… %d more", n))
		}
	}
	// Keep legacy reviews in Git order. A structured walkthrough follows
	// the first matching note, with every unannotated hunk still present.
	if mixed {
		slices.SortStableFunc(t.Steps, func(a, b *Step) int { return order[a.N-1] - order[b.N-1] })
		for i, s := range t.Steps {
			s.N = i + 1
		}
	}
	if len(omitted) > 0 {
		t.Omitted = strings.Join(omitted, ", ") + " not shown"
	}
	return t, len(r.Notes) - len(used), nil
}

func (t *Trail) reviewSummary() string {
	summary := plural(t.hunks, "hunk")
	if t.Omitted != "" {
		summary += " · " + t.Omitted
	}
	return summary
}

// review starts the user's own review of rev (:review).
func (e *Editor) review(rev string) {
	e.confirmTrail(func(e *Editor) { e.startReview(rev) })
}

func (e *Editor) startReview(rev string) {
	t, _, err := e.buildReview(&reviewScope{Agent: DefaultAgent, Rev: rev})
	if err != nil {
		e.Msg = "review: " + err.Error()
		return
	}
	e.setTrail(t)
	e.goToStep(0)
	e.Msg = fmt.Sprintf("%s: %s (]s to walk it, + - # on a hunk)", t.Title, t.reviewSummary())
}

// ShowReview sends the user a review from an agent and, unless they're busy
// typing or picking, takes them to its first hunk. It returns the number of
// hunks and of notes that matched none.
func (e *Editor) ShowReview(agent, title, rev string, paths []string, notes []StepInput) (int, int, error) {
	if why := e.trailBusy(); why != "" {
		return 0, 0, fmt.Errorf("%s. Collect comments with await_review and wait for the user", why)
	}
	t, unmatched, err := e.buildReview(&reviewScope{Agent: agent, Title: title, Rev: rev, Paths: paths, Notes: notes})
	if err != nil {
		return 0, 0, err
	}
	e.setTrail(t)
	e.notify(agent, fmt.Sprintf("sent a review: %s, %s (]s to walk it)", t.Title, t.reviewSummary()))
	if e.idle() {
		e.goToStep(0)
		e.scroll()
	}
	return t.hunks, unmatched, nil
}

// ReviewLines returns the lines of the visible buffer that undecided review
// hunks added, drawn as added text.
func (e *Editor) ReviewLines() map[int]bool {
	if e.trail == nil || e.trail.hunks == 0 {
		return nil
	}
	lines := map[int]bool{}
	for _, s := range e.trail.Steps {
		if s.Buf == e.Buf {
			for l := s.Line(); l < s.Line()+s.Lines; l++ {
				lines[l] = true
			}
		}
	}
	return lines
}

// reviewHunk accepts or rejects the review's hunk under the cursor.
func (e *Editor) reviewHunk(accept bool, reason string) {
	s := e.reviewStep()
	if s == nil {
		e.Msg = "no review hunk on this line"
		return
	}
	e.decideStep(s, accept, reason)
}

// startReject opens the command line on ":hr " for the review hunk under the
// cursor: enter rejects it, with whatever was typed as the reason.
func (e *Editor) startReject() {
	if e.reviewStep() == nil {
		e.Msg = "no review hunk on this line"
		return
	}
	e.Mode, e.Cmd = Command, "hr "
}

// reviewStep returns the review's hunk under the cursor, or nil.
func (e *Editor) reviewStep() *Step {
	if e.trail == nil || e.trail.hunks == 0 {
		return nil
	}
	s := e.stepAtCursor()
	if s != nil && !s.IsHunk() {
		return nil
	}
	return s
}

// decideStep accepts or rejects a review's hunk and goes to the next open one.
func (e *Editor) decideStep(s *Step, accept bool, reason string) {
	if !e.recordVerdict(s, accept, reason) {
		return
	}
	t := e.trail
	msg := e.Msg
	if next := t.nextPending(s); next != nil {
		e.goToStep(next.N - 1)
		e.Msg = msg
		return
	}
	e.finishReview("")
	e.Msg = msg + "; " + e.Msg
}

func (t *Trail) nextPending(s *Step) *Step {
	for i := range t.Steps {
		n := t.Steps[(s.N+i)%len(t.Steps)]
		if n.IsHunk() && n.Verdict == "" {
			return n
		}
	}
	return nil
}

// recordVerdict changes only the chosen hunk. The caller owns navigation.
func (e *Editor) recordVerdict(s *Step, accept bool, reason string) bool {
	t := e.trail
	switch {
	case !s.IsHunk():
		e.Msg = "no change on this step"
		return false
	case t.finished:
		e.Msg = "this review is finished"
		return false
	case s.Verdict != "":
		e.Msg = fmt.Sprintf("hunk %d is already %s", s.N, s.Verdict)
		return false
	}
	s.Lines = 0
	if accept {
		s.Verdict = Accepted
		e.Msg = fmt.Sprintf("accepted hunk %d", s.N)
	} else {
		s.Verdict, s.Reason = Rejected, reason
		s.Reverted = e.revertHunk(s)
		tell := "I rejected this hunk and the old text is back"
		e.Msg = fmt.Sprintf("rejected hunk %d and put the old text back", s.N)
		if s.Reverted {
			s.Removed = nil
		} else {
			tell = "I rejected this hunk, but it has changed since, so it's still in place"
			e.Msg = fmt.Sprintf("rejected hunk %d, but it has changed since, so it stays", s.N)
		}
		if reason != "" {
			tell += ": " + reason
		}
		s.Thread = append(s.Thread, Comment{Author: You, Text: tell})
	}
	return true
}

// revertHunk puts s's old lines back in place of its new ones, if those are
// still there, saving the file unless it has unsaved changes.
func (e *Editor) revertHunk(s *Step) bool {
	b := s.Buf
	e.refresh(b)
	t := b.Text
	lineStart := func(l int) int {
		if l >= t.LineCount() {
			return t.Len()
		}
		return t.LineStart(l)
	}
	first := s.Line() + s.Offset
	if first < 0 {
		return false
	}
	start, end := lineStart(first), lineStart(first+len(s.New))
	region := string(t.Slice(start, end))
	if strings.TrimSuffix(region, "\n") != strings.Join(s.New, "\n") {
		return false
	}
	old := strings.Join(s.Old, "\n")
	if len(s.Old) > 0 && !s.OldNoEOL {
		old += "\n"
	}
	if len(s.Old) > 0 && start == t.Len() && start > 0 && t.Slice(start-1, start)[0] != '\n' {
		old = "\n" + old // after a last line with no newline
	}
	dirty := b.Dirty()
	e.checkpointBuf(b)
	e.moveCursor(b, b.Replace(start, end, []byte(old)))
	switch {
	case dirty:
	case b.Text.Len() == 0 && s.Created:
		b.synced(nil, false)
		return os.Remove(b.Path) == nil
	default:
		return b.Save() == nil
	}
	return true
}

// finishReview ends the review, leaving undecided hunks as they are, with an
// optional word for the agent (:rf).
func (e *Editor) finishReview(summary string) {
	t := e.trail
	switch {
	case t == nil || t.hunks == 0:
		e.Msg = "no review to finish"
		return
	case t.finished:
		e.Msg = "this review is finished"
		return
	}
	t.finished, t.summary = true, summary
	e.Msg = "finished the review: " + t.tally()
}

// tally counts the review's hunks by verdict.
func (t *Trail) tally() string {
	a, r := 0, 0
	for _, s := range t.Steps {
		switch s.Verdict {
		case Accepted:
			a++
		case Rejected:
			r++
		}
	}
	return fmt.Sprintf("%d %s, %d %s, %d not reviewed", a, Accepted, r, Rejected, t.hunks-a-r)
}

// report is what the agent is told when the review finishes.
func (t *Trail) report(e *Editor) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "The user finished the review of %s: %s.\n", t.Title, t.tally())
	for _, s := range t.Steps {
		if s.Verdict != Rejected {
			continue
		}
		fmt.Fprintf(&sb, "  %s %s:%d", Rejected, e.relName(s.Buf), s.Line()+1)
		if !s.Reverted {
			sb.WriteString(" (changed since, so still in place)")
		}
		if s.Reason != "" {
			sb.WriteString(": " + s.Reason)
		}
		sb.WriteString("\n")
	}
	if t.summary != "" {
		sb.WriteString("They said: " + t.summary + "\n")
	}
	return sb.String()
}
