package core

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// maxFiles caps the file picker for very large trees.
const maxFiles = 50000

// projectFiles lists files under root, relative to it: git's view (tracked
// plus untracked, not ignored) in a repository, otherwise a walk that skips
// hidden directories.
func projectFiles(root string) []string {
	cmd := exec.Command("git", "ls-files", "--cached", "--others", "--exclude-standard")
	cmd.Dir = root
	if out, err := cmd.Output(); err == nil {
		s := strings.TrimRight(string(out), "\n")
		if s == "" {
			return nil
		}
		files := strings.Split(s, "\n")
		return files[:min(len(files), maxFiles)]
	}
	var files []string
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return nil
		case d.IsDir() && p != root && strings.HasPrefix(d.Name(), "."):
			return filepath.SkipDir
		case d.IsDir():
			return nil
		case len(files) >= maxFiles:
			return filepath.SkipAll
		}
		rel, _ := filepath.Rel(root, p)
		files = append(files, rel)
		return nil
	})
	return files
}

// openFilePicker lists the project's files; enter opens one.
func (e *Editor) openFilePicker() {
	if e.Root == "" {
		e.Msg = "no project root"
		return
	}
	p := &Picker{Title: "files"}
	for _, f := range projectFiles(e.Root) {
		p.Items = append(p.Items, PickItem{Label: f, Run: func(e *Editor) { e.openFile(filepath.Join(e.Root, f)) }})
	}
	if len(p.Items) == 0 {
		e.Msg = "no files in the project"
		return
	}
	e.Picker = p
}

// openBufferPicker lists open buffers; enter switches to one.
func (e *Editor) openBufferPicker() {
	p := &Picker{Title: "buffers"}
	for _, b := range e.Bufs {
		detail := ""
		if b.Dirty() {
			detail = "[+]"
		}
		p.Items = append(p.Items, PickItem{Label: b.Name, Detail: detail,
			Run: func(e *Editor) { e.pushJump(); e.SwitchTo(b) }})
	}
	e.Picker = p
}

// underRoot returns path relative to the project root, if it's inside it.
func (e *Editor) underRoot(path string) (string, bool) {
	rel, err := filepath.Rel(e.Root, path)
	inside := rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
	return rel, err == nil && e.Root != "" && inside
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
	if e.Sel.Anchor != e.Sel.Head {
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
