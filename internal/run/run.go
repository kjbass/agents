package run

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/kjbass/agents/internal/agent"
	"github.com/kjbass/agents/internal/authz"
	"github.com/kjbass/agents/internal/event"
	"github.com/kjbass/agents/internal/llm"
	"github.com/kjbass/agents/internal/memory"
	"github.com/kjbass/agents/internal/skill"
	"github.com/kjbass/agents/internal/tool"
)

// Config describes how to bootstrap an agent.
type Config struct {
	APIKey    string
	Model     string
	AgentName string          // identifies this agent in events (e.g. "example", "oncall")
	System    string
	Tools     map[string]tool.Tool
	Policy    *authz.Policy   // nil = all tools available (no authorization)
	Events    *event.Service  // nil = creates a new event service internally
	SkillDirs []string        // directories to load skills from (merged in order)
	MemoryDir string
}

// Build creates and starts an agent from the given config. The returned
// agent is already running and ready to receive input via Send.
func Build(ctx context.Context, cfg Config) (*agent.Agent, error) {
	if cfg.APIKey == "" {
		return nil, fmt.Errorf("APIKey is required")
	}

	model := cfg.Model
	if model == "" {
		model = "claude-sonnet-4-20250514"
	}

	memoryDir := cfg.MemoryDir
	if memoryDir == "" {
		memoryDir = ".memory"
	}

	skills, err := loadSkills(cfg.SkillDirs)
	if err != nil {
		return nil, fmt.Errorf("load skills: %w", err)
	}

	mem, err := memory.NewFile(memoryDir)
	if err != nil {
		return nil, fmt.Errorf("init memory: %w", err)
	}

	events := cfg.Events
	if events == nil {
		events = event.NewService()
	}

	a := agent.New(
		llm.NewAnthropic(cfg.APIKey, model),
		cfg.AgentName,
		cfg.System,
		cfg.Tools,
		skills,
		mem,
		cfg.Policy,
		events,
	)

	a.Start(ctx)

	return a, nil
}

func loadSkills(dirs []string) ([]skill.Skill, error) {
	var skills []skill.Skill

	for _, dir := range dirs {
		if dir == "" {
			continue
		}

		entries, err := os.ReadDir(dir)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("read skills directory %s: %w", dir, err)
		}

		for _, e := range entries {
			if !e.IsDir() {
				continue
			}

			s, err := skill.LoadFromDir(filepath.Join(dir, e.Name()))
			if err != nil {
				return nil, fmt.Errorf("load skill %s: %w", e.Name(), err)
			}

			skills = append(skills, s)
		}
	}

	return skills, nil
}
