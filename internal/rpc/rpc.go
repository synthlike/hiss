// Package rpc connects `hiss mcp` (and later hooks) to a running editor over a
// unix socket, one JSON request and response per line.
package rpc

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type Request struct {
	Agent   string          `json:"agent,omitempty"`   // MCP client name, e.g. "claude-code"
	Session string          `json:"session,omitempty"` // the agent's session, if the bridge knows it
	Tool    string          `json:"tool"`
	Args    json.RawMessage `json:"args,omitempty"`
}

type Response struct {
	Result json.RawMessage `json:"result,omitempty"`
	Error  string          `json:"error,omitempty"`
}

// ErrNotRunning means no editor is listening for the project.
// The text is for agents, which see it as a tool error.
var ErrNotRunning = errors.New("hiss is not open in this project; work as usual with your own tools " +
	"and don't call hiss's tools again unless the user says it's open")

// Root returns the project root for dir: the nearest ancestor with a .git entry,
// or dir itself.
func Root(dir string) string {
	dir, _ = filepath.Abs(dir)
	for d := dir; ; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, ".git")); err == nil {
			return d
		}
		if filepath.Dir(d) == d {
			return dir
		}
	}
}

// SocketPath returns the socket for a project root, creating its directory.
// HISS_SOCKET overrides it. The directory is under /tmp rather than $TMPDIR
// because agents may run with a different TMPDIR than the editor.
func SocketPath(root string) (string, error) {
	if p := os.Getenv("HISS_SOCKET"); p != "" {
		return p, nil
	}
	dir := filepath.Join("/tmp", fmt.Sprintf("hiss-%d", os.Getuid()))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	if fi, err := os.Stat(dir); err != nil {
		return "", err
	} else if fi.Mode().Perm() != 0o700 {
		return "", fmt.Errorf("%s must have mode 0700, has %v", dir, fi.Mode().Perm())
	}
	sum := sha256.Sum256([]byte(root))
	return filepath.Join(dir, hex.EncodeToString(sum[:8])+".sock"), nil
}

// ExtraSocketPath is where another hiss for the same project listens, beside
// the first one's socket at primary.
func ExtraSocketPath(primary string) string {
	return fmt.Sprintf("%s-%d.sock", strings.TrimSuffix(primary, ".sock"), os.Getpid())
}

// RouteTool asks an editor how it relates to a session (args: {"session": id}).
const RouteTool = "route"

// Route is an editor's answer to RouteTool.
type Route struct {
	Knows   bool      `json:"knows"` // it has seen the session
	Empty   bool      `json:"empty"` // it has no sessions yet
	Started time.Time `json:"started"`
}

// Pick returns the socket of the editor that should serve session, among the
// ones open for the project whose first socket is primary: the one that knows
// the session, else the newest with no session yet, else the oldest. With
// several hiss open in a project, each new agent session pairs with the hiss
// opened for it. With one, or none, it returns primary.
func Pick(ctx context.Context, primary, session string) string {
	extra, _ := filepath.Glob(strings.TrimSuffix(primary, ".sock") + "-*.sock")
	if len(extra) == 0 {
		return primary
	}
	type open struct {
		path string
		Route
	}
	var all []open
	args, _ := json.Marshal(map[string]string{"session": session})
	for _, p := range append([]string{primary}, extra...) {
		raw, err := Call(ctx, p, Request{Tool: RouteTool, Args: args})
		var r Route
		if errors.Is(err, ErrNotRunning) && p != primary {
			os.Remove(p) // left by a crashed editor
		}
		if err != nil || json.Unmarshal(raw, &r) != nil {
			continue
		}
		if session != "" && r.Knows {
			return p
		}
		all = append(all, open{p, r})
	}
	if len(all) == 0 {
		return primary
	}
	slices.SortFunc(all, func(a, b open) int { return a.Started.Compare(b.Started) })
	if session != "" {
		for _, o := range slices.Backward(all) {
			if o.Empty {
				return o.path
			}
		}
	}
	return all[0].path
}

// ErrServing means another editor is already listening on the socket.
var ErrServing = errors.New("another hiss is already serving this project")

// Listen listens on path, replacing a stale socket left by a crashed editor.
func Listen(path string) (net.Listener, error) {
	if c, err := net.Dial("unix", path); err == nil {
		c.Close()
		return nil, ErrServing
	}
	os.Remove(path)
	return net.Listen("unix", path)
}

// Serve answers requests on ln with handle until ln is closed.
func Serve(ln net.Listener, handle func(Request) Response) {
	for {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		go func() {
			defer c.Close()
			dec, enc := json.NewDecoder(c), json.NewEncoder(c)
			for {
				var req Request
				if dec.Decode(&req) != nil || enc.Encode(handle(req)) != nil {
					return
				}
			}
		}()
	}
}

// Call sends one request to the editor at path and returns its result.
func Call(ctx context.Context, path string, req Request) (json.RawMessage, error) {
	var d net.Dialer
	c, err := d.DialContext(ctx, "unix", path)
	if err != nil {
		return nil, fmt.Errorf("%w (%v)", ErrNotRunning, err)
	}
	defer c.Close()
	if dl, ok := ctx.Deadline(); ok {
		c.SetDeadline(dl)
	}
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	if err := json.NewEncoder(c).Encode(req); err != nil {
		return nil, err
	}
	var resp Response
	if err := json.NewDecoder(c).Decode(&resp); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("reading reply from hiss: %w", err)
	}
	if resp.Error != "" {
		return nil, errors.New(resp.Error)
	}
	return resp.Result, nil
}
