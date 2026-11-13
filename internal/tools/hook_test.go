package tools

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/synthlike/hiss/internal/core"
	"github.com/synthlike/hiss/internal/rpc"
)

func TestHookSaysHissIsOpenOncePerSession(t *testing.T) {
	ed := core.New(core.Scratch())
	prompt := func(session string) string {
		r := Exec(ed, rpc.Request{Tool: "hook", Args: json.RawMessage(
			`{"session_id":"` + session + `","hook_event_name":"UserPromptSubmit"}`)})
		var out HookOut
		if err := json.Unmarshal(r.Result, &out); err != nil {
			t.Fatalf("%s (%s): %v", r.Result, r.Error, err)
		}
		return out.Text()
	}
	if got := prompt("s1"); !strings.Contains(got, "hiss is open") {
		t.Errorf("first prompt = %q, want the agent told hiss is open", got)
	}
	if got := prompt("s1"); got != "" {
		t.Errorf("second prompt = %q, want nothing", got)
	}
	if got := prompt("s2"); !strings.Contains(got, "hiss is open") {
		t.Errorf("another session's first prompt = %q", got)
	}
}

func TestHookRereadsFilesClaudeEditsItself(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.go")
	if err := os.WriteFile(path, []byte("x := 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	b, err := core.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ed := core.New(b)
	if err := os.WriteFile(path, []byte("x := 2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	in, _ := json.Marshal(map[string]any{"session_id": "s1", "hook_event_name": "PostToolUse",
		"tool_name": "Edit", "tool_input": map[string]any{"file_path": path}})
	Exec(ed, rpc.Request{Tool: "hook", Args: in})
	if got := b.Text.String(); got != "x := 2\n" {
		t.Errorf("buffer = %q after Claude's own Edit, want the file reread", got)
	}
}
