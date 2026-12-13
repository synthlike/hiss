package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/synthlike/hiss/internal/core"
	"github.com/synthlike/hiss/internal/rpc"
)

func TestSetupNamesTheBridge(t *testing.T) {
	var sb strings.Builder
	if err := runSetup(&sb); err != nil {
		t.Fatal(err)
	}
	if out := sb.String(); !strings.Contains(out, "claude mcp add --scope user hiss -- ") || !strings.Contains(out, `"mcp__hiss"`) {
		t.Errorf("setup printed %q", out)
	}
}

func TestSecondEditorListensBesideTheFirst(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "hiss-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	sock := filepath.Join(dir, "p.sock")
	first, second := core.New(core.Scratch()), core.New(core.Scratch())
	first.Root, second.Root = t.TempDir(), t.TempDir()
	ln1, err := listen(sock, first)
	if err != nil {
		t.Fatal(err)
	}
	defer ln1.Close()
	ln2, err := listen(sock, second)
	if err != nil {
		t.Fatalf("second hiss: %v", err)
	}
	defer ln2.Close()
	if got := ln2.Addr().String(); got != rpc.ExtraSocketPath(sock) {
		t.Errorf("second hiss listens on %s, want %s", got, rpc.ExtraSocketPath(sock))
	}
	if first.Msg != "" || !strings.Contains(second.Msg, "another hiss") {
		t.Errorf("messages: first %q, second %q", first.Msg, second.Msg)
	}
}

func TestEditorArgs(t *testing.T) {
	for _, tc := range []struct {
		args       []string
		path       string
		splash, ok bool
	}{
		{nil, "", true, true},
		{[]string{"main.go"}, "main.go", true, true},
		{[]string{"--no-splash"}, "", false, true},
		{[]string{"--no-splash", "main.go"}, "main.go", false, true},
		{[]string{"--no-splash", "a", "b"}, "", false, false},
		{[]string{"--help"}, "", false, false},
	} {
		if path, splash, ok := editorArgs(tc.args); path != tc.path || splash != tc.splash || ok != tc.ok {
			t.Errorf("editorArgs(%q) = %q, %t, %t", tc.args, path, splash, ok)
		}
	}
}
