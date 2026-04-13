package event

import (
	"context"
	"sync"
	"time"
)

// Type identifies the kind of event.
type Type string

const (
	TypeLLMCall       Type = "llm_call"
	TypeToolExec      Type = "tool_execution"
	TypeToolDenied    Type = "tool_denied"
	TypeSkillLoaded   Type = "skill_loaded"
	TypeSessionCreate Type = "session_create"
)

// Event is the common envelope for all event types. Context fields
// (AgentName, SessionID, identity) are stamped by the Emitter that
// fires the event. The Data field holds a typed payload struct
// specific to the event Type.
type Event struct {
	Type           Type
	Timestamp      time.Time
	AgentName      string
	SessionID      string
	IdentityID     string
	IdentityGroups []string
	Data           any
}

// LLMCallData records an LLM generation call.
type LLMCallData struct {
	Model        string
	InputTokens  int
	OutputTokens int
	LatencyMs    int64
	ToolCount    int
}

// ToolExecData records a tool execution.
type ToolExecData struct {
	Name      string
	LatencyMs int64
	IsError   bool
}

// ToolDeniedData records a tool filtered by authorization.
type ToolDeniedData struct {
	Name string
}

// SkillLoadedData records a skill loaded on demand.
type SkillLoadedData struct {
	Name string
}

// SessionCreateData records a new session creation.
type SessionCreateData struct{}

// Constructors — the only way to create events. Each sets the Type
// and Timestamp; context fields are stamped later by the Emitter.

func LLMCall(data LLMCallData) Event {
	return Event{Type: TypeLLMCall, Timestamp: time.Now(), Data: data}
}

func ToolExec(data ToolExecData) Event {
	return Event{Type: TypeToolExec, Timestamp: time.Now(), Data: data}
}

func ToolDenied(data ToolDeniedData) Event {
	return Event{Type: TypeToolDenied, Timestamp: time.Now(), Data: data}
}

func SkillLoaded(data SkillLoadedData) Event {
	return Event{Type: TypeSkillLoaded, Timestamp: time.Now(), Data: data}
}

func SessionCreate(data SessionCreateData) Event {
	return Event{Type: TypeSessionCreate, Timestamp: time.Now(), Data: data}
}

// Service stores events in memory. Safe for concurrent use.
// All methods are nil-safe — calling them on a nil *Service is a no-op.
//
// TODO: back with a persistent store (e.g. Postgres, ClickHouse).
// The in-memory slice becomes rows; Query becomes SQL.
type Service struct {
	mu     sync.Mutex
	events []Event
}

// NewService creates an event service.
func NewService() *Service {
	return &Service{}
}

// Fire records an event. Nil-safe.
func (s *Service) Fire(ev Event) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, ev)
}

// Emitter creates a request-scoped emitter that stamps context fields
// onto every event it fires. Returns nil if the service is nil.
func (s *Service) Emitter(agentName, sessionID, identityID string, groups []string) *Emitter {
	if s == nil {
		return nil
	}
	return &Emitter{
		svc:            s,
		agentName:      agentName,
		sessionID:      sessionID,
		identityID:     identityID,
		identityGroups: groups,
	}
}

// Emitter stamps context fields onto events before recording them.
// All methods are nil-safe.
type Emitter struct {
	svc            *Service
	agentName      string
	sessionID      string
	identityID     string
	identityGroups []string
}

// Fire stamps the emitter's context onto the event and records it. Nil-safe.
func (e *Emitter) Fire(ev Event) {
	if e == nil {
		return
	}
	ev.AgentName = e.agentName
	ev.SessionID = e.sessionID
	ev.IdentityID = e.identityID
	ev.IdentityGroups = e.identityGroups
	e.svc.Fire(ev)
}

// Query describes filters for retrieving events. Zero-value fields
// are ignored (match all).
type Query struct {
	Types      []Type
	AgentName  string
	SessionID  string
	IdentityID string
	ToolName   string
	Since      time.Time
	Until      time.Time
}

// Query returns events matching the given filters. An empty query
// returns all events.
func (s *Service) Query(_ context.Context, q Query) []Event {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	var results []Event
	for _, ev := range s.events {
		if matchesQuery(ev, q) {
			results = append(results, ev)
		}
	}
	return results
}

func matchesQuery(ev Event, q Query) bool {
	if len(q.Types) > 0 && !containsType(q.Types, ev.Type) {
		return false
	}
	if q.AgentName != "" && ev.AgentName != q.AgentName {
		return false
	}
	if q.SessionID != "" && ev.SessionID != q.SessionID {
		return false
	}
	if q.IdentityID != "" && ev.IdentityID != q.IdentityID {
		return false
	}
	if q.ToolName != "" && !matchesToolName(ev, q.ToolName) {
		return false
	}
	if !q.Since.IsZero() && ev.Timestamp.Before(q.Since) {
		return false
	}
	if !q.Until.IsZero() && ev.Timestamp.After(q.Until) {
		return false
	}
	return true
}

func containsType(types []Type, t Type) bool {
	for _, tt := range types {
		if tt == t {
			return true
		}
	}
	return false
}

func matchesToolName(ev Event, name string) bool {
	switch d := ev.Data.(type) {
	case ToolExecData:
		return d.Name == name
	case ToolDeniedData:
		return d.Name == name
	default:
		return false
	}
}
