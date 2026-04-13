package skill

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/kjbass/agents/internal/llm"
	"github.com/kjbass/agents/internal/tool"
)

// ToolName is the name of the load_skill tool registered with the agent.
const ToolName = "load_skill"

// Loader is a tool that returns skill content on demand. Call with just
// a name to get the SKILL.md body. Add a file parameter to load a specific
// reference file within the skill directory.
type Loader struct {
	skills map[string]*Skill
}

// Verify Loader implements tool.Tool at compile time.
var _ tool.Tool = (*Loader)(nil)

// NewLoader creates a Loader from a set of skills.
func NewLoader(skills []Skill) *Loader {
	m := make(map[string]*Skill, len(skills))
	for i := range skills {
		m[skills[i].Name] = &skills[i]
	}
	return &Loader{skills: m}
}

func (l *Loader) Definition() llm.ToolDefinition {
	return llm.ToolDefinition{
		Name:        ToolName,
		Description: "Load a skill's instructions, or a specific reference file within a skill. Call with just a name to get the main instructions. Add a file parameter to load a reference file mentioned in those instructions.",
		InputSchema: `{
			"type": "object",
			"properties": {
				"name": {"type": "string", "description": "The name of the skill to load"},
				"file": {"type": "string", "description": "A reference file within the skill directory (e.g. patterns.md)"}
			},
			"required": ["name"]
		}`,
	}
}

func (l *Loader) Execute(_ context.Context, input string) (string, error) {
	var params struct {
		Name string `json:"name"`
		File string `json:"file"`
	}
	if err := json.Unmarshal([]byte(input), &params); err != nil {
		return "", fmt.Errorf("parse input: %w", err)
	}

	sk, ok := l.skills[params.Name]
	if !ok {
		return fmt.Sprintf("unknown skill: %s", params.Name), nil
	}

	if params.File == "" {
		content := sk.Content
		if dir := sk.Dir(); dir != "" {
			content = "Skill directory: " + dir + "\n\n" + content
		}
		return content, nil
	}

	return sk.ReadFile(params.File)
}
