package llm

import "context"

// Role identifies who is speaking in a message.
type Role string

const (
	RoleSystem    Role = "system"
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
)

// Message represents a single entry in the conversation transcript.
type Message struct {
	Role        Role
	Content     string
	ToolCalls   []ToolCall
	ToolResults []ToolResult
}

// ToolCall is the LLM's request to invoke a tool.
type ToolCall struct {
	ID    string
	Name  string
	Input string // raw JSON arguments
}

// ToolResult is the output of a tool execution, fed back to the LLM.
type ToolResult struct {
	ToolCallID string
	Output     string
	IsError    bool
}

// ToolDefinition describes a tool so the LLM knows what's available.
type ToolDefinition struct {
	Name        string
	Description string
	InputSchema string // JSON Schema
}

// LLM is a dumb transport for calling an LLM provider.
// The runner decides what messages and tools to pass.
type LLM interface {
	Generate(ctx context.Context, messages []Message, tools []ToolDefinition) (Message, error)
}
