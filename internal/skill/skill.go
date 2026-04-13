package skill

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/kjbass/agents/internal/frontmatter"
)

// Skill provides additional knowledge or instructions to the agent.
// A skill is a directory containing a SKILL.md (with frontmatter) and
// optional reference files. The system prompt only shows Name + Description.
// The LLM loads Content (SKILL.md body) on demand, and can load reference
// files from the skill directory as needed.
type Skill struct {
	Name        string
	Description string
	Content     string // SKILL.md body — loaded on first invocation
	dir         string // directory path for reference files
}

// LoadFromDir reads a skill from a directory containing a SKILL.md file.
// The SKILL.md must have YAML-style frontmatter with name and description.
//
// Example directory:
//
//	go-conventions/
//	  SKILL.md        # frontmatter + overview
//	  patterns.md     # reference file
//	  testing.md      # reference file
//
// Example SKILL.md:
//
//	---
//	name: go-conventions
//	description: Go coding standards and idioms for this project
//	---
//
//	## Quick start
//	Always use gofmt. Prefer standard library.
//
//	## References
//	- See [patterns.md](patterns.md) for common patterns
//	- See [testing.md](testing.md) for testing conventions
func LoadFromDir(path string) (Skill, error) {
	skillFile := filepath.Join(path, "SKILL.md")
	data, err := os.ReadFile(skillFile)
	if err != nil {
		return Skill{}, fmt.Errorf("read SKILL.md: %w", err)
	}

	doc := frontmatter.Parse(string(data))

	name := doc.Fields["name"]
	if name == "" {
		name = filepath.Base(path)
	}

	return Skill{
		Name:        name,
		Description: doc.Fields["description"],
		Content:     doc.Body,
		dir:         path,
	}, nil
}

// Dir returns the skill's directory path, or empty string if the skill
// was created inline without a directory.
func (s *Skill) Dir() string {
	return s.dir
}

// ReadFile reads a reference file from the skill directory.
func (s *Skill) ReadFile(name string) (string, error) {
	if s.dir == "" {
		return "", fmt.Errorf("skill %q has no directory", s.Name)
	}

	data, err := os.ReadFile(filepath.Join(s.dir, name))
	if err != nil {
		return "", fmt.Errorf("read skill file: %w", err)
	}

	return string(data), nil
}
