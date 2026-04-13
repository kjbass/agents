package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/kjbass/agents/internal/authz"
	"github.com/kjbass/agents/internal/event"
	"github.com/kjbass/agents/internal/llm"
	"github.com/kjbass/agents/internal/memory"
	"github.com/kjbass/agents/internal/session"
	"github.com/kjbass/agents/internal/skill"
	"github.com/kjbass/agents/internal/tool"
)

const defaultMaxTurns = 10

// Agent is the long-running harness that orchestrates LLM calls, tool
// execution, and session management. Call Start to launch the run loop,
// then Send to interact.
type Agent struct {
	llm      llm.LLM
	sessions *session.Service
	tools    map[string]tool.Tool
	skills   []skill.Skill
	memory   memory.Memory
	policy   *authz.Policy
	events   *event.Service
	name     string
	system   string
	maxTurns int

	triggerC chan trigger
}

// New creates an Agent with sensible defaults. If skills are provided,
// a load_skill tool is automatically registered. If memory is provided,
// get_memory and write_memory tools are registered. Pass nil for memory
// if not needed. Pass nil for policy to allow all tools (no authorization).
// Pass nil for events to disable event recording.
func New(l llm.LLM, name string, system string, tools map[string]tool.Tool, skills []skill.Skill, mem memory.Memory, policy *authz.Policy, events *event.Service) *Agent {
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
		sessions: session.NewService(events),
		tools:    tools,
		skills:   skills,
		memory:   mem,
		policy:   policy,
		events:   events,
		name:     name,
		system:   system,
		maxTurns: defaultMaxTurns,
	}
}

type trigger struct {
	ctx       context.Context
	id        authz.Identity
	sessionID string
	input     string
	respC     chan result
}

type result struct {
	output string
	err    error
}

// Start launches the agent's run loop in a background goroutine.
// The loop processes triggers serially. Sessions are loaded fresh
// from the store on each request.
// Cancel the context to shut down the loop.
//
// TODO: process different sessions concurrently — they don't share
// state, so the serial constraint is artificial. Keep serial for now
// to avoid complexity until we need the throughput.
func (a *Agent) Start(ctx context.Context) {
	a.triggerC = make(chan trigger)

	go a.run(ctx)
}

// Send delivers input to the agent and blocks until it responds.
// The session ID determines which conversation history to use —
// sessions are created lazily on first use. The identity determines
// which tools are available for this request. An empty session ID
// is an error.
func (a *Agent) Send(ctx context.Context, id authz.Identity, sessionID string, input string) (string, error) {
	if sessionID == "" {
		return "", errors.New("session ID is required")
	}

	respC := make(chan result, 1)

	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case a.triggerC <- trigger{ctx: ctx, id: id, sessionID: sessionID, input: input, respC: respC}:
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
			output, err := a.process(t.ctx, t.id, t.sessionID, t.input)
			t.respC <- result{output: output, err: err}
		}
	}
}

func (a *Agent) process(ctx context.Context, id authz.Identity, sessionID string, input string) (string, error) {
	sess, err := a.sessions.LoadSession(ctx, sessionID)
	if err != nil {
		return "", fmt.Errorf("load session: %w", err)
	}

	if err := a.sessions.Append(ctx, sess, llm.Message{Role: llm.RoleUser, Content: input}); err != nil {
		return "", fmt.Errorf("append user message: %w", err)
	}

	emit := a.events.Emitter(a.name, sessionID, id.ID, id.Groups)
	tools := a.authorizedTools(id, emit)
	toolDefs := toolDefinitions(tools)

	for range a.maxTurns {
		start := time.Now()
		resp, err := a.llm.Generate(ctx, a.prependSystemPrompt(sess), toolDefs)
		if err != nil {
			return "", fmt.Errorf("generate: %w", err)
		}

		emit.Fire(event.LLMCall(event.LLMCallData{
			LatencyMs: time.Since(start).Milliseconds(),
			ToolCount: len(toolDefs),
		}))

		// Save LLM response before executing tools — this bumps the
		// version, narrowing the conflict window for side-effectful
		// tool calls that follow.
		if err := a.sessions.Append(ctx, sess, resp); err != nil {
			return "", fmt.Errorf("append response: %w", err)
		}

		if len(resp.ToolCalls) == 0 {
			return resp.Content, nil
		}

		results := executeToolCalls(ctx, tools, resp.ToolCalls, emit)

		// TODO: if this Append fails with ErrConflict, the tool calls
		// above already executed with real-world side effects but their
		// results won't be persisted. Future work: return a rich error
		// carrying the tool results so the caller knows what happened.
		if err := a.sessions.Append(ctx, sess, llm.Message{Role: llm.RoleUser, ToolResults: results}); err != nil {
			return "", fmt.Errorf("append tool results: %w", err)
		}
	}

	return "", fmt.Errorf("exceeded max turns (%d)", a.maxTurns)
}

// prependSystemPrompt adds the system prompt as the first message before the
// session's conversation history. The system prompt is agent configuration,
// not conversation history, so it lives on the Agent rather than the Session.
func (a *Agent) prependSystemPrompt(sess *session.Session) []llm.Message {
	sessionMsgs := sess.Messages()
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

// authorizedTools returns the subset of tools the identity is allowed to use.
// If no policy is set, all tools are available. Denied tools are recorded
// as events via the emitter.
func (a *Agent) authorizedTools(id authz.Identity, emit *event.Emitter) map[string]tool.Tool {
	if a.policy == nil {
		return a.tools
	}

	names := make([]string, 0, len(a.tools))
	for name := range a.tools {
		names = append(names, name)
	}

	allowed := a.policy.Allowed(id, names)

	filtered := make(map[string]tool.Tool, len(allowed))
	for _, name := range allowed {
		filtered[name] = a.tools[name]
	}

	for _, name := range names {
		if _, ok := filtered[name]; !ok {
			emit.Fire(event.ToolDenied(event.ToolDeniedData{Name: name}))
		}
	}

	return filtered
}

func toolDefinitions(tools map[string]tool.Tool) []llm.ToolDefinition {
	if len(tools) == 0 {
		return nil
	}

	defs := make([]llm.ToolDefinition, 0, len(tools))
	for _, t := range tools {
		defs = append(defs, t.Definition())
	}
	return defs
}

func executeToolCalls(ctx context.Context, tools map[string]tool.Tool, calls []llm.ToolCall, emit *event.Emitter) []llm.ToolResult {
	results := make([]llm.ToolResult, 0, len(calls))
	for _, tc := range calls {
		start := time.Now()
		result := executeTool(ctx, tools, tc)

		emit.Fire(event.ToolExec(event.ToolExecData{
			Name:      tc.Name,
			LatencyMs: time.Since(start).Milliseconds(),
			IsError:   result.IsError,
		}))

		if tc.Name == skill.ToolName && !result.IsError {
			fireSkillLoaded(tc.Input, emit)
		}

		results = append(results, result)
	}
	return results
}

func fireSkillLoaded(input string, emit *event.Emitter) {
	var params struct {
		Name string `json:"name"`
	}
	if json.Unmarshal([]byte(input), &params) == nil && params.Name != "" {
		emit.Fire(event.SkillLoaded(event.SkillLoadedData{Name: params.Name}))
	}
}

func executeTool(ctx context.Context, tools map[string]tool.Tool, tc llm.ToolCall) llm.ToolResult {
	t, ok := tools[tc.Name]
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
