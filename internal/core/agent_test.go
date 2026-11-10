package core

import (
	"testing"
	"time"
)

func TestAgentStates(t *testing.T) {
	e := newEditor(t, "x := 1\n")
	clock := time.Unix(1000, 0)
	e.now = func() time.Time { return clock }
	hook := func(event, extra string) {
		ev := HookEvent{SessionID: "s1", Event: event}
		switch event {
		case "Notification":
			ev.NotificationType, ev.Message = extra, "Claude needs your permission"
		case "PreToolUse":
			ev.ToolName = extra
		}
		e.Hook(ev)
	}
	steps := []struct {
		event, extra string
		state        AgentState
		turn         int
	}{
		{"SessionStart", "", Idle, 0},
		{"UserPromptSubmit", "", Working, 1},
		{"Notification", "permission_prompt", Waiting, 1},
		{"PostToolUse", "", Working, 1},
		{"Stop", "", Idle, 1},
		{"UserPromptSubmit", "", Working, 2},
		{"Notification", "idle_prompt", Idle, 2},
	}
	for _, st := range steps {
		hook(st.event, st.extra)
		s := e.Sessions()[0]
		if s.State != st.state || s.Turn != st.turn {
			t.Fatalf("after %s %s: state=%s turn=%d, want %s %d", st.event, st.extra, s.State, s.Turn, st.state, st.turn)
		}
	}
	hook("SessionEnd", "")
	if len(e.Sessions()) != 0 {
		t.Error("SessionEnd should remove the session")
	}
}

func TestProposalRecordsCallerTurn(t *testing.T) {
	e := newEditor(t, "a\n")
	e.Hook(HookEvent{SessionID: "s1", Event: "UserPromptSubmit"})
	e.Hook(HookEvent{SessionID: "s2", Event: "UserPromptSubmit"})
	e.Hook(HookEvent{SessionID: "s2", Event: "UserPromptSubmit"})
	e.Hook(HookEvent{SessionID: "s2", Event: "PreToolUse", ToolName: "Bash"}) // not a hiss call
	e.Hook(HookEvent{SessionID: "s1", Event: "PreToolUse", ToolName: "mcp__hiss__propose_edit"})
	p := propose(t, e, "a", "b")
	if p.Session != "s1" || p.Turn != 1 {
		t.Fatalf("proposal session=%q turn=%d", p.Session, p.Turn)
	}
	keys(e, "] h +")
	o := e.Buf.Text.Spans(0, 1)[0].Origin
	if o.Session != "s1" || o.Turn != 1 || o.Proposal != p.ID {
		t.Errorf("origin = %+v", o)
	}
}

func TestCallFromNamesTheSession(t *testing.T) {
	e := newEditor(t, "a\nb\n")
	e.Hook(HookEvent{SessionID: "s1", Event: "UserPromptSubmit"})
	e.Hook(HookEvent{SessionID: "s2", Event: "UserPromptSubmit"})
	// s1's call arrives after s2's hook: the call's own session wins.
	e.Hook(HookEvent{SessionID: "s1", Event: "PreToolUse", ToolName: "mcp__hiss__propose_edit"})
	e.Hook(HookEvent{SessionID: "s2", Event: "PreToolUse", ToolName: "mcp__hiss__propose_edit"})
	e.CallFrom("s1")
	p1 := propose(t, e, "a", "A")
	e.CallFrom("s2")
	p2 := propose(t, e, "b", "B")
	if p1.Session != "s1" || p2.Session != "s2" {
		t.Fatalf("sessions %q %q", p1.Session, p2.Session)
	}

	e.CallFrom("s1")
	if ps := e.ProposalsBy("claude"); len(ps) != 1 || ps[0] != p1 {
		t.Errorf("s1 sees %d proposals", len(ps))
	}
	if _, err := e.Withdraw("claude", p2.ID); err == nil {
		t.Error("s1 superseded s2's proposal")
	}

	e.CallFrom("gone") // a session hooks never reported: the latest hook's stands in
	if e.Caller().ID != "s1" {
		t.Errorf("caller %q", e.Caller().ID)
	}
}

func TestAwaiting(t *testing.T) {
	e := newEditor(t, "a\n")
	clock := time.Unix(1000, 0)
	e.now = func() time.Time { return clock }
	e.Hook(HookEvent{SessionID: "s1", Event: "PreToolUse", ToolName: "mcp__hiss__await_review"})
	e.MarkAwaiting()
	s := e.Sessions()[0]
	if !s.Awaiting(clock) || s.Awaiting(clock.Add(3*time.Second)) {
		t.Error("awaiting should last about two seconds after the last poll")
	}
}
