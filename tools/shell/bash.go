package shell

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"

	"github.com/kjbass/agents/internal/llm"
)

const BashName = "bash"

// Bash executes shell commands.
type Bash struct{}

func (b *Bash) Definition() llm.ToolDefinition {
	return llm.ToolDefinition{
		Name:        BashName,
		Description: "Execute a bash command and return its output.",
		InputSchema: `{
			"type": "object",
			"properties": {
				"command": {"type": "string", "description": "The bash command to execute"}
			},
			"required": ["command"]
		}`,
	}
}

func (b *Bash) Execute(ctx context.Context, input string) (string, error) {
	var params struct {
		Command string `json:"command"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("parse input: %w", err)
	}

	cmd := exec.CommandContext(ctx, "bash", "-c", params.Command)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Sprintf("%s\nerror: %s", output, err), nil
	}

	return string(output), nil
}
