package tools

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/synthlike/hiss/internal/core"
	"github.com/synthlike/hiss/internal/rpc"
)

// setup starts an editor loop behind a real socket and an MCP client talking to
// a bridge server, mirroring `hiss` plus `hiss mcp`.
func setup(t *testing.T, content string) (*mcp.ClientSession, chan<- func(*core.Editor)) {
	t.Helper()
	return setupWith(t, content, false)
}

// setupWith is setup, optionally running gopls on the project as hiss does:
// main.go is in a module, and the loop syncs buffers after every request.
func setupWith(t *testing.T, content string, withLSP bool) (*mcp.ClientSession, chan<- func(*core.Editor)) {
	t.Helper()
	root := t.TempDir()
	if withLSP {
		if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module m\n\ngo 1.21\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(root, "main.go")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	buf, err := core.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ed := core.New(buf)
	ed.Root = root

	reqs := make(chan func(*core.Editor))
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	t.Cleanup(func() { cancel(); <-stopped })
	if withLSP {
		ed.Post = func(f func(*core.Editor)) {
			select {
			case reqs <- f:
			case <-ctx.Done():
			}
		}
	}
	go func() { // the editor's event loop
		defer close(stopped)
		for {
			select {
			case f := <-reqs:
				f(ed)
				ed.SyncLSP()
			case <-ctx.Done():
				ed.StopLSP()
				return
			}
		}
	}()

	dir, err := os.MkdirTemp("/tmp", "hiss-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	sock := filepath.Join(dir, "s.sock")
	ln, err := rpc.Listen(sock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go rpc.Serve(ln, func(req rpc.Request) rpc.Response {
		reply := make(chan rpc.Response, 1)
		reqs <- func(ed *core.Editor) { reply <- Exec(ed, req) }
		return <-reply
	})

	server := mcp.NewServer(&mcp.Implementation{Name: "hiss", Version: "test"}, nil)
	Register(server, func(ctx context.Context, agent, tool string, args any) (json.RawMessage, error) {
		raw, _ := json.Marshal(args)
		return rpc.Call(ctx, sock, rpc.Request{Agent: agent, Tool: tool, Args: raw})
	})
	st, ct := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "test-agent", Version: "1"}, nil)
	cs, err := client.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close() })
	return cs, reqs
}

func call(t *testing.T, cs *mcp.ClientSession, name string, args any) *mcp.CallToolResult {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return res
}

func text(res *mcp.CallToolResult) string {
	var sb strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			sb.WriteString(tc.Text)
		}
	}
	return sb.String()
}

func TestSelection(t *testing.T) {
	cs, reqs := setup(t, "alpha beta\n")
	reqs <- func(ed *core.Editor) { ed.HandleKey("w"); ed.HandleKey("w") }
	sel := structured[SelectionOut](t, call(t, cs, "get_selection", map[string]any{}))
	if sel.Text != "beta" || sel.Start != (Position{1, 7}) || sel.End != (Position{1, 10}) {
		t.Errorf("selection = %+v", sel)
	}
}

func TestErrorsReachTheAgent(t *testing.T) {
	cs, _ := setup(t, "x\n")
	res := call(t, cs, "reply", map[string]any{"step": 1, "text": "hi"})
	if !res.IsError || !strings.Contains(text(res), "no trail step 1") {
		t.Errorf("IsError=%v text=%q", res.IsError, text(res))
	}
}

func TestToolsAreFew(t *testing.T) {
	cs, _ := setup(t, "x\n")
	res, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tl := range res.Tools {
		names = append(names, tl.Name)
	}
	slices.Sort(names)
	want := []string{"ask", "await_review", "draft_pr_comment", "get_selection", "reply", "show_review", "show_trail"}
	if !slices.Equal(names, want) {
		t.Errorf("tools %q, want %q", names, want)
	}
}

func TestAwaitReview(t *testing.T) {
	pollInterval = 10 * time.Millisecond
	cs, reqs := setup(t, "x\n")
	res := call(t, cs, "await_review", map[string]any{"timeout_seconds": 5})
	if out := structured[NewsOut](t, res); out.Showing != "" || out.TimedOut || !strings.HasPrefix(text(res), "Nothing you shared") {
		t.Errorf("with nothing shown: %+v %q", out, text(res))
	}
	call(t, cs, "show_trail", map[string]any{"title": "t", "steps": []map[string]any{{"path": "main.go"}}})
	start := time.Now()
	res = call(t, cs, "await_review", map[string]any{"timeout_seconds": 1})
	if out := structured[NewsOut](t, res); !out.TimedOut || out.Showing != "trail" || time.Since(start) < time.Second {
		t.Errorf("out = %+v after %v", out, time.Since(start))
	}
	go func() {
		time.Sleep(30 * time.Millisecond)
		onEditor(reqs, func(ed *core.Editor) { ed.HandleKey(":"); ed.Cmd = "trail-clear"; ed.HandleKey("enter") })
	}()
	res = call(t, cs, "await_review", map[string]any{"timeout_seconds": 5})
	if out := structured[NewsOut](t, res); out.TimedOut || out.Showing != "" {
		t.Errorf("after :tc: %+v", out)
	}
}

// onEditor runs f on the editor loop and waits for it.
func onEditor(reqs chan<- func(*core.Editor), f func(*core.Editor)) {
	done := make(chan bool)
	reqs <- func(ed *core.Editor) {
		defer func() { done <- true }() // also when f calls t.Fatal, which exits the goroutine
		f(ed)
	}
	<-done
}

func structured[T any](t *testing.T, res *mcp.CallToolResult) T {
	t.Helper()
	var out T
	raw, _ := json.Marshal(res.StructuredContent)
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("%s: %v", raw, err)
	}
	return out
}
