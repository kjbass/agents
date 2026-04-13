package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/kjbass/agents/internal/authz"
	"github.com/kjbass/agents/internal/event"
	"github.com/kjbass/agents/internal/run"
	"github.com/kjbass/agents/internal/tool"
	"github.com/kjbass/agents/tools/shell"
)

func main() {
	ctx := context.Background()

	events := event.NewService()

	a, err := run.Build(ctx, run.Config{
		APIKey:    os.Getenv("ANTHROPIC_API_KEY"),
		AgentName: "smoketest",
		System:    "You are a helpful assistant. Use tools when needed. Be very concise — one or two sentences max.",
		Tools: map[string]tool.Tool{
			shell.BashName:     &shell.Bash{},
			shell.ReadFileName: &shell.ReadFile{},
		},
		Events:    events,
		SkillDirs: []string{"skills"},
		MemoryDir: "/tmp/agents-smoketest-memory",
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "build agent: %v\n", err)
		os.Exit(1)
	}

	type test struct {
		name      string
		sessionID string
		input     string
		check     func(resp string) bool
	}

	tests := []test{
		{
			name:      "Tool: bash",
			sessionID: "main",
			input:     "Run the command 'echo hello-from-agent' using bash and tell me the output. Just the output, nothing else.",
			check:     func(resp string) bool { return strings.Contains(resp, "hello-from-agent") },
		},
		{
			name:      "Tool: read_file",
			sessionID: "main",
			input:     "Read the file go.mod and tell me just the module name.",
			check:     func(resp string) bool { return strings.Contains(resp, "kjbass/agents") },
		},
		{
			name:      "Skill: progressive disclosure",
			sessionID: "main",
			input:     "Load the go-conventions skill and tell me the first quick rule listed.",
			check:     func(resp string) bool { return strings.Contains(strings.ToLower(resp), "gofmt") },
		},
		{
			name:      "Memory: write",
			sessionID: "main",
			input:     "Remember this: the project codename is 'blue-falcon'. Save it to memory as a project memory.",
			check:     func(resp string) bool { return strings.Contains(strings.ToLower(resp), "save") || strings.Contains(strings.ToLower(resp), "memory") },
		},
		{
			name:      "Memory: read",
			sessionID: "main",
			input:     "What is the project codename? Check your memory.",
			check:     func(resp string) bool { return strings.Contains(strings.ToLower(resp), "blue-falcon") },
		},
		{
			name:      "Multi-turn context",
			sessionID: "main",
			input:     "What was the first bash command I asked you to run earlier in this conversation?",
			check:     func(resp string) bool { return strings.Contains(resp, "echo") || strings.Contains(resp, "hello") },
		},
		{
			name:      "Session isolation: seed",
			sessionID: "isolated",
			input:     "Run the command 'echo secret-isolated-value' using bash and tell me the output. Just the output, nothing else.",
			check:     func(resp string) bool { return strings.Contains(resp, "secret-isolated-value") },
		},
		{
			name:      "Session isolation: verify",
			sessionID: "main",
			input:     "Have I ever mentioned the phrase 'secret-isolated-value' in our conversation? Answer just yes or no.",
			check:     func(resp string) bool { return strings.Contains(strings.ToLower(resp), "no") },
		},
	}

	passed := 0
	for _, t := range tests {
		fmt.Printf("Testing: %s... ", t.name)
		resp, err := a.Send(ctx, authz.Identity{}, t.sessionID, t.input)
		if err != nil {
			fmt.Printf("FAIL (error: %v)\n", err)
			continue
		}

		if t.check(resp) {
			fmt.Println("PASS")
			passed++
		} else {
			fmt.Printf("FAIL\n  Response: %s\n", truncate(resp, 200))
		}
	}

	// Event verification
	eventTests := []struct {
		name  string
		query event.Query
		check func([]event.Event) bool
	}{
		{
			name:  "Event: LLM calls recorded",
			query: event.Query{Types: []event.Type{event.TypeLLMCall}},
			check: func(evs []event.Event) bool { return len(evs) > 0 },
		},
		{
			name:  "Event: tool executions recorded",
			query: event.Query{Types: []event.Type{event.TypeToolExec}},
			check: func(evs []event.Event) bool { return len(evs) > 0 },
		},
		{
			name:  "Event: bash tool tracked",
			query: event.Query{Types: []event.Type{event.TypeToolExec}, ToolName: shell.BashName},
			check: func(evs []event.Event) bool { return len(evs) > 0 },
		},
		{
			name:  "Event: skill loaded tracked",
			query: event.Query{Types: []event.Type{event.TypeSkillLoaded}},
			check: func(evs []event.Event) bool { return len(evs) > 0 },
		},
		{
			name:  "Event: session creates recorded",
			query: event.Query{Types: []event.Type{event.TypeSessionCreate}},
			check: func(evs []event.Event) bool { return len(evs) == 2 }, // "main" + "isolated"
		},
		{
			name:  "Event: agent name stamped",
			query: event.Query{AgentName: "smoketest"},
			check: func(evs []event.Event) bool { return len(evs) > 0 },
		},
		{
			name:  "Event: session filtering works",
			query: event.Query{SessionID: "isolated", Types: []event.Type{event.TypeLLMCall}},
			check: func(evs []event.Event) bool { return len(evs) >= 1 },
		},
	}

	for _, et := range eventTests {
		fmt.Printf("Testing: %s... ", et.name)
		evs := events.Query(ctx, et.query)
		if et.check(evs) {
			fmt.Println("PASS")
			passed++
		} else {
			fmt.Printf("FAIL (got %d events)\n", len(evs))
		}
	}

	total := len(tests) + len(eventTests)
	fmt.Printf("\n%d/%d tests passed\n", passed, total)

	// Cleanup
	os.RemoveAll("/tmp/agents-smoketest-memory")
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
