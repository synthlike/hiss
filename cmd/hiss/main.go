// Command hiss is a modal terminal editor where AI agents walk you through code
// and send their work for review.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/signal"
	"runtime/debug"
	"time"

	"github.com/gdamore/tcell/v3"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/synthlike/hiss/internal/core"
	"github.com/synthlike/hiss/internal/rpc"
	"github.com/synthlike/hiss/internal/tools"
	"github.com/synthlike/hiss/internal/ui"
)

// version is the module version hiss was built at: the tag for go install
// …@v0.1.0, a pseudo-version for a build in a checkout, or "dev".
func version() string {
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		return bi.Main.Version
	}
	return "dev"
}

const usage = `usage:
  hiss [--no-splash] [file]  edit a file, or start with an empty buffer;
                             --no-splash skips the welcome screen
  hiss setup [--write]       print how to connect Claude Code to hiss, or with
                             --write allow hiss's tools in this project
  hiss mcp                   serve MCP on stdio for the hiss in this project
  hiss version               print the version
  hiss help                  print this help`

func main() {
	var err error
	switch args := os.Args[1:]; {
	case len(args) == 1 && args[0] == "mcp":
		err = runMCP()
	case len(args) >= 1 && args[0] == "hook":
		// Hooks from an older hiss setup: do nothing, successfully, so they
		// never block a prompt or a tool call. hiss setup --write removes them.
	case len(args) == 1 && args[0] == "setup":
		err = runSetup(os.Stdout)
	case len(args) == 2 && args[0] == "setup" && args[1] == "--write":
		var cwd string
		if cwd, err = os.Getwd(); err == nil {
			err = runSetupWrite(rpc.Root(cwd), os.Stdout)
		}
	case len(args) == 1 && (args[0] == "version" || args[0] == "--version"):
		fmt.Println("hiss", version())
	case len(args) == 1 && (args[0] == "help" || args[0] == "-h" || args[0] == "--help"):
		fmt.Println(usage)
	default:
		path, splash, ok := editorArgs(args)
		if !ok {
			fmt.Fprintln(os.Stderr, usage)
			os.Exit(2)
		}
		err = runEditor(path, splash)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "hiss:", err)
		os.Exit(1)
	}
}

func editorArgs(args []string) (path string, splash, ok bool) {
	splash = len(args) == 0 || args[0] != "--no-splash"
	if !splash {
		args = args[1:]
	}
	if len(args) == 0 {
		return "", splash, true
	}
	if len(args) != 1 || args[0] == "-h" || args[0] == "--help" || args[0] == "--no-splash" {
		return "", false, false
	}
	return args[0], splash, true
}

func runEditor(path string, splash bool) error {
	buf := core.Scratch()
	if path != "" {
		var err error
		if buf, err = core.Open(path); err != nil {
			return err
		}
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	ed := core.New(buf)
	ed.Root = rpc.Root(cwd)
	if splash {
		ed.Splash = ui.RandomQuote()
	}

	reqs := make(chan func(*core.Editor))
	done := make(chan struct{})
	defer ed.StopLSP() // after close(done), so a server's last diagnostics can't block on the loop
	defer ed.StopRuns()
	defer close(done)
	ed.Post = func(f func(*core.Editor)) {
		select {
		case reqs <- f:
		case <-done:
		}
	}
	if sock, err := rpc.SocketPath(ed.Root); err != nil {
		ed.Msg = "agents disabled: " + err.Error()
	} else if ln, err := listen(sock, ed); err != nil {
		ed.Msg = "agents disabled: " + err.Error()
	} else {
		defer ln.Close()
		go rpc.Serve(ln, func(req rpc.Request) rpc.Response {
			return onLoop(reqs, done, func(ed *core.Editor) rpc.Response { return tools.Exec(ed, req) })
		})
	}

	if ui.LightBackground() { // before the screen takes over the terminal
		ui.UseLightTheme()
	}
	scr, err := tcell.NewScreen()
	if err != nil {
		return err
	}
	if err := scr.Init(); err != nil {
		return err
	}
	defer scr.Fini()
	ui.Run(ed, scr, reqs)
	return nil
}

// listen listens for agents. The first hiss in a project takes its socket;
// another one listens beside it, and serves the agent sessions that first
// call after it opened.
func listen(sock string, ed *core.Editor) (net.Listener, error) {
	ln, err := rpc.Listen(sock)
	if err == nil {
		return ln, nil
	}
	if !errors.Is(err, rpc.ErrServing) {
		return nil, err
	}
	ln, err = rpc.Listen(rpc.ExtraSocketPath(sock))
	if err == nil {
		ed.Msg = "another hiss has this project: agent sessions that start from now on pair with this one"
	}
	return ln, err
}

// onLoop runs f on the editor goroutine and returns its result. It gives up
// if the loop is stuck, for example while hiss is suspended.
func onLoop(reqs chan<- func(*core.Editor), done <-chan struct{}, f func(*core.Editor) rpc.Response) rpc.Response {
	busy := rpc.Response{Error: "hiss is busy or suspended; ask the user to check the editor"}
	timeout := time.After(10 * time.Second)
	reply := make(chan rpc.Response, 1)
	select {
	case reqs <- func(ed *core.Editor) { reply <- f(ed) }:
	case <-done:
		return rpc.Response{Error: "hiss is shutting down"}
	case <-timeout:
		return busy
	}
	select {
	case r := <-reply:
		return r
	case <-done:
		return rpc.Response{Error: "hiss is shutting down"}
	case <-timeout:
		return busy
	}
}

func runMCP() error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	sock, err := rpc.SocketPath(rpc.Root(cwd))
	if err != nil {
		return err
	}
	s := mcp.NewServer(&mcp.Implementation{Name: "hiss", Version: version()},
		&mcp.ServerOptions{Instructions: tools.Instructions})
	// Claude Code starts its MCP servers with the session ID its hooks report,
	// so calls can be tied to their session exactly.
	session := os.Getenv("CLAUDE_CODE_SESSION_ID")
	tools.Register(s, func(ctx context.Context, agent, tool string, args any) (json.RawMessage, error) {
		raw, err := json.Marshal(args)
		if err != nil {
			return nil, err
		}
		return rpc.Call(ctx, rpc.Pick(ctx, sock, session), rpc.Request{Agent: agent, Session: session, Tool: tool, Args: raw})
	})
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	return s.Run(ctx, &mcp.StdioTransport{})
}
