package tool

import (
	"context"

	"github.com/kjbass/agents/internal/llm"
)

// Tool is something the agent can invoke to take action.
type Tool interface {
	Definition() llm.ToolDefinition
	Execute(ctx context.Context, input string) (string, error)
}
