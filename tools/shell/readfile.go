package shell

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/kjbass/agents/internal/llm"
)

const ReadFileName = "read_file"

// ReadFile reads a file from disk and returns its contents.
type ReadFile struct{}

func (r *ReadFile) Definition() llm.ToolDefinition {
	return llm.ToolDefinition{
		Name:        ReadFileName,
		Description: "Read the contents of a file at the given path.",
		InputSchema: `{
			"type": "object",
			"properties": {
				"path": {"type": "string", "description": "The absolute path to the file to read"}
			},
			"required": ["path"]
		}`,
	}
}

func (r *ReadFile) Execute(_ context.Context, input string) (string, error) {
	var params struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("parse input: %w", err)
	}

	data, err := os.ReadFile(params.Path)
	if err != nil {
		return "", fmt.Errorf("read file: %w", err)
	}

	return string(data), nil
}
