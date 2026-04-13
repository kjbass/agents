# Agents

Module: `github.com/kjbass/agents`

## Conventions

- Standard library only. No third-party dependencies.
- 3 interfaces: LLM, Tool, Memory. Everything else is a concrete struct.
- Use typed constants for known string sets (e.g., `Role`, `memory.Type`). Export name constants from each tool.
- Minimize cyclomatic complexity: early returns over if/else, switch over chains.
- Framework code under `internal/`. Shared tools in `tools/<category>/`, shared skills in `skills/`, triggers in `triggers/`.
- Each agent is a standalone binary under `agents/<name>/`.
- Triggers take `*agent.Agent` directly. Follow `Run(ctx) error` / `Close() error` convention.
- No shared trigger interface yet — extract one when a consumer needs polymorphism (e.g., YAML-driven agent config).
- Progressive disclosure for skills and memory: system prompt shows lightweight index, full content loaded on demand via tools.
- Skill files use YAML frontmatter parsed by `internal/frontmatter/`.
- Run all commands from the repository root. Paths in agent configs are relative to root.

## Architecture decisions

- **LLM is a dumb transport.** The agent decides what tools/context to pass. The LLM just forwards tool definitions to the provider API.
- **Session holds conversation state, system prompt does not.** The system prompt is agent configuration, prepended before each LLM call.
- **Sessions are caller-defined, persistence is the session's concern.** Each `Send` call includes a session ID. The session store creates sessions lazily and loads fresh state on each request. Sessions persist via optimistic locking (per-step Append with version checks). The trigger decides what a session boundary means (per-user, per-conversation, per-request, etc.).
- **`run.Build` is the only public function** in the run package. It bootstraps and returns a started agent.
- **Working toward YAML-driven agent definitions.** Current design avoids decisions that would block replacing `main.go` with config files.

## Key file locations

- Agent bootstrap: `internal/run/run.go`
- Agent loop: `internal/agent/agent.go`
- Session + service: `internal/session/session.go`, `internal/session/service.go`
- LLM types + Anthropic provider: `internal/llm/llm.go`, `internal/llm/anthropic.go`
- Tool interface: `internal/tool/tool.go`
- Authorization: `internal/authz/authz.go`
- Skill loader: `internal/skill/loader.go`
- Memory interface + file impl: `internal/memory/memory.go`, `internal/memory/file.go`
- Memory/skill tools (auto-registered): `internal/memory/tools.go`, `internal/skill/loader.go`
- Event service: `internal/event/event.go`
- Smoketest: `smoketest/cmd/main.go`

## Future work

- Concurrent per-session processing (sessions are independent, serial constraint is artificial)
- YAML-driven agent definitions (replace main.go with config files)
- Additional triggers: webhook, cron
- **Database-backed session store.** Replace in-memory store with Postgres (or similar). Per-step saves and optimistic locking are already wired in — the store just needs a real backend. On conflict after tool execution, surface a rich error carrying the tool results rather than silently discarding them.
- Session compaction (summarize old messages for token limits)
- Async/parallel trigger processing (potentially Temporal)
- Vector-based memory search
- Session lifecycle management (TTL, eviction)
- **Persistent event store.** Replace in-memory event storage with a durable backend (e.g. Postgres, ClickHouse). The Service/Emitter/Query API is stable — the backend is the only moving part. Consider async Fire (buffered channel + background flush) for throughput.
- Event enrichment: populate LLMCallData.Model and token counts when LLM response metadata is available
