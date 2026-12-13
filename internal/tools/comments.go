package tools

import (
	"fmt"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/synthlike/hiss/internal/core"
)

// CommentInfo is a user comment delivered to an agent, or how a review ended.
type CommentInfo struct {
	Step    int    `json:"step,omitempty" jsonschema:"trail or review step the comment is on"`
	Path    string `json:"path,omitempty"`
	EndLine int    `json:"end_line,omitempty"`
	LineNo  int    `json:"line_no,omitempty" jsonschema:"1-based line of the step"`
	Text    string `json:"text,omitempty"`
	Review  string `json:"review,omitempty" jsonschema:"the change the user was reviewing, when the step is from a review"`
	Report  string `json:"report,omitempty" jsonschema:"how a review ended"`
}

func commentInfos(ds []core.Delivery) []CommentInfo {
	var out []CommentInfo
	for _, d := range ds {
		if d.Report != "" {
			out = append(out, CommentInfo{Review: d.Review, Report: d.Report})
			continue
		}
		s := d.Step
		end := 0
		if s.Last() > s.Line() {
			end = s.Last() + 1
		}
		out = append(out, CommentInfo{EndLine: end, Step: s.N, Path: s.Buf.Path, LineNo: s.Line() + 1, Text: d.Text, Review: d.Review})
	}
	return out
}

// CommentsText tells an agent about new comments and how to answer them.
func CommentsText(cs []CommentInfo) string {
	var sb strings.Builder
	for _, c := range cs {
		if c.Report != "" {
			sb.WriteString(c.Report)
			continue
		}
		location := fmt.Sprintf("%s:%d", c.Path, c.LineNo)
		if c.EndLine > c.LineNo {
			location += fmt.Sprintf("-%d", c.EndLine)
		}
		subject := "your trail"
		if c.Review != "" {
			subject = "the review of " + c.Review
		}
		fmt.Fprintf(&sb, "The user commented in hiss on step %d of %s (%s):\n", c.Step, subject, location)
		fmt.Fprintf(&sb, "> %s\n", c.Text)
	}
	if slices.ContainsFunc(cs, func(c CommentInfo) bool { return c.Report == "" }) {
		sb.WriteString("Answer each in the editor with the hiss reply tool (step). If a comment asks for a change, " +
			"make it with your own tools.\n")
	}
	return sb.String()
}

type ReplyIn struct {
	Step int    `json:"step" jsonschema:"trail or review step whose thread to answer in"`
	Text string `json:"text" jsonschema:"your answer, shown in the editor; keep it short"`
}

type ReplyOut struct {
	OK bool `json:"ok"`
}

func reply(ed *core.Editor, agent string, in ReplyIn) (ReplyOut, error) {
	if err := ed.ReplyStep(agent, in.Step, in.Text); err != nil {
		return ReplyOut{}, err
	}
	return ReplyOut{OK: true}, nil
}

var replyTool = define(&mcp.Tool{
	Name:        "reply",
	Description: "Answer the user's comment on a step in the editor or review; the reply appears under it in the editor.",
}, reply)
