package core

import (
	"testing"
	"time"
)

func TestCallFromPairsTheSession(t *testing.T) {
	e := newEditor(t, "a\n")
	if knows, empty, _ := e.Route("s1"); knows || !empty {
		t.Fatalf("before any call: knows=%v empty=%v", knows, empty)
	}
	e.CallFrom("s1")
	if knows, empty, _ := e.Route("s1"); !knows || empty || e.Caller().ID != "s1" {
		t.Errorf("after s1's call: knows=%v empty=%v caller=%v", knows, empty, e.Caller())
	}
	e.CallFrom("")
	if e.Caller() != nil || len(e.Sessions()) != 1 {
		t.Errorf("a call without a session: caller=%v, %d sessions", e.Caller(), len(e.Sessions()))
	}
}

func TestAwaiting(t *testing.T) {
	e := newEditor(t, "a\n")
	clock := time.Unix(1000, 0)
	e.now = func() time.Time { return clock }
	e.CallFrom("s1")
	e.MarkAwaiting()
	s := e.Sessions()[0]
	if !s.Awaiting(clock) || s.Awaiting(clock.Add(3*time.Second)) {
		t.Error("awaiting should last about two seconds after the last poll")
	}
}
