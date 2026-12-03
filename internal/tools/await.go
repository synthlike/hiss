package tools

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/synthlike/hiss/internal/core"
)

type AwaitReviewIn struct {
	TimeoutSeconds int `json:"timeout_seconds,omitempty" jsonschema:"how long to wait for news (default 120, at most 600); 1 to just collect what's there"`
}

// NewsOut is what the user did with what the agent shared.
type NewsOut struct {
	Comments []CommentInfo `json:"new_comments,omitempty" jsonschema:"comments the user made since you last checked, and how a review ended"`
	Run      *RunInfo      `json:"run,omitempty" jsonschema:"a run the user did and shared with you"`
	Showing  string        `json:"showing,omitempty" jsonschema:"trail or review: what you shared that is still in front of the user"`
	Finished bool          `json:"finished,omitempty" jsonschema:"the review is over"`
	TimedOut bool          `json:"timed_out,omitempty"`
}

func (o NewsOut) news() bool { return len(o.Comments) > 0 || o.Run != nil }

func (o NewsOut) Text() string {
	var sb strings.Builder
	if len(o.Comments) > 0 {
		sb.WriteString(CommentsText(o.Comments))
	}
	if o.Run != nil {
		sb.WriteString(RunText(o.Run))
	}
	switch {
	case o.news():
	case o.Showing == "":
		sb.WriteString("Nothing you shared is in front of the user: they closed it, or there was none.\n")
	case o.Finished:
		sb.WriteString("The review is over.\n")
	default:
		sb.WriteString("Nothing new from the user yet; call await_review again or continue with other work.\n")
	}
	return sb.String()
}

// pollInterval is how often await_review asks the editor for news.
var pollInterval = 300 * time.Millisecond

// awaitReview runs in `hiss mcp`, polling await_poll, so the editor's event
// loop is never blocked waiting for the user.
var awaitReview = tool{
	name: "await_review",
	register: func(s *mcp.Server, fwd Forward) {
		mcp.AddTool(s, &mcp.Tool{
			Name: "await_review",
			Description: "Wait for the user's response to the review or trail you sent: their comments, the " +
				"review's end, or a run they shared. Returns as soon as there is news, when nothing you shared " +
				"is on screen any more, or at the timeout.",
		}, func(ctx context.Context, req *mcp.CallToolRequest, in AwaitReviewIn) (*mcp.CallToolResult, NewsOut, error) {
			timeout := time.Duration(min(max(in.TimeoutSeconds, 0), 600)) * time.Second
			if timeout == 0 {
				timeout = 120 * time.Second
			}
			deadline := time.Now().Add(timeout)
			for {
				var out NewsOut
				raw, err := fwd(ctx, agentName(req), "await_poll", struct{}{})
				if err == nil {
					err = json.Unmarshal(raw, &out)
				}
				if err != nil {
					return nil, out, err
				}
				done := out.news() || out.Showing == "" || out.Finished
				if done || time.Now().After(deadline) {
					out.TimedOut = !done
					return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: out.Text()}}}, out, nil
				}
				select {
				case <-ctx.Done():
					return nil, out, ctx.Err()
				case <-time.After(pollInterval):
				}
			}
		})
	},
}

// awaitPoll hands await_review the calling session's news and marks the
// session as waiting for the user. Agents can't call it directly.
var awaitPoll = tool{
	name: "await_poll",
	exec: func(ed *core.Editor, _ string, _ json.RawMessage) (any, error) {
		ed.MarkAwaiting()
		n := ed.TakeNews()
		return NewsOut{Comments: commentInfos(n.Comments), Run: runInfo(n.Run), Showing: n.Showing, Finished: n.Finished}, nil
	},
}
