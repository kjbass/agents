package agent

import "github.com/kjbass/agents/internal/llm"

// Session holds the conversation state for an agent. Messages are
// unexported — read and write through the methods so persistence
// can be swapped in later.
type Session struct {
	messages []llm.Message
}

func NewSession() *Session {
	return &Session{}
}

// Append adds a message to the conversation history.
func (s *Session) Append(msg llm.Message) {
	s.messages = append(s.messages, msg)
}

// Messages returns the full conversation history.
func (s *Session) Messages() []llm.Message {
	return s.messages
}

// Compact reduces the conversation history to stay within token limits.
// TODO: implement — summarize older messages, preserve system context.
func (s *Session) Compact() {}
