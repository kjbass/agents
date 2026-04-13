package session

import (
	"context"
	"strconv"
	"sync"

	"github.com/kjbass/agents/internal/event"
	"github.com/kjbass/agents/internal/llm"
)

// Service manages session lifecycle and persistence. Currently
// in-memory with optimistic locking via version counters. This will
// be backed by a database (e.g. Postgres) for cross-pod durability —
// the in-memory map becomes a row per session, and the version
// counter becomes a database sequence or row version.
type Service struct {
	mu       sync.Mutex
	sessions map[string]*Session
	events   *event.Service
}

// NewService creates a session service. The event service is used to
// record session lifecycle events. Pass nil to disable event recording.
//
// TODO: accept database configuration. For now all sessions live in
// memory on the current process — they do not survive restarts and
// are not shared across pods.
func NewService(events *event.Service) *Service {
	return &Service{
		sessions: make(map[string]*Session),
		events:   events,
	}
}

// LoadSession returns the session for the given ID, creating an empty
// one if it doesn't exist. Each call loads a fresh copy — callers
// always start with the latest state.
//
// TODO: when database-backed, this becomes a SELECT that returns the
// session's messages and current version.
func (svc *Service) LoadSession(ctx context.Context, id string) (*Session, error) {
	svc.mu.Lock()
	defer svc.mu.Unlock()

	stored, ok := svc.sessions[id]
	if !ok {
		stored = &Session{id: id, version: "0"}
		svc.sessions[id] = stored

		ev := event.SessionCreate(event.SessionCreateData{})
		ev.SessionID = id
		svc.events.Fire(ev)
	}

	msgs := make([]llm.Message, len(stored.messages))
	copy(msgs, stored.messages)

	return &Session{
		id:       id,
		version:  stored.version,
		messages: msgs,
	}, nil
}

// Append persists a message to the session and bumps the version.
// On success the session's in-memory state is updated to match.
// Returns ErrConflict if another writer modified the session since
// it was loaded — in that case the session reloads automatically
// so in-memory state is current.
//
// TODO: when database-backed, this becomes an INSERT with a WHERE
// version = expected clause. The row-level version check replaces
// the in-memory comparison.
func (svc *Service) Append(ctx context.Context, sess *Session, msg llm.Message) error {
	svc.mu.Lock()
	defer svc.mu.Unlock()

	stored, ok := svc.sessions[sess.id]
	if !ok {
		return ErrConflict
	}

	if stored.version != sess.version {
		sess.version = stored.version
		sess.messages = make([]llm.Message, len(stored.messages))
		copy(sess.messages, stored.messages)
		return ErrConflict
	}

	stored.messages = append(stored.messages, msg)
	newVersion := strconv.Itoa(versionInt(stored.version) + 1)
	stored.version = newVersion

	sess.version = newVersion
	sess.messages = append(sess.messages, msg)
	return nil
}

func versionInt(v string) int {
	n, _ := strconv.Atoi(v)
	return n
}
