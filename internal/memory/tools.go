package memory

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/kjbass/agents/internal/llm"
	"github.com/kjbass/agents/internal/tool"
)

const (
	ToolNameGet   = "get_memory"
	ToolNameWrite = "write_memory"
)

// GetTool is a tool that searches memories by query.
type GetTool struct {
	mem Memory
}

var _ tool.Tool = (*GetTool)(nil)

func NewGetTool(mem Memory) *GetTool {
	return &GetTool{mem: mem}
}

func (g *GetTool) Definition() llm.ToolDefinition {
	return llm.ToolDefinition{
		Name:        ToolNameGet,
		Description: "Search agent memories by query. Returns matching memories with full content.",
		InputSchema: `{
			"type": "object",
			"properties": {
				"query": {"type": "string", "description": "Search query to match against memory name, description, and content"}
			},
			"required": ["query"]
		}`,
	}
}

func (g *GetTool) Execute(ctx context.Context, input string) (string, error) {
	var params struct {
		Query string `json:"query"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("parse input: %w", err)
	}

	entries, err := g.mem.Get(ctx, params.Query)
	if err != nil {
		return "", fmt.Errorf("get memory: %w", err)
	}

	if len(entries) == 0 {
		return "No matching memories found.", nil
	}

	var b strings.Builder
	for _, e := range entries {
		b.WriteString("## ")
		b.WriteString(e.Name)
		b.WriteString(" (")
		b.WriteString(string(e.Type))
		b.WriteString(")\n")
		b.WriteString(e.Content)
		b.WriteString("\n\n")
	}

	return b.String(), nil
}

// WriteTool is a tool that stores a new memory.
type WriteTool struct {
	mem Memory
}

var _ tool.Tool = (*WriteTool)(nil)

func NewWriteTool(mem Memory) *WriteTool {
	return &WriteTool{mem: mem}
}

func (w *WriteTool) Definition() llm.ToolDefinition {
	return llm.ToolDefinition{
		Name:        ToolNameWrite,
		Description: "Store a new memory for future reference. Use typed memories: user (who they are), feedback (what to do/avoid), project (ongoing work context), reference (pointers to external systems).",
		InputSchema: `{
			"type": "object",
			"properties": {
				"name": {"type": "string", "description": "Short descriptive name for this memory"},
				"description": {"type": "string", "description": "One-line summary used for relevance matching"},
				"type": {"type": "string", "enum": ["user", "feedback", "project", "reference"], "description": "Memory type"},
				"content": {"type": "string", "description": "Full memory content"}
			},
			"required": ["name", "description", "type", "content"]
		}`,
	}
}

func (w *WriteTool) Execute(ctx context.Context, input string) (string, error) {
	var params struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Type        Type   `json:"type"`
		Content     string `json:"content"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("parse input: %w", err)
	}

	entry := Entry{
		Name:        params.Name,
		Description: params.Description,
		Type:        params.Type,
		Content:     params.Content,
	}

	if err := w.mem.Write(ctx, entry); err != nil {
		return "", fmt.Errorf("write memory: %w", err)
	}

	return fmt.Sprintf("Memory saved: %s", params.Name), nil
}
