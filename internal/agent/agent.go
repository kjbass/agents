package agent

import (
	"context"
	"fmt"
	"strings"

	"github.com/kjbass/agents/internal/llm"
	"github.com/kjbass/agents/internal/memory"
	"github.com/kjbass/agents/internal/skill"
	"github.com/kjbass/agents/internal/tool"
)

const defaultMaxTurns = 10

// Agent is the long-running harness that orchestrates LLM calls, tool
// execution, and session management. Call Start to launch the run loop,
// then Send to interact.
type Agent struct {
	llm      llm.LLM
	tools    map[string]tool.Tool
	skills   []skill.Skill
	memory   memory.Memory
	system   string
	maxTurns int

	session  *Session
	triggerC chan trigger
}

// New creates an Agent with sensible defaults. If skills are provided,
// a load_skill tool is automatically registered. If memory is provided,
// get_memory and write_memory tools are registered. Pass nil for memory
// if not needed.
func New(l llm.LLM, system string, tools map[string]tool.Tool, skills []skill.Skill, mem memory.Memory) *Agent {
	if tools == nil {
		tools = make(map[string]tool.Tool)
	}

	if len(skills) > 0 {
		tools[skill.ToolName] = skill.NewLoader(skills)
	}

	if mem != nil {
		tools[memory.ToolNameGet] = memory.NewGetTool(mem)
		tools[memory.ToolNameWrite] = memory.NewWriteTool(mem)
	}

	return &Agent{
		llm:      l,
		tools:    tools,
		skills:   skills,
		memory:   mem,
		system:   system,
		maxTurns: defaultMaxTurns,
	}
}

type trigger struct {
	ctx   context.Context
	input string
	respC chan result
}

type result struct {
	output string
	err    error
}

// Start launches the agent's run loop in a background goroutine.
// The loop processes triggers serially within a single session.
// Cancel the context to shut down the loop.
func (a *Agent) Start(ctx context.Context) {
	a.session = NewSession()
	a.triggerC = make(chan trigger)

	go a.run(ctx)
}

// Send delivers input to the agent and blocks until it responds.
// The agent processes the input within its session, potentially making
// multiple LLM calls and tool executions before returning.
func (a *Agent) Send(ctx context.Context, input string) (string, error) {
	respC := make(chan result, 1)

	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case a.triggerC <- trigger{ctx: ctx, input: input, respC: respC}:
	}

	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case r := <-respC:
		return r.output, r.err
	}
}

func (a *Agent) run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case t := <-a.triggerC:
			output, err := a.process(t.ctx, t.input)
			t.respC <- result{output: output, err: err}
		}
	}
}

func (a *Agent) process(ctx context.Context, input string) (string, error) {
	a.session.Append(llm.Message{Role: llm.RoleUser, Content: input})

	toolDefs := a.toolDefinitions()

	for range a.maxTurns {
		resp, err := a.llm.Generate(ctx, a.prependSystemPrompt(), toolDefs)
		if err != nil {
			return "", fmt.Errorf("generate: %w", err)
		}

		a.session.Append(resp)

		if len(resp.ToolCalls) == 0 {
			return resp.Content, nil
		}

		results := a.executeToolCalls(ctx, resp.ToolCalls)
		a.session.Append(llm.Message{
			Role:        llm.RoleUser,
			ToolResults: results,
		})
	}

	return "", fmt.Errorf("exceeded max turns (%d)", a.maxTurns)
}

// prependSystemPrompt adds the system prompt as the first message before the
// session's conversation history. The system prompt is agent configuration,
// not conversation history, so it lives on the Agent rather than the Session.
func (a *Agent) prependSystemPrompt() []llm.Message {
	sessionMsgs := a.session.Messages()
	system := a.buildSystemPrompt()

	if system == "" {
		return sessionMsgs
	}

	messages := make([]llm.Message, 0, len(sessionMsgs)+1)
	messages = append(messages, llm.Message{Role: llm.RoleSystem, Content: system})
	return append(messages, sessionMsgs...)
}

// buildSystemPrompt combines the base system prompt with a brief listing of
// available skills and a memory index. Full content for both is loaded on
// demand via their respective tools (progressive disclosure).
func (a *Agent) buildSystemPrompt() string {
	var b strings.Builder
	b.WriteString(a.system)

	if len(a.skills) > 0 {
		b.WriteString("\n\n## Available Skills\n")
		b.WriteString("Use the load_skill tool to get full instructions. ")
		b.WriteString("You can also load specific reference files within a skill.\n")

		for _, s := range a.skills {
			b.WriteString("- ")
			b.WriteString(s.Name)
			b.WriteString(": ")
			b.WriteString(s.Description)
			b.WriteString("\n")
		}
	}

	if a.memory != nil {
		a.appendMemoryIndex(&b)
	}

	return b.String()
}

// appendMemoryIndex adds a lightweight memory summary to the system prompt.
// The LLM sees what memories exist and can use get_memory for full content.
func (a *Agent) appendMemoryIndex(b *strings.Builder) {
	entries, err := a.memory.List(context.Background())
	if err != nil || len(entries) == 0 {
		return
	}

	b.WriteString("\n\n## Memory\n")
	b.WriteString("Use get_memory to retrieve full content. Use write_memory to store new memories.\n")

	for _, e := range entries {
		b.WriteString("- ")
		b.WriteString(e.Name)
		b.WriteString(" (")
		b.WriteString(string(e.Type))
		b.WriteString("): ")
		b.WriteString(e.Description)
		b.WriteString("\n")
	}
}

func (a *Agent) toolDefinitions() []llm.ToolDefinition {
	if len(a.tools) == 0 {
		return nil
	}

	defs := make([]llm.ToolDefinition, 0, len(a.tools))
	for _, t := range a.tools {
		defs = append(defs, t.Definition())
	}
	return defs
}

func (a *Agent) executeToolCalls(ctx context.Context, calls []llm.ToolCall) []llm.ToolResult {
	results := make([]llm.ToolResult, 0, len(calls))
	for _, tc := range calls {
		results = append(results, a.executeTool(ctx, tc))
	}
	return results
}

func (a *Agent) executeTool(ctx context.Context, tc llm.ToolCall) llm.ToolResult {
	t, ok := a.tools[tc.Name]
	if !ok {
		return llm.ToolResult{
			ToolCallID: tc.ID,
			Output:     fmt.Sprintf("unknown tool: %s", tc.Name),
			IsError:    true,
		}
	}

	output, err := t.Execute(ctx, tc.Input)
	if err != nil {
		return llm.ToolResult{
			ToolCallID: tc.ID,
			Output:     err.Error(),
			IsError:    true,
		}
	}

	return llm.ToolResult{
		ToolCallID: tc.ID,
		Output:     output,
	}
}
