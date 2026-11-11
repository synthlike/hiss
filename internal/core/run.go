package core

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/synthlike/hiss/internal/syntax"
	"github.com/synthlike/hiss/internal/text"
)

// Enter in normal mode runs the thing under the cursor: what a rule in
// .hissrun says (see rules.go), or else the Go or Foundry test it's in. The
// command runs on a worker goroutine, and its output streams into the *out*
// buffer, where Enter on a file:line goes there. One run at a time; C-c
// cancels it and :rerun repeats the last. The cursor stays put: the end of
// *out* shows in a panel below the text until esc, and space o opens *out*
// itself.

// outName names the buffer runs write to.
const outName = "*out*"

// run is a command Enter or :rerun starts.
type run struct {
	title   string   // what the status line calls it, such as the test's name
	dir     string   // working directory
	argv    []string // the command
	env     []string // added to hiss's environment
	stdin   string
	show    string       // the command as *out* shows it; set from argv if ""
	warnDir string       // say if files here have changes that aren't on disk; "" not to
	warnAll bool         // and in the directories below it
	share   bool         // the agent may see the output
	what    string       // what the history calls it: the file, or the test
	pin     string       // the env it always runs in; "" for the active one
	envName string       // the env it last ran in; "" with none
	output  *syntax.Lang // what its output is, for highlighting; nil to guess

	proposal *Proposal // the run proposal it's running, if it is one

	into    *anchor // output = below: where in intoBuf the output goes, until it finishes
	intoBuf *Buffer

	then    *regexp.Regexp // then = <regexp>: run the line above thenAt it matches, once this succeeds
	thenAt  *anchor        // the input's line in thenBuf, until it finishes
	thenBuf *Buffer
}

type runState struct {
	last   *run
	going  *run
	cancel context.CancelFunc // stops going
	start  time.Time
	out    *Buffer
	header int  // bytes of *out* before the output
	panel  bool // show the end of *out* below the text

	report *RunReport     // the latest shared run
	told   map[string]int // the Seq of the report each session was given

	history []pastRun // finished runs, the newest last
	at      int       // the one *out* shows; len(history) while one is going

	proposal *Proposal // the accepted proposal the next run starts for

	env    string // the env :env picked; "" for the first
	envs   []env  // as the rules file last said
	loaded bool   // envs is up to date
}

// RunReport is a finished shared run, handed to each agent session once
// with the user's next prompt or the agent's next tool call.
type RunReport struct {
	Seq     int
	Title   string
	Env     string // the environment it ran in, or ""
	Command string
	Status  string // "ok", "exit status 1", "cancelled", …
	Took    time.Duration
	Tail    string // the output's last lines
}

// reportLines is how much output a report carries.
const reportLines = 20

// testFunc matches the line a test, fuzz test or example starts on.
var testFunc = regexp.MustCompile(`^func ((?:Test|Fuzz|Example)\w*)\(`)

func (e *Editor) runAtCursor() {
	if e.Buf == e.runs.out {
		e.openOutputLocation()
		return
	}
	c, err := e.loadRunConfig()
	if err != nil {
		e.Msg = err.Error()
		return
	}
	if e.runByRule(c.rules) {
		return
	}
	if strings.HasSuffix(e.Buf.Path, ".t.sol") {
		e.runForgeTest(c)
		return
	}
	if !strings.HasSuffix(e.Buf.Path, "_test.go") {
		e.Msg = "nothing to run here"
		return
	}
	name := e.enclosingTest()
	if name == "" {
		e.Msg = "not in a test function"
		return
	}
	if sub := e.subtestAt(name); sub != "" {
		name += "/" + sub
	}
	e.runGoTest(c, filepath.Dir(e.Buf.Path), name)
}

// runGoTest runs test, named as go test -v prints it ("TestX/case"), in the
// package in dir.
func (e *Editor) runGoTest(c *runConfig, dir, test string) {
	e.startRun(&run{title: test, what: test, dir: dir, warnDir: dir, share: c.goShare, pin: c.goEnv,
		argv: []string{"go", "test", "-run", runPattern(test), "-v", "."}, output: syntax.GoTest})
}

// enclosingTest returns the name of the top-level test function the cursor
// is in, or "". Go code starts functions at the start of a line with "func "
// and ends them with a "}" line, which is what it goes by.
func (e *Editor) enclosingTest() string {
	t := e.Buf.Text
	cur := e.line()
	for l := cur; l >= 0; l-- {
		s := string(t.Line(l))
		switch {
		case strings.HasPrefix(s, "func "):
			if m := testFunc.FindStringSubmatch(s); m != nil {
				return m[1]
			}
			return ""
		case l < cur && strings.HasPrefix(s, "}"):
			return "" // below the end of a function
		}
	}
	return ""
}

func (e *Editor) rerun() {
	r := e.shownRun()
	if r == nil {
		e.Msg = nothingRun
		return
	}
	e.startRun(r)
}

// startRun runs r into *out* in its environment, asking first if that has
// confirm set.
func (e *Editor) startRun(r *run) {
	if e.runs.going != nil {
		e.Msg = e.stillRunning()
		return
	}
	if e.Post == nil {
		e.Msg = "can't run without the editor loop"
		return
	}
	c, err := e.loadRunConfig()
	if err != nil {
		e.Msg = err.Error()
		return
	}
	en, err := e.runEnv(c, r.pin)
	if err != nil {
		e.Msg = err.Error()
		return
	}
	r.proposal = e.runs.proposal
	r.envName = ""
	if en != nil {
		r.envName = en.name
		if en.source != "" {
			if _, err := os.Stat(e.sourcePath(en)); err != nil {
				e.Msg = failed("env "+en.name+": sourcing "+en.source, err)
				return
			}
		}
	}
	if p := r.proposal; p != nil {
		p.runGoing = true
	}
	if en == nil || !en.confirm {
		e.launch(r, en)
		return
	}
	e.Menu = &Menu{Title: "run " + e.label(r) + "?", Items: []MenuItem{
		{"y", "run it", func(e *Editor) { e.launch(r, en) }},
	}, Else: func(e *Editor, _ string) {
		e.dropInto(r)
		e.dropThen(r)
		if p := r.proposal; p != nil {
			p.runGoing, p.Ran = false, "not run: the user didn't confirm running it on "+en.name
		}
	}}
}

// launch runs r into *out*, showing the panel unless *out* is on screen.
func (e *Editor) launch(r *run, en *env) {
	out := e.outBuffer()
	if r.show == "" {
		r.show = e.shellLine(r)
	}
	header := "$ " + r.show + "\n"
	argv, environ := r.argv, r.env
	if en != nil {
		environ = append(slices.Clip(environ), "env="+en.name)
		header += "# env " + en.name
		if en.source != "" {
			// Sourced from the root, where the rules file's paths start.
			argv = append([]string{"sh", "-c", "cd " + shellQuote(e.Root) +
				" || exit; set -a; . " + shellQuote(e.sourcePath(en)) + "; set +a; cd " +
				shellQuote(r.dir) + ` || exit; exec "$@"`, "sh"}, r.argv...)
			header += ": " + en.source
		}
		header += "\n"
	}
	if w := e.diskWarning(r.warnDir, r.warnAll); w != "" {
		header += "# " + w + "\n"
	}
	e.setOut(header, len(header))
	if e.Buf != out && r.into == nil { // output = below shows in the file instead
		e.runs.panel = true
	}

	ctx, cancel := context.WithCancel(context.Background())
	e.runs.last, e.runs.going, e.runs.cancel, e.runs.start = r, r, cancel, e.now()
	e.runs.at = len(e.runs.history)
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir = r.dir
	if environ != nil {
		cmd.Env = append(os.Environ(), environ...)
	}
	if r.stdin != "" {
		cmd.Stdin = strings.NewReader(r.stdin)
	}
	// Its own process group, so cancelling also stops what it started (go test
	// runs the test binary as a child).
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 2 * time.Second // for grandchildren holding the output open
	w := outWriter{e.Post, r}
	cmd.Stdout, cmd.Stderr = w, w
	go func() {
		err := cmd.Run()
		cancelled := ctx.Err() != nil
		cancel()
		e.Post(func(e *Editor) { e.finishRun(r, err, cancelled) })
	}()
}

// setOut replaces *out*'s text with s, of which header bytes come before the
// output, and shows its end if it's on screen.
func (e *Editor) setOut(s string, header int) {
	out := e.runs.out
	out.Replace(0, out.Text.Len(), []byte(s), text.Origin{})
	out.undo, out.redo = nil, nil
	e.runs.header = header
	if e.Buf == out {
		e.setHead(out.Text.LineStart(out.Text.LineCount() - 1))
		e.Top, e.TopSub = 0, 0
	}
}

// outWriter hands output to the editor loop as it arrives.
type outWriter struct {
	post func(func(*Editor))
	r    *run
}

func (w outWriter) Write(p []byte) (int, error) {
	s := strings.ReplaceAll(string(p), "\r", "") // CRLF from HTTP headers; progress bars run together
	w.post(func(e *Editor) {
		if e.runs.going == w.r {
			e.appendOut(s)
		}
	})
	return len(p), nil
}

// appendOut adds s to *out*, keeping the cursor on the last line if it was
// there, so the output can be followed as it arrives.
func (e *Editor) appendOut(s string) {
	out := e.runs.out
	follow := e.Buf == out && e.line() == out.Text.LineCount()-1
	out.Replace(out.Text.Len(), out.Text.Len(), []byte(s), text.Origin{})
	if follow {
		e.setHead(out.Text.LineStart(out.Text.LineCount() - 1))
		e.scroll()
	}
}

func (e *Editor) finishRun(r *run, err error, cancelled bool) {
	if e.runs.going != r {
		return
	}
	e.runs.going, e.runs.cancel = nil, nil
	took := e.now().Sub(e.runs.start).Round(100 * time.Millisecond)
	var ee *exec.ExitError
	status := "ok"
	switch {
	case cancelled:
		status = "cancelled"
	case errors.As(err, &ee):
		status = ee.ProcessState.String() // "exit status 1"
	case err != nil:
		status = err.Error()
	}
	out := e.runs.out
	if n := out.Text.Len(); n > 0 && out.Text.Slice(n-1, n)[0] != '\n' {
		e.appendOut("\n")
	}
	output := string(out.Text.Slice(min(e.runs.header, out.Text.Len()), out.Text.Len()))
	switch p := r.proposal; {
	case p != nil: // its agent hears through the review instead
		p.runGoing, p.Ran = false, fmt.Sprintf("ran %s: %s (%s)", e.label(r), status, took)
		if r.share {
			p.RanTail = tailOf(output)
		}
	case r.share:
		e.report(r, status, took, output)
	}
	e.appendOut(fmt.Sprintf("[%s, %s]\n", status, took))
	e.keep(r, status)
	if !e.runs.panel && e.Buf != out { // otherwise the line above is on screen
		e.Msg = fmt.Sprintf("%s: %s (%s)", e.label(r), status, took)
		if w := e.diskWarning(r.warnDir, r.warnAll); w != "" {
			e.Msg += "; " + w
		}
		if r.into != nil && status != "ok" {
			e.Msg += "; the file is as it was (space o for the output)"
		}
	}
	if r.into != nil {
		e.writeBelow(r, output, status)
	}
	if r.thenAt != nil {
		re, b, at := r.then, r.thenBuf, r.thenAt.off
		e.dropThen(r) // :rerun doesn't follow it
		if status == "ok" && slices.Contains(e.Bufs, b) {
			e.runThen(re, b, at)
		}
	}
}

// dropThen forgets the line r's then searches up from.
func (e *Editor) dropThen(r *run) {
	if r.thenAt != nil {
		r.thenBuf.release(r.thenAt)
		r.thenAt, r.thenBuf = nil, nil
	}
}

// writeBelow puts a finished output = below run's output in its file, in
// place of the lines under its input up to the next blank line, and saves
// the file if it had no unsaved changes. A run that failed leaves the file
// alone. Later runs of r (:rerun) write to *out* only.
func (e *Editor) writeBelow(r *run, output, status string) {
	b, at := r.intoBuf, r.into.off
	e.dropInto(r)
	if status != "ok" || !slices.Contains(e.Bufs, b) {
		return
	}
	t := b.Text
	start := min(at, t.Len())
	end := start
	for l := t.LineOf(start); l < b.Lines() && strings.TrimSpace(string(t.Line(l))) != ""; l++ {
		end = min(t.LineEnd(l)+1, t.Len())
	}
	if start == t.Len() && start > 0 && t.Slice(start-1, start)[0] != '\n' {
		output = "\n" + output // after a last line with no newline
	}
	dirty := b.Dirty()
	e.checkpointBuf(b)
	e.moveCursor(b, b.Replace(start, end, []byte(output), text.Origin{}))
	if !dirty {
		if err := b.Save(); err != nil {
			e.Msg = failed("saving "+b.Name, err)
		}
	}
}

// dropInto forgets where r's output = below goes.
func (e *Editor) dropInto(r *run) {
	if r.into != nil {
		r.intoBuf.release(r.into)
		r.into, r.intoBuf = nil, nil
	}
}

// report keeps a shared run's result, with the last lines of its output, as
// the latest for agents.
func (e *Editor) report(r *run, status string, took time.Duration, output string) {
	tail := tailOf(output)
	seq := 1
	if p := e.runs.report; p != nil {
		seq = p.Seq + 1
	}
	e.runs.report = &RunReport{Seq: seq, Title: r.title, Env: r.envName, Command: r.show, Status: status, Took: took, Tail: tail}
}

// tailOf returns the last reportLines lines of output.
func tailOf(output string) string {
	lines := strings.SplitAfter(output, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines[max(len(lines)-reportLines, 0):], "")
}

// TakeRun returns the latest shared run if session hasn't been given it yet.
func (e *Editor) TakeRun(session string) *RunReport {
	r := e.runs.report
	if r == nil || e.runs.told[session] >= r.Seq {
		return nil
	}
	if e.runs.told == nil {
		e.runs.told = map[string]int{}
	}
	e.runs.told[session] = r.Seq
	return r
}

// cancelRun stops the run that's going, if any.
func (e *Editor) cancelRun() {
	if e.runs.cancel == nil {
		return
	}
	e.runs.cancel()
	e.Msg = "cancelling " + e.runs.going.title
}

// StopRuns cancels a run that's going; hiss calls it on the way out.
func (e *Editor) StopRuns() {
	if e.runs.cancel != nil {
		e.runs.cancel()
	}
}

const nothingRun = "nothing run yet"

// stillRunning says that the run going blocks another.
func (e *Editor) stillRunning() string {
	return e.label(e.runs.going) + " is still running (C-c to cancel)"
}

// RunTitle names the run that's going, or "".
func (e *Editor) RunTitle() string {
	if g := e.runs.going; g != nil {
		return g.title
	}
	return ""
}

// Running describes the run that's going for the status line, or "".
func (e *Editor) Running() string {
	if g := e.runs.going; g != nil {
		return "running " + e.label(g) + " (C-c)"
	}
	return ""
}

// openOutput shows *out* in place of the panel, at its end.
func (e *Editor) openOutput() {
	out := e.runs.out
	if out == nil {
		e.Msg = nothingRun
		return
	}
	e.runs.panel = false
	if e.Buf != out {
		e.pushJump()
		e.SwitchTo(e.outBuffer())
	}
	e.setHead(out.Text.LineStart(out.Text.LineCount() - 1))
}

// minText is the fewest text rows the panel leaves.
const minText = 3

// PanelRows returns the rows of the output panel, its title included, or 0
// when it's hidden or *out* is on screen.
func (e *Editor) PanelRows() int {
	if !e.runs.panel || e.Buf == e.runs.out {
		return 0
	}
	rows := min(max((e.screen-2)/3, 4), e.screen-2-minText)
	if rows < 2 {
		return 0
	}
	return rows
}

// OutTail returns *out*'s last n lines.
func (e *Editor) OutTail(n int) []string {
	if e.runs.out == nil || n <= 0 {
		return nil
	}
	lines := strings.Split(strings.TrimSuffix(e.runs.out.Text.String(), "\n"), "\n")
	return lines[max(len(lines)-n, 0):]
}

// outBuffer returns *out*, creating it or putting it back in the buffer list.
func (e *Editor) outBuffer() *Buffer {
	if e.runs.out == nil {
		e.runs.out = &Buffer{Name: outName, Text: text.New(nil, text.Origin{}), output: true}
	}
	for _, b := range e.Bufs {
		if b == e.runs.out {
			return b
		}
	}
	e.Bufs = append(e.Bufs, e.runs.out)
	return e.runs.out
}

// diskWarning says what the run doesn't see: pending hunks and unsaved
// changes in files under dir, since commands read the files on disk.
func (e *Editor) diskWarning(dir string, below bool) string {
	if dir == "" {
		return ""
	}
	hunks, unsaved := 0, 0
	for _, b := range e.Bufs {
		if b.Path == "" || filepath.Dir(b.Path) != dir && !(below && strings.HasPrefix(b.Path, dir+string(filepath.Separator))) {
			continue
		}
		hunks += len(b.pending)
		if b.Dirty() {
			unsaved++
		}
	}
	var not []string
	if hunks > 0 {
		not = append(not, plural(hunks, "pending hunk"))
	}
	if unsaved > 0 {
		not = append(not, plural(unsaved, "unsaved file"))
	}
	if len(not) == 0 {
		return ""
	}
	return "ran on disk, without " + strings.Join(not, " and ")
}

func plural(n int, s string) string {
	if n == 1 {
		return "1 " + s
	}
	return fmt.Sprintf("%d %ss", n, s)
}

// shellLine shows r as a command to paste into a shell at the project root.
func (e *Editor) shellLine(r *run) string {
	var b strings.Builder
	dir := r.dir
	if rel, ok := e.underRoot(dir); ok {
		dir = rel
	}
	if dir != "." {
		b.WriteString("cd ")
		b.WriteString(shellQuote(dir))
		b.WriteString(" && ")
	}
	for i, a := range r.argv {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(shellQuote(a))
	}
	return b.String()
}

func shellQuote(s string) string {
	if s != "" && strings.Trim(s, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_./=:,+@") == "" {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// location matches a file:line or file:line:col, as compilers, tests and
// stack traces print them.
var location = regexp.MustCompile(`([^\s:()"'\x60]+\.\w+):(\d+)(?::(\d+))?`)

// openOutputLocation goes to the file:line under the cursor in *out*, or the
// first one on the line that exists. Relative paths are tried against the
// run's directory and then the project root.
func (e *Editor) openOutputLocation() {
	t, line := e.Buf.Text, e.line()
	start := t.LineStart(line)
	s := string(t.Slice(start, e.Buf.Text.LineEnd(line)))
	col := e.Sel.Head - start
	var dirs []string
	if r := e.shownRun(); r != nil {
		dirs = append(dirs, r.dir)
	}
	dirs = append(dirs, e.Root)
	type loc struct {
		path      string
		line, col int
	}
	var found []loc
	under := -1
	for _, m := range location.FindAllStringSubmatchIndex(s, -1) {
		name := s[m[2]:m[3]]
		l, _ := strconv.Atoi(s[m[4]:m[5]])
		c := 0
		if m[6] >= 0 {
			c, _ = strconv.Atoi(s[m[6]:m[7]])
		}
		path := e.existing(name, dirs)
		if path == "" || l == 0 {
			continue
		}
		if m[0] <= col && col < m[1] {
			under = len(found)
		}
		found = append(found, loc{path, l, c})
	}
	switch {
	case len(found) == 0 && e.rerunTestLine(s):
		return
	case len(found) == 0:
		e.Msg = "no file:line on this line"
		return
	case under < 0:
		under = 0
	}
	f := found[under]
	e.openAt(f.path, f.line, f.col)
}

// rerunTestLine runs the test a go test -v line s names, such as
// "--- FAIL: TestX/case (0.00s)", in the last run's package, and reports
// whether s was one.
func (e *Editor) rerunTestLine(s string) bool {
	m := testLine.FindStringSubmatch(s)
	r := e.shownRun()
	if m == nil || r == nil || len(r.argv) < 2 || r.argv[0] != "go" || r.argv[1] != "test" {
		return false
	}
	c, err := e.loadRunConfig()
	if err != nil {
		e.Msg = err.Error()
		return true
	}
	e.runGoTest(c, r.dir, m[1])
	return true
}

// existing returns name as an absolute path to a file that exists or is
// open, trying it against each of dirs when it's relative, or "".
func (e *Editor) existing(name string, dirs []string) string {
	cands := []string{name}
	if !filepath.IsAbs(name) {
		cands = nil
		for _, d := range dirs {
			if d != "" {
				cands = append(cands, filepath.Join(d, name))
			}
		}
	}
	for _, p := range cands {
		if e.Find(p) != nil {
			return p
		}
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
			return p
		}
	}
	return ""
}

// openAt opens path at a 1-based line and, if col > 0, a 1-based byte column,
// clamped to the file.
func (e *Editor) openAt(path string, line, col int) {
	e.openFile(path)
	if e.Buf.Path != path {
		return // it couldn't be opened; openFile said why
	}
	l := min(max(line-1, 0), max(e.Buf.Lines()-1, 0))
	off := e.Buf.Text.LineStart(l)
	if col > 0 {
		off = min(off+col-1, e.Buf.Text.LineEnd(l))
	}
	e.setHead(off)
	e.revealLine(l)
}
