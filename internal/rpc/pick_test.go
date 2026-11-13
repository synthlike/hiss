package rpc

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

// fakeEditor serves RouteTool on path for an editor that knows sessions and
// started at started.
func fakeEditor(t *testing.T, path string, started time.Time, sessions ...string) {
	t.Helper()
	ln, err := Listen(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go Serve(ln, func(r Request) Response {
		var in struct{ Session string }
		json.Unmarshal(r.Args, &in)
		var out Route
		out.Started, out.Empty = started, len(sessions) == 0
		for _, s := range sessions {
			out.Knows = out.Knows || s == in.Session
		}
		raw, _ := json.Marshal(out)
		return Response{Result: raw}
	})
}

func TestPickPairsSessionsWithEditors(t *testing.T) {
	primary := sockPath(t)
	base := strings.TrimSuffix(primary, ".sock")
	ctx := context.Background()
	if got := Pick(ctx, primary, "s1"); got != primary {
		t.Errorf("no editor: %s, want the first socket (Call reports it's not open)", got)
	}

	t0 := time.Now()
	fakeEditor(t, primary, t0, "s1")
	if got := Pick(ctx, primary, "s2"); got != primary {
		t.Errorf("one editor: %s, want it for every session", got)
	}

	second, third := base+"-2.sock", base+"-3.sock"
	fakeEditor(t, second, t0.Add(time.Minute))
	fakeEditor(t, third, t0.Add(2*time.Minute))
	for _, c := range []struct{ session, want, why string }{
		{"s1", primary, "the editor that knows the session"},
		{"s2", third, "the newest editor with no session"},
		{"", primary, "no session: the oldest"},
	} {
		if got := Pick(ctx, primary, c.session); got != c.want {
			t.Errorf("Pick(%q) = %s, want %s: %s", c.session, got, c.want, c.why)
		}
	}

	stale := base + "-4.sock"
	if err := os.WriteFile(stale, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	Pick(ctx, primary, "s2")
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Errorf("stale socket kept: %v", err)
	}
}

func TestPickSharesTheOldestWhenAllAreTaken(t *testing.T) {
	primary := sockPath(t)
	t0 := time.Now()
	fakeEditor(t, primary, t0, "s1")
	fakeEditor(t, strings.TrimSuffix(primary, ".sock")+"-2.sock", t0.Add(time.Minute), "s2")
	if got := Pick(context.Background(), primary, "s3"); got != primary {
		t.Errorf("Pick = %s, want the oldest editor", got)
	}
}
