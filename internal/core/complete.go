package core

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// maxHints caps how many completions the hint box lists at once.
const maxHints = 10

// completion is the : line's argument completion while tab or the arrows
// step through it: the candidates for what was typed, frozen so stepping
// doesn't refilter them, and the one now on the line.
type completion struct {
	prefix string // the command line before the argument
	items  []string
	sel    int
}

// argCompletions returns the command line before the argument and the
// candidates for the argument being typed, or nil when the command takes
// none or nothing matches.
func (e *Editor) argCompletions() (string, []string) {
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
		return name + " ", e.completePath(arg)
	case c.names[0] == "env":
		return name + " ", e.completeEnv(arg)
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
	e.Cmd = c.prefix + c.items[c.sel]
	return true
}

// argHints is the hint box for the argument being typed: its candidates,
// with the one on the line highlighted.
func (e *Editor) argHints(title string) *Menu {
	items, sel := []string(nil), -1
	if e.compl != nil {
		items, sel = e.compl.items, e.compl.sel
	} else {
		_, items = e.argCompletions()
	}
	if len(items) == 0 {
		return nil
	}
	from := 0
	if sel >= maxHints {
		from = sel - maxHints + 1
	}
	m := &Menu{Title: title}
	for _, it := range items[from:min(len(items), from+maxHints)] {
		m.Items = append(m.Items, MenuItem{Key: it})
	}
	if sel >= 0 {
		m.Current = sel - from + 1
	}
	if more := len(items) - from - len(m.Items); more > 0 {
		m.Items = append(m.Items, MenuItem{Desc: "… " + strconv.Itoa(more) + " more"})
	}
	return m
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
