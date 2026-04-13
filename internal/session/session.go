package session

import (
	"errors"

	"github.com/kjbass/agents/internal/llm"
)

// ErrConflict is returned when an Append fails because another writer
// modified the session since it was loaded. On conflict the session
// automatically reloads from the service (true-up) so the caller has
// current state.
var ErrConflict = errors.New("session version conflict")

// Session is a read-only handle to conversation state. All mutations
// go through the Service that created it.
type Session struct {
	id       string
	version  string
	messages []llm.Message
}

// ID returns the session identifier.
func (s *Session) ID() string {
	return s.id
}

// Messages returns the full conversation history.
func (s *Session) Messages() []llm.Message {
	return s.messages
}
