package core

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// command is a command for the : line.
type command struct {
	names []string // the first is the usual one; the rest are aliases
	args  string   // argument summary for hints: "<x>" required, "[x]" optional
	desc  string
	run   func(e *Editor, arg string)
}

var commands = []command{
	{[]string{"w", "write"}, "[path]", "write the buffer, or save it as path", func(e *Editor, arg string) { e.write(arg, false) }},
	{[]string{"w!", "write!"}, "[path]", "write the buffer even if the file changed on disk or already exists", func(e *Editor, arg string) { e.write(arg, true) }},
	{[]string{"e", "edit"}, "<path>", "open a file", (*Editor).openFile},
	{[]string{"e!", "edit!"}, "", "reload the file from disk, discarding unsaved changes", func(e *Editor, _ string) { e.reloadFile() }},
	{[]string{"bc", "buffer-close"}, "", "close the buffer, unless it has unsaved changes or trail steps", func(e *Editor, _ string) { e.closeBuffer() }},
	{[]string{"q", "quit"}, "", "quit, unless a buffer has unsaved changes", func(e *Editor, _ string) { e.quit() }},
	{[]string{"q!", "quit!"}, "", "quit, discarding unsaved changes", func(e *Editor, _ string) { e.Quit = true }},
	{[]string{"wq", "write-quit"}, "", "write and quit", func(e *Editor, _ string) {
		if e.save(false) {
			e.quit()
		}
	}},
	{[]string{"rv", "review"}, "[rev]", "walk a change's hunks: uncommitted, else the last commit, or a revision or range", (*Editor).review},
	{[]string{"ha", "hunk-accept"}, "", "accept the hunk under the cursor", func(e *Editor, _ string) { e.reviewHunk(true, "") }},
	{[]string{"hr", "hunk-reject"}, "[reason]", "reject the hunk under the cursor, telling the agent why", func(e *Editor, arg string) { e.reviewHunk(false, arg) }},
	{[]string{"rf", "review-finish"}, "[note]", "finish the review, even with hunks left", (*Editor).finishReview},
	{[]string{"c", "comment"}, "<text>", "ask about code or comment on a step", (*Editor).comment},
	{[]string{"tc", "trail-clear"}, "", "clear the trail", func(e *Editor, _ string) { e.clearTrail() }},
	{[]string{"rr", "rerun"}, "", "repeat the last run", func(e *Editor, _ string) { e.rerun() }},
	{[]string{"env", "environment"}, "[name]", "switch the environment runs use, or pick one", (*Editor).switchEnv},
}

func findCommand(name string) *command {
	for i := range commands {
		if slices.Contains(commands[i].names, name) {
			return &commands[i]
		}
	}
	return nil
}

// matching returns the first of c's names that starts with prefix, or "".
func (c *command) matching(prefix string) string {
	for _, n := range c.names {
		if strings.HasPrefix(n, prefix) {
			return n
		}
	}
	return ""
}

func (e *Editor) execute(cmd string) {
	name, arg, _ := strings.Cut(strings.TrimSpace(cmd), " ")
	if name == "" {
		return
	}
	if n, err := strconv.Atoi(name); err == nil {
		e.gotoLine(n)
		return
	}
	c := findCommand(name)
	arg = strings.TrimSpace(arg)
	switch {
	case c == nil:
		e.Msg = fmt.Sprintf("unknown command: %s", name)
	case arg == "" && strings.HasPrefix(c.args, "<"):
		e.Msg = fmt.Sprintf("usage: :%s %s", name, c.args)
	default:
		c.run(e, arg)
	}
}

// CommandHints lists the commands matching the command line: those starting
// with the name being typed, or the named command once its arguments start.
func (e *Editor) CommandHints() *Menu {
	name, _, inArgs := strings.Cut(strings.TrimLeft(e.Cmd, " "), " ")
	m := &Menu{Title: "commands"}
	if _, err := strconv.Atoi(name); err == nil {
		m.Items = append(m.Items, MenuItem{Key: name, Desc: "go to line " + name})
		return m
	}
	for i := range commands {
		c := &commands[i]
		if inArgs && !slices.Contains(c.names, name) || !inArgs && c.matching(name) == "" {
			continue
		}
		key := strings.TrimSpace(strings.Join(c.names, " / ") + " " + c.args)
		m.Items = append(m.Items, MenuItem{Key: key, Desc: c.desc})
	}
	if len(m.Items) == 0 {
		return nil
	}
	return m
}

// completeCommand extends the command name being typed as far as the
// matching commands agree, adding a space once it is complete and takes
// arguments.
func (e *Editor) completeCommand() {
	cmd := strings.TrimLeft(e.Cmd, " ")
	if strings.Contains(cmd, " ") {
		return
	}
	var names []string
	var last *command
	for i := range commands {
		if n := commands[i].matching(cmd); n != "" {
			names, last = append(names, n), &commands[i]
		}
	}
	switch len(names) {
	case 0:
		return
	case 1:
		e.Cmd = names[0]
		if last.args != "" {
			e.Cmd += " "
		}
		return
	}
	common := names[0]
	for _, n := range names[1:] {
		for !strings.HasPrefix(n, common) {
			common = common[:len(common)-1]
		}
	}
	e.Cmd = common
}

// quit quits unless that would lose unsaved changes.
func (e *Editor) quit() {
	for _, b := range e.Bufs {
		if b.Dirty() {
			e.Msg = fmt.Sprintf("unsaved changes in %s (:q! discard)", b.Name)
			return
		}
	}
	e.Quit = true
}

// maxHistory caps the : line's history.
const maxHistory = 100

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

// stepHistory puts an older (dir -1) or newer (dir 1) command line on the :
// line, among those starting with what was typed before stepping; past the
// newest, what was typed comes back.
func (e *Editor) stepHistory(dir int) {
	if e.histAt < 0 {
		if dir > 0 {
			return
		}
		e.histAt, e.histTyped = len(e.cmdHist), e.Cmd
	}
	for i := e.histAt + dir; i >= 0 && i < len(e.cmdHist); i += dir {
		if strings.HasPrefix(e.cmdHist[i], e.histTyped) {
			e.histAt, e.Cmd = i, e.cmdHist[i]
			return
		}
	}
	switch {
	case dir > 0:
		e.histAt, e.Cmd = -1, e.histTyped
	case e.histAt == len(e.cmdHist):
		e.histAt = -1 // nothing older matched; the line stays as typed
	}
}
