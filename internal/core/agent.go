package core

import (
	"slices"
	"time"
)

// DefaultAgent names the agent behind sessions: Claude Code, which sends this
// as its MCP client name. Reviews the user starts by hand go to it.
const DefaultAgent = "claude-code"

// Session is one agent conversation, known from the session ID its MCP
// bridge reports with each call.
type Session struct {
	ID       string
	Seen     time.Time // last call
	awaiting time.Time // last await_review poll
}

// Awaiting reports whether the session is blocked in await_review.
func (s *Session) Awaiting(now time.Time) bool { return now.Sub(s.awaiting) < 2*time.Second }

// Route says how the editor relates to session, so the agent's calls go to
// the hiss it pairs with: it knows the session, it has none yet, and when it
// started.
func (e *Editor) Route(session string) (knows, empty bool, started time.Time) {
	return e.sessions[session] != nil, len(e.sessions) == 0, e.started
}

// Sessions returns the sessions that have called, most recently active first.
func (e *Editor) Sessions() []*Session {
	var ss []*Session
	for _, s := range e.sessions {
		ss = append(ss, s)
	}
	slices.SortFunc(ss, func(a, b *Session) int { return b.Seen.Compare(a.Seen) })
	return ss
}

// Caller returns the session making the current hiss tool call, or nil.
func (e *Editor) Caller() *Session { return e.sessions[e.caller] }

// CallFrom names the session making the tool call about to run, as its bridge
// reported it, and pairs this hiss with it. Without one (other agents), the
// call has no session.
func (e *Editor) CallFrom(session string) {
	e.caller = session
	if session == "" {
		return
	}
	s := e.sessions[session]
	if s == nil {
		s = &Session{ID: session}
		e.sessions[session] = s
	}
	s.Seen = e.now()
}

// MarkAwaiting records that the calling session is waiting in await_review.
func (e *Editor) MarkAwaiting() {
	if s := e.Caller(); s != nil {
		s.awaiting = e.now()
	}
}

// Now returns the editor's clock.
func (e *Editor) Now() time.Time { return e.now() }
