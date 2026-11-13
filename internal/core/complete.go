package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// maxHints caps how many completions the hint box lists at once.
const maxHints = 10

// candidate is one completion for an argument: what goes on the line, and
// what the hint box says about it.
type candidate struct{ Value, Desc string }

// values makes candidates of plain values.
func values(vs []string) []candidate {
	out := make([]candidate, len(vs))
	for i, v := range vs {
		out[i] = candidate{Value: v}
	}
	return out
}

// completion is the : line's argument completion while tab or the arrows
// step through it: the candidates for what was typed, frozen so stepping
// doesn't refilter them, and the one now on the line.
type completion struct {
	prefix string // the command line before the argument
	items  []candidate
	sel    int
}

// argCompletions returns the command line before the argument and the
// candidates for the argument being typed, or nil when the command takes
// none or nothing matches.
func (e *Editor) argCompletions() (string, []candidate) {
	line := strings.TrimLeft(e.Cmd, " ")
	name, arg, inArgs := strings.Cut(line, " ")
	if !inArgs {
		return "", nil
	}
	c := findCommand(name)
	if c == nil {
		return "", nil
	}
	arg = strings.TrimLeft(arg, " ")
	switch {
	case strings.Contains(c.args, "path"):
		return name + " ", values(e.completePath(arg))
	case c.names[0] == "env":
		return name + " ", values(e.completeEnv(arg))
	case c.names[0] == "rv":
		// In a range, complete its end.
		before := ""
		if i := strings.LastIndex(arg, ".."); i >= 0 {
			before, arg = arg[:i+2], arg[i+2:]
		}
		return name + " " + before, e.completeRev(arg)
	case c.names[0] == "pr":
		return name + " ", e.completePR(arg)
	}
	return "", nil
}

// stepCompletion puts the next (dir 1) or previous (dir -1) candidate on the
// command line, and reports whether there was one.
func (e *Editor) stepCompletion(dir int) bool {
	if e.compl == nil {
		prefix, items := e.argCompletions()
		if len(items) == 0 {
			return false
		}
		e.compl = &completion{prefix: prefix, items: items, sel: -1}
		if dir < 0 {
			e.compl.sel = 0
		}
	}
	c := e.compl
	c.sel = (c.sel + dir + len(c.items)) % len(c.items)
	e.Cmd = c.prefix + c.items[c.sel].Value
	return true
}

// argHints is the hint box for the argument being typed: its candidates,
// with the one on the line highlighted.
func (e *Editor) argHints(title string) *Menu {
	items, sel := []candidate(nil), -1
	if e.compl != nil {
		items, sel = e.compl.items, e.compl.sel
	} else {
		_, items = e.argCompletions()
	}
	if len(items) == 0 {
		if note := e.argNote(); note != "" {
			return &Menu{Title: title, Items: []MenuItem{{Desc: note}}}
		}
		return nil
	}
	from := 0
	if sel >= maxHints {
		from = sel - maxHints + 1
	}
	m := &Menu{Title: title}
	for _, it := range items[from:min(len(items), from+maxHints)] {
		m.Items = append(m.Items, MenuItem{Key: it.Value, Desc: it.Desc})
	}
	if sel >= 0 {
		m.Current = sel - from + 1
	}
	if more := len(items) - from - len(m.Items); more > 0 {
		m.Items = append(m.Items, MenuItem{Desc: "… " + strconv.Itoa(more) + " more"})
	}
	return m
}

// argNote says why there are no candidates yet, for commands whose
// candidates come from elsewhere: open PRs while gh lists them.
func (e *Editor) argNote() string {
	name, _, _ := strings.Cut(strings.TrimLeft(e.Cmd, " "), " ")
	if c := findCommand(name); c == nil || c.names[0] != "pr" {
		return ""
	}
	switch {
	case e.prs.loading:
		return "listing open PRs…"
	case e.prs.err != "":
		return e.prs.err
	case e.prs.items != nil:
		return "no matching open PRs"
	}
	return ""
}

// rank keeps the candidates whose value and description match arg fuzzily,
// best first, in their own order among equals.
func rank(arg string, cs []candidate) []candidate {
	type match struct {
		c     candidate
		score int
	}
	var ms []match
	for _, c := range cs {
		if score, ok := fuzzy(arg, c.Value+" "+c.Desc); ok {
			ms = append(ms, match{c, score})
		}
	}
	slices.SortStableFunc(ms, func(a, b match) int { return a.score - b.score })
	out := make([]candidate, len(ms))
	for i, m := range ms {
		out[i] = m.c
	}
	return out
}

// completeRev lists branches, newest first, then recent commits with their
// subjects, for :rv. They're listed once per : line.
func (e *Editor) completeRev(arg string) []candidate {
	if e.cmdRevs == nil {
		e.cmdRevs = []candidate{}
		if out, err := git(e.Root, "for-each-ref", "--sort=-committerdate", "--count=30",
			"--format=%(refname:short)\t%(subject)", "refs/heads", "refs/remotes"); err == nil {
			e.cmdRevs = append(e.cmdRevs, tabbed(out)...)
		}
		if out, err := git(e.Root, "log", "-30", "--format=%h\t%s"); err == nil {
			e.cmdRevs = append(e.cmdRevs, tabbed(out)...)
		}
	}
	return rank(arg, e.cmdRevs)
}

// tabbed parses lines of value, tab, description.
func tabbed(out string) []candidate {
	var cs []candidate
	for l := range strings.Lines(out) {
		v, d, _ := strings.Cut(strings.TrimRight(l, "\n"), "\t")
		if v != "" && !strings.HasSuffix(v, "/HEAD") && v != "origin" {
			cs = append(cs, candidate{v, d})
		}
	}
	return cs
}

// prList is the open PRs :pr completes, as gh last listed them.
type prList struct {
	at      time.Time
	items   []candidate
	loading bool
	err     string
}

// prListFor is how long a PR list is used before gh is asked again.
const prListFor = 2 * time.Minute

// listPRs asks gh for the repository's open PRs. Tests replace it.
var listPRs = func(root string) ([]candidate, error) {
	out, err := runTool(root, "gh", "pr", "list", "--limit", "50", "--json", "number,title,author")
	if err != nil {
		return nil, err
	}
	var prs []struct {
		Number int
		Title  string
		Author struct{ Login string }
	}
	if err := json.Unmarshal([]byte(out), &prs); err != nil {
		return nil, err
	}
	cs := []candidate{}
	for _, p := range prs {
		cs = append(cs, candidate{strconv.Itoa(p.Number), p.Title + " (" + p.Author.Login + ")"})
	}
	return cs, nil
}

// completePR lists open PRs for :pr, asking gh in the background when the
// list is missing or old; the hint box fills in when it answers.
func (e *Editor) completePR(arg string) []candidate {
	p := &e.prs
	if !p.loading && e.now().Sub(p.at) > prListFor {
		p.loading, p.err = true, ""
		root := e.Root
		done := func(e *Editor, cs []candidate, err error) {
			e.prs = prList{at: e.now(), items: cs}
			if err != nil {
				e.prs.err = "gh: " + err.Error()
			}
		}
		if e.Post == nil {
			cs, err := listPRs(root)
			done(e, cs, err)
		} else {
			go func() {
				cs, err := listPRs(root)
				e.Post(func(e *Editor) { done(e, cs, err) })
			}()
		}
	}
	return rank(strings.TrimPrefix(arg, "#"), p.items)
}

// remember adds a command line to the history ↑ brings back.
func (e *Editor) remember(cmd string) {
	cmd = strings.TrimSpace(cmd)
	if cmd == "" {
		return
	}
	e.cmdHist = append(slices.DeleteFunc(e.cmdHist, func(c string) bool { return c == cmd }), cmd)
	if len(e.cmdHist) > maxHistory {
		e.cmdHist = e.cmdHist[len(e.cmdHist)-maxHistory:]
	}
}

// maxHistory caps the : line's history.
const maxHistory = 100

// stepHistory puts an older (dir -1) or newer (dir 1) command line on the :
// line, among those starting with what was typed before stepping; past the
// newest, what was typed comes back. It reports whether it moved.
func (e *Editor) stepHistory(dir int) bool {
	if e.histAt < 0 {
		if dir > 0 {
			return false
		}
		e.histAt, e.histTyped = len(e.cmdHist), e.Cmd
	}
	for i := e.histAt + dir; i >= 0 && i < len(e.cmdHist); i += dir {
		if strings.HasPrefix(e.cmdHist[i], e.histTyped) {
			e.histAt, e.Cmd = i, e.cmdHist[i]
			return true
		}
	}
	switch {
	case dir > 0:
		e.histAt, e.Cmd = -1, e.histTyped
		return true
	case e.histAt == len(e.cmdHist):
		e.histAt = -1 // nothing older matched; the line stays as typed
	}
	return false
}

// completePath lists files for a path argument. A path that starts at / ~
// or .. lists the directory it names; anything else matches the project's
// files fuzzily, best first, as paths :e takes from where hiss started.
func (e *Editor) completePath(arg string) []string {
	if arg == "~" || strings.HasPrefix(arg, "/") || strings.HasPrefix(arg, "~/") ||
		strings.HasPrefix(arg, "./") || strings.HasPrefix(arg, "../") {
		return listDir(arg)
	}
	if e.cmdFiles == nil {
		e.cmdFiles = []string{} // listed once per : line
		if e.Root != "" {
			cwd, _ := os.Getwd()
			for _, f := range projectFiles(e.Root) {
				if rel, err := filepath.Rel(cwd, filepath.Join(e.Root, f)); err == nil {
					f = rel
				}
				e.cmdFiles = append(e.cmdFiles, f)
			}
		}
	}
	type match struct {
		f     string
		score int
	}
	var ms []match
	for _, f := range e.cmdFiles {
		if score, ok := fuzzy(arg, f); ok {
			ms = append(ms, match{f, score})
		}
	}
	slices.SortStableFunc(ms, func(a, b match) int {
		if a.score != b.score {
			return a.score - b.score
		}
		return len(a.f) - len(b.f)
	})
	out := make([]string, len(ms))
	for i, m := range ms {
		out[i] = m.f
	}
	return out
}

// listDir lists the entries of the directory arg names that start with its
// last element, directories with a trailing /. ~ stays as typed.
func listDir(arg string) []string {
	if arg == "~" {
		arg = "~/"
	}
	dir, base := arg[:strings.LastIndex(arg, "/")+1], arg[strings.LastIndex(arg, "/")+1:]
	real := dir
	if strings.HasPrefix(dir, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil
		}
		real = filepath.Join(home, dir[2:]) + "/"
	}
	ents, err := os.ReadDir(real)
	if err != nil {
		return nil
	}
	var out []string
	for _, d := range ents {
		n := d.Name()
		if !strings.HasPrefix(n, base) || strings.HasPrefix(n, ".") && !strings.HasPrefix(base, ".") {
			continue
		}
		if d.IsDir() {
			n += "/"
		}
		out = append(out, dir+n)
	}
	return out
}

// completeEnv lists the environments .hissrun names.
func (e *Editor) completeEnv(arg string) []string {
	c, err := e.loadRunConfig()
	if err != nil {
		return nil
	}
	var out []string
	for _, en := range c.envs {
		if strings.HasPrefix(en.name, arg) {
			out = append(out, en.name)
		}
	}
	return out
}

// pathAround ends a path under the cursor: spaces, quotes and brackets.
const pathAround = " \t\"'`()[]{}<>,;|="

// fileAt matches a path with an optional :line and :col after it.
var fileAt = regexp.MustCompile(`^(.+?)(?::(\d+))?(?::(\d+))?:?$`)

// gotoFile opens the file named under the cursor, or by the selection, at
// its :line and :col if it has them. Relative names are tried against the
// buffer's directory, the project root, and where hiss started.
func (e *Editor) gotoFile() {
	from, to := e.selRange()
	t := e.Buf.Text
	var name string
	if to-from > 1 {
		name = string(t.Slice(from, to))
	} else {
		start, end := t.LineStart(e.line()), t.LineEnd(e.line())
		s := string(t.Slice(start, end))
		col := min(e.Sel.Head-start, len(s))
		l, r := col, col
		for l > 0 && !strings.ContainsRune(pathAround, rune(s[l-1])) {
			l--
		}
		for r < len(s) && !strings.ContainsRune(pathAround, rune(s[r])) {
			r++
		}
		name = s[l:r]
	}
	name = strings.TrimRight(strings.TrimSpace(name), ".")
	m := fileAt.FindStringSubmatch(name)
	if m == nil {
		e.Msg = "no file name under the cursor"
		return
	}
	name = m[1]
	if strings.HasPrefix(name, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			name = filepath.Join(home, name[2:])
		}
	}
	var dirs []string
	if e.Buf.Path != "" {
		dirs = append(dirs, filepath.Dir(e.Buf.Path))
	}
	cwd, _ := os.Getwd()
	dirs = append(dirs, e.Root, cwd)
	path := e.existing(name, dirs)
	if path == "" {
		e.Msg = "no file " + name
		return
	}
	line, _ := strconv.Atoi(m[2])
	col, _ := strconv.Atoi(m[3])
	if line > 0 {
		e.openAt(path, line, col)
		return
	}
	e.openFile(path)
}
