package main

import (
	"context"
	"fmt"
	"os"

	"github.com/kjbass/agents/internal/run"
	"github.com/kjbass/agents/internal/tool"
	"github.com/kjbass/agents/tools/shell"
	"github.com/kjbass/agents/triggers/tui"
)

func main() {
	ctx := context.Background()

	a, err := run.Build(ctx, run.Config{
		APIKey: os.Getenv("ANTHROPIC_API_KEY"),
		System: "You are a helpful assistant. Use tools when needed. Be concise.",
		Tools: map[string]tool.Tool{
			shell.BashName:     &shell.Bash{},
			shell.ReadFileName: &shell.ReadFile{},
		},
		SkillDirs: []string{"skills", "agents/example/skills"},
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "build agent: %v\n", err)
		os.Exit(1)
	}

	tui.New(a, tui.Config{SessionID: "default"}).Run(ctx)
}
