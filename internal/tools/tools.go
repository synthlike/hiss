// Package tools defines the MCP tools agents use to work with hiss. Each tool is
// defined once: the editor executes it on its event loop, and `hiss mcp`
// registers it with an MCP server that forwards calls to the editor.
package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/synthlike/hiss/internal/core"
	"github.com/synthlike/hiss/internal/rpc"
)

// Instructions are sent to MCP clients when they connect.
const Instructions = `hiss is the user's text editor, when they have it open. These tools only work
while it is; a call fails with "hiss is not open" when it isn't.

- hiss is optional. If it isn't open, work as usual and don't call hiss's tools
  again unless the user says it's open. Never wait for it or ask the user to
  start it.
- Edit files with your own tools, as usual. hiss rereads files you change.
- When a body of work is ready for a look, send it with show_review, narrowed
  to what matters, with notes on what to check: auth, money or other security
  sensitive code; deletions, migrations and anything hard to undo; public APIs
  and schemas; changes beyond what the user asked for; a real choice between
  approaches. Routine edits don't need a review: reviewing everything is
  tiresome, so send one when it matters. Notes can cover a range of lines.
- After show_review, wait with await_review. It returns on each comment or
  rejection (a rejected hunk is already reverted in the working tree; fix it
  with a new edit) and when the review ends. Answer comments with reply (step),
  then wait again until the review is over.
- In a review of a GitHub PR (the user ran :pr), a rejected hunk is only
  flagged, not reverted. When the user asks for review comments, draft them
  with draft_pr_comment; they wait for the user's accept.
- To walk the user through code (a flow, call sites, affected places), use
  show_trail rather than listing file:line in chat. A step can point at a line
  or a range of lines. Keep notes to one line and don't number them. Comments
  on steps come through await_review: wait with it when the user wants to
  discuss the trail, or call it when they say they've left comments. Answer
  with reply (step).
- Use get_selection to see what the user is pointing at.
- The user runs SQL, HTTP requests (curl) and tests with Enter in hiss, with
  their own credentials, as the project's .hissrun says. To hand them a query
  or request, write it as a file; put ones worth keeping in .hiss/runs/. Runs
  the rules share reach you through await_review. Don't hand them tests: run
  those yourself. Its [env] sections name environments; when you run tests,
  source the script of the one [go] or [forge] pins
  (set -a; . <source>; set +a) first.
- When you need the user to decide or confirm something, ask with the ask
  tool rather than in chat or with AskUserQuestion: it pops up in the editor
  and waits for the answer. Offer short options when the answers are predictable.`

// Forward sends a tool call to the editor and returns its JSON result.
type Forward func(ctx context.Context, agent, tool string, args any) (json.RawMessage, error)

type tool struct {
	name     string
	register func(s *mcp.Server, fwd Forward)
	exec     func(ed *core.Editor, agent string, args json.RawMessage) (any, error)
}

// texter lets a result choose the text the model reads instead of raw JSON.
type texter interface{ Text() string }

func define[In, Out any](t *mcp.Tool, run func(ed *core.Editor, agent string, in In) (Out, error)) tool {
	return tool{
		name: t.Name,
		register: func(s *mcp.Server, fwd Forward) {
			mcp.AddTool(s, t, func(ctx context.Context, req *mcp.CallToolRequest, in In) (*mcp.CallToolResult, Out, error) {
				var out Out
				raw, err := fwd(ctx, agentName(req), t.Name, in)
				if err != nil {
					return nil, out, err
				}
				if err := json.Unmarshal(raw, &out); err != nil {
					return nil, out, err
				}
				if tx, ok := any(out).(texter); ok {
					return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: tx.Text()}}}, out, nil
				}
				return nil, out, nil
			})
		},
		exec: func(ed *core.Editor, agent string, args json.RawMessage) (any, error) {
			var in In
			if len(args) > 0 {
				if err := json.Unmarshal(args, &in); err != nil {
					return nil, fmt.Errorf("bad arguments: %w", err)
				}
			}
			return run(ed, agent, in)
		},
	}
}

func agentName(req *mcp.CallToolRequest) string {
	if req.Session != nil {
		if p := req.Session.InitializeParams(); p != nil && p.ClientInfo != nil {
			return p.ClientInfo.Name
		}
	}
	return "agent"
}

var all = []tool{
	showReviewTool,
	showTrailTool,
	awaitReview,
	awaitPoll,
	replyTool,
	askTool,
	askPoll,
	draftPRCommentTool,
	route,
	define(&mcp.Tool{
		Name:        "get_selection",
		Description: "Get the user's cursor and selected text in the editor.",
	}, getSelection),
}

// route answers rpc.Pick, which chooses the hiss a session's calls go to
// when several are open in a project; agents can't call it.
var route = tool{
	name: rpc.RouteTool,
	exec: func(ed *core.Editor, _ string, args json.RawMessage) (any, error) {
		var in struct{ Session string }
		if err := json.Unmarshal(args, &in); err != nil {
			return nil, err
		}
		var r rpc.Route
		r.Knows, r.Empty, r.Started = ed.Route(in.Session)
		return r, nil
	},
}

// Register adds every tool to s, forwarding calls with fwd.
func Register(s *mcp.Server, fwd Forward) {
	for _, t := range all {
		if t.register != nil {
			t.register(s, fwd)
		}
	}
}

// Exec runs a forwarded call. It must run on the editor's goroutine.
func Exec(ed *core.Editor, req rpc.Request) rpc.Response {
	for _, t := range all {
		if t.name != req.Tool || t.exec == nil {
			continue
		}
		ed.CallFrom(req.Session)
		out, err := t.exec(ed, req.Agent, req.Args)
		if err != nil {
			return rpc.Response{Error: err.Error()}
		}
		raw, err := json.Marshal(out)
		if err != nil {
			return rpc.Response{Error: err.Error()}
		}
		return rpc.Response{Result: raw}
	}
	return rpc.Response{Error: "unknown tool " + req.Tool}
}

type Position struct {
	Line   int `json:"line" jsonschema:"1-based"`
	Column int `json:"column" jsonschema:"1-based, in characters"`
}

type SelectionOut struct {
	Path   string   `json:"path"`
	Mode   string   `json:"mode"`
	Cursor Position `json:"cursor"`
	Start  Position `json:"start"`
	End    Position `json:"end" jsonschema:"inclusive"`
	Text   string   `json:"text" jsonschema:"selected text, truncated to 10000 bytes"`
}

func getSelection(ed *core.Editor, _ string, _ struct{}) (SelectionOut, error) {
	from, to := ed.SelRange()
	pos := func(off int) Position {
		line, col := ed.PositionOf(off)
		return Position{line + 1, col + 1}
	}
	last := from
	if to > from {
		last = to - 1
	}
	return SelectionOut{
		Path: ed.Buf.Path, Mode: ed.Mode.String(),
		Cursor: pos(ed.Sel.Head), Start: pos(from), End: pos(last),
		Text: string(ed.Buf.Text.Slice(from, min(to, from+10000))),
	}, nil
}

// resolve makes an agent's path absolute, relative to the project root.
func resolve(ed *core.Editor, path string) string {
	if !filepath.IsAbs(path) {
		path = filepath.Join(ed.Root, path)
	}
	return filepath.Clean(path)
}
