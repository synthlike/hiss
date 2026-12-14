package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestParseDiff(t *testing.T) {
	diff := `diff --git a.go a.go
--- a.go
+++ a.go
@@ -2,2 +2,3 @@ func a() {
-old one
-old two
+new one
+new two
+new three
@@ -9 +10,0 @@ func b() {
--- a removed comment, not a header
@@ -0,0 +11,2 @@
+++ an added line, not a header
+last
\ No newline at end of file
diff --git gone.go gone.go
deleted file mode 100644
--- gone.go
+++ /dev/null
@@ -1 +0,0 @@
-x
diff --git b.go b.go
--- b.go
+++ "with space\ttab.go"
@@ -1,2 +1,3 @@
-x
+y
 same
+z
diff --git c.go c.go
--- c.go
+++ all of it.go	
@@ -1 +0,0 @@
-x
`
	got, deleted := parseDiff(diff)
	want := []diffHunk{
		{path: "a.go", line: 2, lines: 3, added: 3, removed: []string{"old one", "old two"}, start: 2,
			old: []string{"old one", "old two"}, new: []string{"new one", "new two", "new three"}},
		{path: "a.go", line: 10, removed: []string{"-- a removed comment, not a header"}, start: 11,
			old: []string{"-- a removed comment, not a header"}},
		{path: "a.go", line: 11, lines: 2, added: 2, start: 11,
			new: []string{"++ an added line, not a header", "last"}},
		{path: "with space\ttab.go", line: 1, lines: 3, added: 2, removed: []string{"x"}, start: 1,
			old: []string{"x", "same"}, new: []string{"y", "same", "z"}},
		{path: "all of it.go", line: 1, removed: []string{"x"}, start: 1, old: []string{"x"}},
	}
	patches := []string{"-old one\n-old two\n+new one\n+new two\n+new three", "--- a removed comment, not a header", "+++ an added line, not a header\n+last\n\\ No newline at end of file", "-x\n+y\n same\n+z", "-x"}
	for i := range want {
		want[i].patch = strings.Split(patches[i], "\n")
	}
	if !reflect.DeepEqual(got, want) || len(deleted) != 1 {
		t.Errorf("deleted %v, hunks\n got %+v\nwant %+v", deleted, got, want)
	}
}

const tenLines = "one\ntwo\nthree\nfour\nfive\nsix\nseven\neight\nnine\nten\n"

// gitRepo is a project with a.txt and gone.txt committed, and a function to
// commit a.txt with new content.
func gitRepo(t *testing.T) (e *Editor, git func(args ...string), commit func(content, msg string)) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	e = projectEditor(t, "")
	git = func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = e.Root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	write := func(name, s string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(e.Root, name), []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	commit = func(content, msg string) {
		t.Helper()
		write("a.txt", content)
		git("add", "-A")
		git("commit", "-qm", msg)
	}
	git("init", "-q")
	write("gone.txt", "bye\n")
	commit(tenLines, "first")
	return e, git, commit
}

func TestReviewCommit(t *testing.T) {
	e, _, commit := gitRepo(t)
	commit("one\nTWO\n2b\nthree\nfour\nfive\nsix\nseven\neight\nten\n", "second")
	keys(e, ": r v enter")
	if !strings.HasSuffix(e.Buf.Path, "a.txt") || e.line() != 1 {
		t.Fatalf("on %s line %d, msg %q", e.Buf.Path, e.line(), e.Msg)
	}
	if !strings.HasSuffix(e.Msg, " second: 2 hunks (]s walk · + accept · - reject · # comment)") {
		t.Errorf("msg %q", e.Msg)
	}
	rows := e.TrailAbove()[1]
	if len(rows) != 2 || rows[0].Text != "1. +2 -1" || !rows[1].Removed || rows[1].Text != "two" {
		t.Errorf("rows %+v", rows)
	}
	if got := e.ReviewLines(); len(got) != 2 || !got[1] || !got[2] {
		t.Errorf("review lines %v", got)
	}
	keys(e, "] s")
	if e.line() != 8 { // "nine" went: the step is on the line above
		t.Errorf("second step on line %d", e.line())
	}
	if rows := e.TrailRows()[8]; len(rows) != 2 || rows[1].Text != "nine" {
		t.Errorf("rows %+v", rows)
	}
}

func TestReviewUncommittedFirst(t *testing.T) {
	e, _, _ := gitRepo(t)
	os.WriteFile(filepath.Join(e.Root, "a.txt"), []byte("ONE\n"+tenLines[4:]), 0o600)
	keys(e, ": r v enter")
	if !strings.HasPrefix(e.Msg, "uncommitted changes: 1 hunk") {
		t.Errorf("msg %q", e.Msg)
	}
}

func TestReviewRangeAndRevision(t *testing.T) {
	e, _, commit := gitRepo(t)
	second := "ONE\n" + tenLines[4:]
	commit(second, "second")
	commit(strings.Replace(second, "ten", "TEN", 1), "third")
	e.review("HEAD~2..HEAD")
	if !strings.HasPrefix(e.Msg, "HEAD~2..HEAD: 2 hunks") {
		t.Errorf("msg %q", e.Msg)
	}
	e.review("HEAD~")
	keys(e, "y")
	if !strings.Contains(e.Msg, " second: 1 hunk") || e.line() != 0 {
		t.Errorf("msg %q, line %d", e.Msg, e.line())
	}
}

func TestReviewMergeAgainstFirstParent(t *testing.T) {
	e, git, commit := gitRepo(t)
	git("checkout", "-qb", "fix")
	commit(strings.Replace(tenLines, "ten", "TEN", 1), "on the branch")
	git("checkout", "-q", "-")
	git("merge", "-q", "--no-ff", "-m", "merge it", "fix")
	e.review("HEAD")
	if !strings.Contains(e.Msg, " merge it: 1 hunk") {
		t.Errorf("msg %q", e.Msg)
	}
}

func TestReviewCapsRemovedLines(t *testing.T) {
	e, _, commit := gitRepo(t)
	commit(strings.Repeat("x\n", 20), "first of many")
	commit("y\n", "replace them")
	e.review("")
	rows := e.TrailAbove()[0]
	if len(rows) != maxRemoved+2 || rows[len(rows)-1].Text != "… 8 more" {
		t.Errorf("%d rows, last %+v", len(rows), rows[len(rows)-1])
	}
}

func TestReviewProblems(t *testing.T) {
	e, git, _ := gitRepo(t)
	for rev, want := range map[string]string{
		"--output=x": "review: --output=x isn't a revision",
		"nosuchrev":  "review: git can't show nosuchrev",
	} {
		e.review(rev)
		if e.Msg != want {
			t.Errorf("%s: msg %q", rev, e.Msg)
		}
	}
	if _, err := os.Stat(filepath.Join(e.Root, "x")); !os.IsNotExist(err) {
		t.Errorf("--output wrote a file: %v", err)
	}
	git("rm", "-q", "gone.txt")
	git("commit", "-qm", "only a deletion")
	e.review("")
	if !strings.HasSuffix(e.Msg, " only a deletion but 1 deleted file") {
		t.Errorf("msg %q", e.Msg)
	}
	e.Root = ""
	e.review("")
	if e.Msg != "review: no project" {
		t.Errorf("msg %q", e.Msg)
	}
}

func TestReviewPathsWithin(t *testing.T) {
	e, git, _ := gitRepo(t)
	sub := filepath.Join(e.Root, "my project")
	os.MkdirAll(sub, 0o755)
	os.WriteFile(filepath.Join(sub, "b c.txt"), []byte("a\n"), 0o600)
	git("add", "-A")
	git("commit", "-qm", "add it")
	os.WriteFile(filepath.Join(sub, "b c.txt"), []byte("b\n"), 0o600)
	os.WriteFile(filepath.Join(e.Root, "a.txt"), []byte("outside the project\n"), 0o600)
	e.Root = sub
	e.review("")
	if !strings.HasPrefix(e.Msg, "uncommitted changes: 1 hunk") || e.Buf.Path != filepath.Join(sub, "b c.txt") {
		t.Errorf("on %s, msg %q", e.Buf.Path, e.Msg)
	}
}

func TestReviewCommentsReachTheAgent(t *testing.T) {
	e, _, _ := gitRepo(t)
	os.WriteFile(filepath.Join(e.Root, "a.txt"), []byte("ONE\n"+tenLines[4:]), 0o600)
	e.review("")
	e.comment("why?")
	if e.Msg != "commented on step 1" {
		t.Errorf("msg %q", e.Msg)
	}
	// A stdio client can collect comments without a session ID.
	if ds := e.TakeNews().Comments; len(ds) != 1 || ds[0].Text != "why?" {
		t.Fatalf("sessionless delivery: %+v", ds)
	}
	turn(e, "s")
	e.review("")
	keys(e, "y")
	e.comment("why?")
	ds := sessionComments(e, "s")
	if len(ds) != 1 || ds[0].Review != "uncommitted changes" || ds[0].Text != "why?" {
		t.Errorf("delivered %+v", ds)
	}
}

// changed is the repository with two hunks uncommitted in a.txt, far apart,
// and a review of them on the first.
func changed(t *testing.T) (*Editor, string) {
	t.Helper()
	e, _, _ := gitRepo(t)
	path := filepath.Join(e.Root, "a.txt")
	os.WriteFile(path, []byte(strings.Replace(strings.Replace(tenLines, "two\n", "TWO\nmore\n", 1), "nine\n", "", 1)), 0o600)
	turn(e, "s")
	e.review("")
	if e.Msg == "" || e.trail == nil || len(e.trail.Steps) != 2 {
		t.Fatalf("msg %q, trail %+v", e.Msg, e.trail)
	}
	return e, path
}

func fileText(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestReviewAcceptRejectFinish(t *testing.T) {
	e, path := changed(t)
	before := fileText(t, path)
	keys(e, "+") // accepted, nothing changes, on to the next
	if fileText(t, path) != before || e.trail.Steps[0].Verdict != Accepted || e.line() != e.trail.Steps[1].Line() {
		t.Errorf("accept: line %d, verdict %q", e.line(), e.trail.Steps[0].Verdict)
	}
	keys(e, "- n o p e enter") // rejected: the deleted line is back, and that was the last
	if got := fileText(t, path); !strings.Contains(got, "nine\n") || !strings.Contains(got, "TWO\n") {
		t.Errorf("reject: %q", got)
	}
	if !e.trail.finished {
		t.Error("deciding the last hunk doesn't finish the review")
	}
	ds := sessionComments(e, "s")
	if len(ds) != 2 || !strings.HasSuffix(ds[0].Text, "the old text is restored: nope") {
		t.Fatalf("delivered %+v", ds)
	}
	r := ds[1].Report
	if !strings.Contains(r, "1 accepted, 1 rejected, 0 not reviewed") || !strings.Contains(r, "rejected a.txt:") || !strings.HasSuffix(r, ": nope\n") {
		t.Errorf("report %q", r)
	}
	if len(sessionComments(e, "s")) != 0 {
		t.Error("told twice")
	}
	keys(e, ": r f enter")
	if e.Msg != "this review is finished" {
		t.Errorf("msg %q", e.Msg)
	}
}

func TestReviewRejectRestoresExactly(t *testing.T) {
	noFinal := strings.TrimSuffix(tenLines, "\n")
	for name, c := range map[string][2]string{"gains a newline": {noFinal, tenLines}} {
		e, _, commit := gitRepo(t)
		commit(c[0], "without")
		path := filepath.Join(e.Root, "a.txt")
		os.WriteFile(path, []byte(c[1]), 0o600)
		e.review("")
		keys(e, "- enter")
		if got := fileText(t, path); got != c[0] {
			t.Errorf("%s: %q", name, got)
		}
	}
	for name, src := range map[string]string{
		"replace":  strings.Replace(tenLines, "five\n", "FIVE\nmore\n", 1),
		"insert":   strings.Replace(tenLines, "five\n", "five\nmore\n", 1),
		"delete":   strings.Replace(tenLines, "five\n", "", 1),
		"top":      strings.TrimPrefix(tenLines, "one\n"),
		"bottom":   strings.TrimSuffix(tenLines, "ten\n"),
		"no final": strings.TrimSuffix(tenLines, "\n"),
		"merged":   strings.Replace(strings.Replace(tenLines, "two\n", "", 1), "four\n", "FOUR\n", 1),
	} {
		e, _, _ := gitRepo(t)
		path := filepath.Join(e.Root, "a.txt")
		os.WriteFile(path, []byte(src), 0o600)
		e.review("")
		for e.trail != nil && !e.trail.finished {
			keys(e, "- enter")
		}
		if got := fileText(t, path); got != tenLines {
			t.Errorf("%s: %q; %s", name, got, e.Msg)
		}
	}
}

func TestReviewRejectLeavesChangedText(t *testing.T) {
	e, path := changed(t)
	keys(e, "i x esc : w enter")
	keys(e, "- enter")
	s := e.trail.Steps[0]
	if s.Reverted || !strings.Contains(e.Msg, "changed since") || !strings.Contains(fileText(t, path), "xTWO") {
		t.Errorf("reverted %v, msg %q", s.Reverted, e.Msg)
	}
	if !strings.Contains(s.Thread[0].Text, "wasn't restored") {
		t.Errorf("told %q", s.Thread[0].Text)
	}
}

func TestReviewCreatedFileRejected(t *testing.T) {
	e, git, _ := gitRepo(t)
	path := filepath.Join(e.Root, "new.txt")
	os.WriteFile(path, []byte("a\nb\n"), 0o600)
	git("add", "-A")
	git("commit", "-qm", "add it")
	e.review("")
	keys(e, "- enter")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("stat: %v, msg %q", err, e.Msg)
	}
}

func TestReviewRefreshesFromDisk(t *testing.T) {
	e, _, commit := gitRepo(t)
	path := filepath.Join(e.Root, "a.txt")
	e.openFile(path) // open, then changed behind hiss's back
	commit("ONE\n"+tenLines[4:], "second")
	e.review("")
	if e.trail == nil || e.Buf.Dirty() {
		t.Fatalf("msg %q, trail %+v", e.Msg, e.trail)
	}
	os.WriteFile(path, []byte("ONE\n"+strings.Replace(tenLines[4:], "ten", "outside", 1)), 0o600) // and again
	keys(e, "- enter")
	if got := fileText(t, path); !strings.HasPrefix(got, "one\n") || !strings.Contains(got, "outside") {
		t.Errorf("reject lost the change on disk: %q", got)
	}
}

func TestReviewFinishEarly(t *testing.T) {
	e, _ := changed(t)
	keys(e, "+")
	keys(e, ": r f space o k enter")
	if e.Msg != "finished the review: 1 accepted, 0 rejected, 1 not reviewed" {
		t.Errorf("msg %q", e.Msg)
	}
	n := e.TakeNews()
	if !n.Finished || len(n.Comments) != 1 || !strings.HasSuffix(n.Comments[0].Report, "They said: ok\n") {
		t.Errorf("news %+v", n)
	}
	keys(e, "+")
	if e.Msg != "this review is finished" {
		t.Errorf("msg %q", e.Msg)
	}
}

func TestReviewDecidesAHunkOnce(t *testing.T) {
	e, path := changed(t)
	keys(e, "+")
	e.goToStep(0)
	before := fileText(t, path)
	keys(e, "- enter")
	if e.Msg != "hunk 1 is already accepted" || fileText(t, path) != before {
		t.Errorf("msg %q", e.Msg)
	}
}

func TestReviewNotesLandOnTheirHunk(t *testing.T) {
	e, _, _ := gitRepo(t)
	path := filepath.Join(e.Root, "a.txt")
	os.WriteFile(path, []byte(strings.Replace(strings.Replace(tenLines, "two\n", "TWO\nmore\n", 1), "nine\n", "", 1)), 0o600)
	n, unmatched, err := e.ShowReview("claude", "t", "", nil, []StepInput{
		{Path: path, Line: 3, Note: "mid-hunk"}, // the hunk's second line
		{Path: path, Line: 6, Note: "between hunks"},
		{Path: filepath.Join(e.Root, "other.txt"), Line: 2, Note: "another file"},
	})
	if err != nil || n != 2 || unmatched != 2 {
		t.Fatalf("%d hunks, %d unmatched, %v", n, unmatched, err)
	}
	if got := e.trail.Steps[0].Note; got != "+2 -1: mid-hunk" {
		t.Errorf("note %q", got)
	}

	e.finishReview("")
	_, unmatched, err = e.ShowReview("claude", "t", "", nil, []StepInput{
		{Path: path, Line: 3, End: 9, Note: "both"}, // from the first hunk's second line past the second
		{Path: path, Line: 5, End: 7, Note: "between hunks"},
	})
	if err != nil || unmatched != 1 {
		t.Fatalf("%d unmatched, %v", unmatched, err)
	}
	if a, b := e.trail.Steps[0].Note, e.trail.Steps[1].Note; a != "+2 -1: both" || b != "+0 -1: both" {
		t.Errorf("a range should note every hunk it overlaps: %q, %q", a, b)
	}
}

func TestReviewProtectsWorkAndIgnoresQuestionsInTally(t *testing.T) {
	e, _ := changed(t)
	original := e.trail
	if err := e.ShowTrail("agent", "other", nil); err == nil {
		t.Fatal("replaced active review")
	}
	if _, _, err := e.ShowReview("agent", "other", "", nil, nil); err == nil {
		t.Fatal("replaced active review")
	}
	e.clearTrail()
	keys(e, "esc")
	if e.trail != original {
		t.Fatal("lost review")
	}
	keys(e, "j j # w h y enter +")
	if len(original.Steps) != 3 || original.Steps[2].Verdict != "" || original.finished {
		t.Fatal("question treated as hunk")
	}
	e.goToStep(0)
	keys(e, "+ +")
	if !original.finished || original.tally() != "2 accepted, 0 rejected, 0 not reviewed" {
		t.Fatal(original.tally())
	}
}

func TestReviewOmissions(t *testing.T) {
	e, git, _ := gitRepo(t)
	git("rm", "-q", "gone.txt")
	for _, name := range []string{"a.txt", "new.txt"} {
		if err := os.WriteFile(filepath.Join(e.Root, name), []byte("updated\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := e.ShowReview("agent", "changes", "", nil, nil); err != nil {
		t.Fatal(err)
	}
	if got := e.trail.Omitted; got != "1 untracked file, 1 deleted file not shown" {
		t.Fatal(got)
	}
	e.finishReview("")
	if _, _, err := e.ShowReview("agent", "a", "", []string{filepath.Join(e.Root, "a.txt")}, nil); err != nil || e.trail.Omitted != "" {
		t.Fatal(err, e.trail.Omitted)
	}
}

func TestMixedTrailMap(t *testing.T) {
	e, _, _ := gitRepo(t)
	e.Resize(108, 20)
	path := filepath.Join(e.Root, "a.txt")
	if err := os.WriteFile(path, []byte("ONE\n"+tenLines[4:]+"eleven\n"), 0600); err != nil {
		t.Fatal(err)
	}
	turn(e, "s")
	count, miss, err := e.ShowReview("agent", "numbers", "", nil, []StepInput{
		{Path: path, Line: 11, Title: "Append", Group: "Numbers/Write", Note: "add eleven"},
		{Path: path, Line: 4, End: 6, Title: "Read", Context: true, Group: "Numbers/Read", Note: "unchanged"},
		{Path: path, Line: 11, Group: "Duplicate", Note: "same change"},
	})
	if err != nil || count != 2 || miss != 0 {
		t.Fatalf("review %d/%d: %v", count, miss, err)
	}
	tr := e.Trail()
	if len(tr.Steps) != 3 || tr.Steps[0].Note != "+1 -0: add eleven; same change" || tr.Steps[1].IsHunk() || !tr.Steps[2].IsHunk() {
		t.Fatalf("wrong step order: %+v", tr.Steps)
	}
	before := e.Sel
	keys(e, "space m")
	p := e.Picker
	if p.MapStep() != tr.Steps[0] || p.ReviewProgress() != "0/2 reviewed" {
		t.Fatal("wrong selection or count")
	}
	seen := map[int]int{}
	for _, n := range p.Map {
		if !n.Heading {
			seen[n.Step]++
		}
	}
	for i := range tr.Steps {
		if seen[i] != 1 {
			t.Fatalf("step %d appears %d times", i, seen[i])
		}
	}
	keys(e, "h +")
	if p.MapStep() != nil || tr.Steps[0].Verdict != "" {
		t.Fatal("group accepted")
	}
	keys(e, "l j + - # w h y enter")
	if p.MapStep() != tr.Steps[1] || p.MapStep().Verdict != "" || len(p.MapStep().Thread) != 1 {
		t.Fatal("context action")
	}
	ds := sessionComments(e, "s")
	if len(ds) != 1 || ds[0].Step != tr.Steps[1] || ds[0].Text != "why" {
		t.Fatalf("comments %+v", ds)
	}
	keys(e, "k +")
	if tr.Steps[0].Verdict != Accepted || p.MapStep() != tr.Steps[2] || e.Sel != before {
		t.Fatal("accept moved cursor or picked context")
	}
	keys(e, "- x esc")
	if p.MapStep().Verdict != "" {
		t.Fatal("cancel rejected hunk")
	}
	keys(e, "- n o enter")
	if fileText(t, path) != tenLines+"eleven\n" || !tr.finished || p.ReviewProgress() != "2/2 reviewed · finished" {
		t.Fatalf("finish %s: %s", p.ReviewProgress(), fileText(t, path))
	}
	if p.MapStep().Reason != "no" || !p.MapStep().Reverted {
		t.Fatal("missing reason")
	}
	keys(e, "esc space t")
	if e.Picker.Selected != 2 || len(e.Picker.Items) != 3 {
		t.Fatal("list lost step identity")
	}
	keys(e, "esc [ s")
	if e.trail.current != 2 {
		t.Fatal("preview moved the step in code")
	}
}

func TestReviewMapRejectChangedHunk(t *testing.T) {
	e, path := changed(t)
	keys(e, "space m")
	if e.Picker.Map[0].Label != "a.txt  0/2" {
		t.Fatalf("missing file group: %+v", e.Picker.Map)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(fileText(t, path), "TWO", "outside", 1)), 0600); err != nil {
		t.Fatal(err)
	}
	keys(e, "- enter")
	if e.trail.Steps[0].Reverted || !strings.Contains(fileText(t, path), "outside") || !strings.Contains(e.Msg, "changed since") {
		t.Fatal("lost external edit")
	}
	keys(e, "k")
	if got := strings.Join(e.Picker.MapStep().Patch, "\n"); got != "-two\n+TWO\n+more" {
		t.Fatalf("original diff: %q", got)
	}
}

func TestMapQuestionAfterTrail(t *testing.T) {
	e := newEditor(t, "a\nb\n")
	if err := e.ShowTrail("agent", "flow", []StepInput{{Path: e.Buf.Path, Line: 1}}); err != nil {
		t.Fatal(err)
	}
	keys(e, "j # a enter space m j")
	if s := e.Picker.MapStep(); s == nil || !s.Question {
		t.Fatal("question not reachable")
	}
}
