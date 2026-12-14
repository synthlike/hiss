package tools

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/synthlike/hiss/internal/core"
)

type StepIn struct {
	NoteIn
	ID       string `json:"id,omitempty" jsonschema:"unique step ID for linking children"`
	Parent   string `json:"parent,omitempty" jsonschema:"ID of the parent step in the map"`
	Title    string `json:"title,omitempty" jsonschema:"short label for the map"`
	Subtitle string `json:"subtitle,omitempty" jsonschema:"optional one-line description below the map label; keep details in note"`
}

type NoteIn struct {
	Path string `json:"path" jsonschema:"absolute path, or relative to the project root"`
	Line int    `json:"line,omitempty" jsonschema:"1-based line (default 1)"`
	End  int    `json:"end_line,omitempty" jsonschema:"1-based last line of a range starting at line, inclusive; omit for one line"`
	Note string `json:"note,omitempty" jsonschema:"what to look at here, in one line; hiss numbers the steps"`
}

type ShowTrailIn struct {
	Title string   `json:"title" jsonschema:"what the trail shows, e.g. 'how a request becomes a response'"`
	Steps []StepIn `json:"steps" jsonschema:"the steps in the order to visit them"`
}

type ShowTrailOut struct {
	Steps int `json:"steps"`
}

func (o ShowTrailOut) Text() string {
	return fmt.Sprintf("Shared a trail of %d steps; the user walks it with ]s and may comment on steps.", o.Steps)
}

const maxSteps = 500

// checkRange refuses a step or note (what, at index i) whose range ends before it starts.
func checkRange(what string, i int, s NoteIn) error {
	if s.End != 0 && s.End < max(s.Line, 1) {
		return fmt.Errorf("%s %d: end_line %d is before line %d", what, i+1, s.End, max(s.Line, 1))
	}
	return nil
}

func showTrail(ed *core.Editor, agent string, in ShowTrailIn) (ShowTrailOut, error) {
	switch {
	case len(in.Steps) == 0:
		return ShowTrailOut{}, errors.New("no steps")
	case len(in.Steps) > maxSteps:
		return ShowTrailOut{}, fmt.Errorf("%d steps; share at most %d", len(in.Steps), maxSteps)
	}
	var steps []core.StepInput
	var missing []string
	for i, s := range in.Steps {
		if err := checkRange("step", i, s.NoteIn); err != nil {
			return ShowTrailOut{}, err
		}
		p := resolve(ed, s.Path)
		if _, err := os.Stat(p); err != nil && ed.Find(p) == nil {
			missing = append(missing, s.Path)
			continue
		}
		steps = append(steps, core.StepInput{Path: p, Line: max(s.Line, 1), End: s.End, Note: s.Note, ID: s.ID, Parent: s.Parent, Title: s.Title, Subtitle: s.Subtitle})
	}
	if len(missing) > 0 {
		return ShowTrailOut{}, fmt.Errorf("these paths don't exist: %s", strings.Join(missing, ", "))
	}
	if err := ed.ShowTrail(agent, in.Title, steps); err != nil {
		return ShowTrailOut{}, err
	}
	return ShowTrailOut{Steps: len(steps)}, nil
}

type ReviewNoteIn struct {
	Context bool `json:"context,omitempty" jsonschema:"true to show this code location as a separate read-only step instead of annotating a hunk"`
	NoteIn
	Group string `json:"group,omitempty" jsonschema:"optional review map group shared by related hunks across files; separate nested groups with /"`
	Title string `json:"title,omitempty" jsonschema:"short label for this hunk in the review map"`
}

type ShowReviewIn struct {
	Title string         `json:"title" jsonschema:"what the user is reviewing, e.g. 'retry logic for the importer'"`
	Rev   string         `json:"rev,omitempty" jsonschema:"a commit or a range such as main..HEAD; by default uncommitted changes, or the last commit if there are none"`
	Paths []string       `json:"paths,omitempty" jsonschema:"files or directories to include; all of the change if empty"`
	Notes []ReviewNoteIn `json:"notes,omitempty" jsonschema:"what to look at in particular: each note goes on the hunk holding its line, or on every hunk its range overlaps, in the file as it is now"`
}

type ShowReviewOut struct {
	Omitted   string `json:"omitted,omitempty"`
	Hunks     int    `json:"hunks"`
	Unmatched int    `json:"unmatched_notes,omitempty"`
}

func (o ShowReviewOut) Text() string {
	s := fmt.Sprintf("Sent %s for review. The user walks them with ]s; comments and rejections reach you as they "+
		"happen (a rejection has already restored the old text), and you get a report when the review ends. "+
		"Wait with await_review for their comments or the review's end.", plural(o.Hunks, "hunk"))
	if o.Omitted != "" {
		s += " " + o.Omitted + "."
	}
	if o.Unmatched > 0 {
		s += fmt.Sprintf(" %s matched no hunk.", plural(o.Unmatched, "note"))
	}
	return s
}

func plural(n int, s string) string {
	if n == 1 {
		return "1 " + s
	}
	return fmt.Sprintf("%d %ss", n, s)
}

func showReview(ed *core.Editor, agent string, in ShowReviewIn) (ShowReviewOut, error) {
	var paths []string
	for _, p := range in.Paths {
		paths = append(paths, resolve(ed, p))
	}
	var notes []core.StepInput
	for i, n := range in.Notes {
		if err := checkRange("note", i, n.NoteIn); err != nil {
			return ShowReviewOut{}, err
		}
		notes = append(notes, core.StepInput{Path: resolve(ed, n.Path), Line: max(n.Line, 1), End: n.End, Note: n.Note, Group: n.Group, Title: n.Title, Context: n.Context})
	}
	hunks, unmatched, err := ed.ShowReview(agent, in.Title, in.Rev, paths, notes)
	if err != nil {
		return ShowReviewOut{}, err
	}
	return ShowReviewOut{Omitted: ed.Trail().Omitted, Hunks: hunks, Unmatched: unmatched}, nil
}

var showReviewTool = define(&mcp.Tool{
	Name: "show_review",
	Description: "Send the user changes that have landed to review, hunk by hunk: uncommitted changes, a commit or " +
		"a range, narrowed to paths, with notes on what to look at. Use group and title on notes to organize hunks in the map (space m). Add context=true for a code step. " +
		"With groups or context, note order guides the walk; remaining hunks follow. They accept, reject or comment on each hunk, and " +
		"can finish early. A rejected hunk's old text is restored in the working tree. Answer comments with reply (step). " +
		"Replaces any trail being shown.",
}, showReview)

var showTrailTool = define(&mcp.Tool{
	Name: "show_trail",
	Description: "Walk the user through code: a titled, ordered list of steps (file, line or line range, short " +
		"note), such as a flow, call sites, or places a change affects. Use a range (end_line) when the point is a " +
		"block, such as a function or a loop. The user steps through it in the editor (]s, space t for list, space m for map), sees each note " +
		"by its lines, and can comment on a step; answer with reply (step). " +
		"For a map, give steps short titles and link children by parent ID. One child continues a sequence, siblings branch. Keep steps in reading order. " +
		"Prefer this to listing file:line references in chat. A new trail replaces the previous one.",
}, showTrail)
