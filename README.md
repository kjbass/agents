# agents

A Go framework for building AI agents. No third-party frameworks — standard library only, with direct API calls to LLM providers.

The repository is structured as a monorepo: shared framework packages under `internal/`, with individual agents as standalone binaries under `agents/`. Think microservices, but for agents.

## Quick start

```bash
export ANTHROPIC_API_KEY=your-key-here
go run ./agents/example
```

This starts the example agent with an interactive terminal. Type a message, get a response.

## Project structure

```
agents/
  internal/           # Framework (not importable outside this module)
    llm/              #   LLM interface + Anthropic provider
    tool/             #   Tool interface
    skill/            #   Skill loading + progressive disclosure
    memory/           #   Memory interface + file-based implementation
    agent/            #   Agent harness, session, run loop
    run/              #   Agent bootstrap (Build)
    frontmatter/      #   YAML frontmatter parser

  tools/              # Shared tool implementations
    shell/            #   bash, read_file

  skills/             # Shared skills (available to all agents)
    go-conventions/   #   Go coding standards

  triggers/           # Input mechanisms
    tui/              #   Interactive terminal REPL

  agents/             # Individual agents
    example/          #   Example agent

  smoketest/          # End-to-end smoke tests
    cmd/
```

## Creating an agent

Each agent is a `main.go` under `agents/<name>/`. It configures tools, skills, and a system prompt, then attaches a trigger.

```go
package main

import (
    "context"
    "os"

    "github.com/kjbass/agents/internal/run"
    "github.com/kjbass/agents/internal/tool"
    "github.com/kjbass/agents/tools/shell"
    "github.com/kjbass/agents/triggers/tui"
)

func main() {
    ctx := context.Background()

    a, err := run.Build(ctx, run.Config{
        APIKey:    os.Getenv("ANTHROPIC_API_KEY"),
        System:    "You are a helpful assistant.",
        Tools:     map[string]tool.Tool{
            shell.BashName:     &shell.Bash{},
            shell.ReadFileName: &shell.ReadFile{},
        },
        SkillDirs: []string{"skills", "agents/my-agent/skills"},
    })
    // handle err

    tui.New(a, tui.Config{}).Run(ctx)
}
```

Run it from the repository root:

```bash
go run ./agents/my-agent
```

## Core concepts

### Tools

Tools let agents take actions — run commands, read files, call APIs. Each tool implements a two-method interface: `Definition()` (describes itself to the LLM) and `Execute()` (does the work).

Shared tools live in `tools/<category>/`. Agent-specific tools go in `agents/<name>/tools/`.

### Skills

Skills are structured knowledge that agents load on demand. Each skill is a directory with a `SKILL.md` file (frontmatter + instructions) and optional reference files.

The system prompt only shows skill names and descriptions. The agent loads full content via a `load_skill` tool when needed, and can load reference files within the skill directory. This is progressive disclosure — context window is only used when relevant.

Shared skills live in `skills/`. Agent-specific skills go in `agents/<name>/skills/`.

### Memory

Agents have persistent, typed memory. The LLM can store and retrieve memories using `write_memory` and `get_memory` tools. Memory types: `user`, `feedback`, `project`, `reference`.

The system prompt includes a lightweight index of existing memories. Full content is loaded on demand.

File-based implementation by default (markdown files with frontmatter). The `Memory` interface is pluggable for other backends.

### Triggers

Triggers are how input reaches the agent. Each trigger takes a started agent and feeds it messages.

Current triggers:
- `triggers/tui/` — Interactive terminal REPL

Triggers follow a convention: `New(agent, config)`, `Run(ctx) error`, `Close() error`. No shared interface — when polymorphism is needed (e.g., YAML-driven agent config), the consumer defines it.

### Agent lifecycle

1. `run.Build(ctx, config)` bootstraps and starts the agent
2. A trigger is created with the started agent
3. `trigger.Run(ctx)` blocks, feeding input to the agent
4. The agent processes each input: calls the LLM, executes tool calls, feeds results back, repeats until the LLM responds with text

The agent maintains a session across interactions — the LLM sees the full conversation history.

## Configuration

`run.Config` fields:

| Field | Required | Default | Description |
|-------|----------|---------|-------------|
| `APIKey` | yes | | Anthropic API key |
| `Model` | no | `claude-sonnet-4-20250514` | Model to use |
| `System` | no | | System prompt |
| `Tools` | no | | Tool map |
| `SkillDirs` | no | | Skill directories to load (merged in order) |
| `MemoryDir` | no | `.memory` | Directory for persistent memory files |

## Running tests

```bash
go run ./smoketest/cmd
```

Runs end-to-end tests against the live API: tool execution, skill loading, memory read/write, and multi-turn context.
