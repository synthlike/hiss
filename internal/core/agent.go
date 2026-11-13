package core

import (
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type AgentState string

const (
	Idle    AgentState = "idle"
	Working AgentState = "working"
	Waiting AgentState = "waiting on you"
)

// HookAgent names the agent behind hook sessions: Claude Code, which sends
// this as its MCP client name, so it matches the name on its proposals.
const HookAgent = "claude-code"

// Session is one agent conversation, as reported by Claude Code hooks.
type Session struct {
	ID       string
	Turn     int // user prompts so far
	State    AgentState
	Note     string      // what the agent is waiting for, from its notification
	Seen     time.Time   // last hook
	awaiting time.Time   // last await_review poll
	watcher  string      // background comment watcher started when the session stopped
	watched  []*Proposal // pending when the watcher registered; it reports once all are reviewed
	greeted  bool        // told on a prompt that hiss is open
}

// Awaiting reports whether the session is blocked in await_review.
func (s *Session) Awaiting(now time.Time) bool { return now.Sub(s.awaiting) < 2*time.Second }

// HookEvent is the part of a Claude Code hook's input hiss uses.
type HookEvent struct {
	SessionID        string `json:"session_id"`
	Event            string `json:"hook_event_name"`
	NotificationType string `json:"notification_type"`
	Message          string `json:"message"`
	ToolName         string `json:"tool_name"`
	ToolInput        struct {
		FilePath string `json:"file_path"`
	} `json:"tool_input"`
}

// ownEdits are Claude Code's own file tools. Agents use them when hiss is
// closed, and sometimes when it's open; hiss rereads what they change.
var ownEdits = []string{"Edit", "MultiEdit", "Write"}

// Hook updates agent state from a hook event.
func (e *Editor) Hook(ev HookEvent) {
	if ev.SessionID == "" {
		return
	}
	if ev.Event == "SessionEnd" {
		delete(e.sessions, ev.SessionID)
		return
	}
	s := e.sessions[ev.SessionID]
	if s == nil {
		s = &Session{ID: ev.SessionID, State: Idle}
		e.sessions[ev.SessionID] = s
	}
	s.Seen = e.now()
	switch ev.Event {
	case "UserPromptSubmit":
		s.Turn++
		s.State, s.Note = Working, ""
		s.watcher = "" // the session is busy again; its watcher stands down
	case "PreToolUse":
		s.State, s.Note = Working, ""
		if strings.HasPrefix(ev.ToolName, "mcp__hiss__") {
			e.caller = s.ID
		}
	case "PostToolUse":
		s.State, s.Note = Working, ""
		if p := ev.ToolInput.FilePath; p != "" && slices.Contains(ownEdits, ev.ToolName) {
			if b := e.Find(filepath.Clean(p)); b != nil {
				e.refresh(b)
			}
		}
	case "Notification":
		switch ev.NotificationType {
		case "idle_prompt":
			s.State, s.Note = Idle, ""
		case "auth_success", "elicitation_complete", "elicitation_response":
		default:
			s.State, s.Note = Waiting, ev.Message
			e.notify(HookAgent, ev.Message)
		}
	case "Stop":
		s.State, s.Note = Idle, ""
	}
}

// Route says how the editor relates to session, so the agent's calls go to
// the hiss it pairs with: it knows the session, it has none yet, and when it
// started.
func (e *Editor) Route(session string) (knows, empty bool, started time.Time) {
	return e.sessions[session] != nil, len(e.sessions) == 0, e.started
}

// Greet reports whether session id should be told hiss is open: once per
// session for each run of hiss, on a prompt, so an agent that started while
// hiss was closed learns it can use it now.
func (e *Editor) Greet(id string) bool {
	s := e.sessions[id]
	if s == nil || s.greeted {
		return false
	}
	s.greeted = true
	return true
}

// Sessions returns live sessions, most recently active first.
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
// reported it. Without one (other agents), or with one hooks haven't reported
// (hooks not set up, or the session was cleared since the bridge started),
// the session of the latest PreToolUse hook stands in.
func (e *Editor) CallFrom(session string) {
	if e.sessions[session] != nil {
		e.caller = session
	}
}

// mine reports whether p belongs to the calling agent: the same agent and,
// when both are known, the same session.
func (e *Editor) mine(agent string, p *Proposal) bool {
	if p.Agent != agent {
		return false
	}
	s := e.Caller()
	return s == nil || p.Session == "" || p.Session == s.ID
}

// MarkAwaiting records that the calling session is waiting in await_review.
func (e *Editor) MarkAwaiting() {
	if s := e.Caller(); s != nil {
		s.awaiting = e.now()
	}
}

// Now returns the editor's clock.
func (e *Editor) Now() time.Time { return e.now() }
