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
	{[]string{"w!", "write!"}, "[path]", "write the buffer even if the file changed on disk", func(e *Editor, arg string) { e.write(arg, true) }},
	{[]string{"e", "edit"}, "<path>", "open a file", (*Editor).openFile},
	{[]string{"e!", "edit!"}, "", "reload the file from disk, discarding unsaved changes", func(e *Editor, _ string) { e.reloadFile() }},
	{[]string{"bc", "buffer-close"}, "", "close the buffer, unless it has unsaved changes, pending hunks or trail steps", func(e *Editor, _ string) { e.closeBuffer() }},
	{[]string{"q", "quit"}, "", "quit", func(e *Editor, _ string) { e.quit() }},
	{[]string{"q!", "quit!"}, "", "quit, discarding unsaved changes and pending hunks", func(e *Editor, _ string) {
		e.ForgetProposals()
		e.Quit = true
	}},
	{[]string{"wq", "write-quit"}, "", "write and quit", func(e *Editor, _ string) {
		if e.save(false) {
			e.quit()
		}
	}},
	{[]string{"ha", "hunk-accept"}, "", "accept the hunk under the cursor", func(e *Editor, _ string) { e.reviewHunk(true, "") }},
	{[]string{"hr", "hunk-reject"}, "[reason]", "reject the hunk, telling the agent why", func(e *Editor, arg string) { e.reviewHunk(false, arg) }},
	{[]string{"sa", "set-accept"}, "", "accept the hunk's change set: what the agent proposed with it", func(e *Editor, _ string) { e.reviewSet(true, "") }},
	{[]string{"sr", "set-reject"}, "[reason]", "reject the hunk's change set, telling the agent why", func(e *Editor, arg string) { e.reviewSet(false, arg) }},
	{[]string{"su", "set-undo"}, "[reason]", "undo the agent's applied changes of a turn: the one under the cursor, or the newest", (*Editor).undoSet},
	{[]string{"cc", "changes-clear"}, "", "clear the gutter marks on agents' changes", func(e *Editor, _ string) { e.clearChanges() }},
	{[]string{"haa", "hunk-accept-all"}, "", "accept every pending hunk", func(e *Editor, _ string) { e.reviewAll(true, "") }},
	{[]string{"hra", "hunk-reject-all"}, "[reason]", "reject every pending hunk", func(e *Editor, arg string) { e.reviewAll(false, arg) }},
	{[]string{"c", "comment"}, "<text>", "comment on the hunk, line or trail step", (*Editor).comment},
	{[]string{"rv", "review"}, "[rev]", "walk a change's hunks: uncommitted, else the last commit, or a revision or range", (*Editor).review},
	{[]string{"pr", "pr-review"}, "<n>", "check out GitHub PR n, detached, and walk its hunks", (*Editor).openPR},
	{[]string{"prd", "pr-done"}, "", "leave the PR: check out the branch :pr started from", func(e *Editor, _ string) { e.leavePR() }},
	{[]string{"gc", "gh-comment"}, "<text>", "draft a GitHub comment on the PR's line, or selected lines", (*Editor).ghComment},
	{[]string{"gca", "gh-comment-accept"}, "", "accept the agent's pending GitHub comments on this line", func(e *Editor, _ string) { e.acceptGHComment() }},
	{[]string{"gcd", "gh-comment-drop"}, "", "drop the draft GitHub comments on this line", func(e *Editor, _ string) { e.dropGHComment() }},
	{[]string{"prs", "pr-submit"}, "[approve|changes] [text]", "send the draft comments to GitHub as one review, after asking", (*Editor).submitPR},
	{[]string{"rs", "review-save"}, "<path>", "save the review as JSON, with its diff and discussion", (*Editor).saveReview},
	{[]string{"rl", "review-load"}, "<path>", "load a review saved with :rs", (*Editor).loadReview},
	{[]string{"rf", "review-finish"}, "[word for the agent]", "finish the review, even with hunks left", (*Editor).finishReview},
	{[]string{"rr", "rerun"}, "", "run the last command again", func(e *Editor, _ string) { e.rerun() }},
	{[]string{"env"}, "[name]", "switch the environment runs use, or list them", (*Editor).switchEnv},
	{[]string{"n", "note"}, "<text>", "add a note on this line to " + notesFile, (*Editor).note},
	{[]string{"tc", "trail-clear"}, "", "stop showing the trail", func(e *Editor, _ string) { e.clearTrail() }},
	{[]string{"ts", "trail-save"}, "<path>", "save the trail as JSON", (*Editor).saveTrail},
	{[]string{"tl", "trail-load"}, "<path>", "load a trail saved with :ts", (*Editor).loadTrail},
	{[]string{"an", "answer"}, "", "reopen an agent's question", func(e *Editor, _ string) { e.reopenQuestions() }},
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
		if inArgs {
			if hints := e.argHints(key); hints != nil {
				return hints
			}
		}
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
	if strings.Contains(e.Cmd, " ") {
		return
	}
	var names []string
	var last *command
	for i := range commands {
		if n := commands[i].matching(e.Cmd); n != "" {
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

// quit quits unless that would lose unsaved changes or pending proposals,
// which agents would be left waiting on.
func (e *Editor) quit() {
	for _, b := range e.Bufs {
		if b.Dirty() {
			e.Msg = fmt.Sprintf("unsaved changes in %s (:q! to discard)", b.Name)
			return
		}
	}
	if n := e.PendingCount(); n > 0 {
		e.Msg = plural(n, "pending hunk") + " (:haa / :hra to review them all, :q! to discard)"
		return
	}
	e.Quit = true
}
