# Agents

Module: `github.com/kjbass/agents`

## Design principles

These principles guide all code in this repository. They are transferable to any Go codebase.

### Interfaces are for polymorphism, not abstraction

Only introduce an interface when multiple implementations exist or are clearly imminent. This repo has exactly 3 interfaces (LLM, Tool, Memory) — each has a concrete reason for polymorphism. Everything else is a concrete struct. An interface with one implementation is indirection with no benefit.

### Services own mutations, handles are read-only

When a type needs persistence or consistency guarantees, split it into a Service (owns all mutations, enforces invariants) and a handle (read-only snapshot for callers). The handle exposes data; the Service exposes operations. Same-package access to unexported fields is a feature — the Service can manipulate the handle's internals without exporting them.

Example: `session.Service` owns `Append` with version checks. `session.Session` only exposes `ID()` and `Messages()`. Callers never mutate session state directly.

### Types do work, not expose fields

No getters. If external code needs a value from inside a type, that's a signal to rethink ownership — either the type should do the work itself, or the value should be passed through a different path. A method that just returns a field adds API surface without adding value.

### Leaf packages stay leaf

Packages that serve cross-cutting concerns (analytics, observability, events) should not import domain packages. Flatten domain types to primitives at package boundaries. This keeps the import graph clean and prevents accidental coupling.

Example: `event.Event` stores `IdentityID string` and `IdentityGroups []string` instead of `authz.Identity`. The Emitter flattens the identity at the boundary.

### Constructor functions enforce invariants

If a type has rules about valid states, a constructor function is the only way to create it. Callers never assemble the struct directly. This guarantees that every instance satisfies the type's invariants without relying on documentation or discipline.

Example: `event.LLMCall(data)` is the only way to create an LLM call event — it sets the Type and Timestamp automatically. There is no way to create an Event with a mismatched Type and Data.

### Nil-safe methods for optional dependencies

When a dependency is optional (events, memory, policy), make all methods on that type nil-safe. A nil receiver check at the top of each method lets call sites stay clean — no conditional logic, no nil guards scattered through the caller. The zero value of "no service" is a no-op, not a crash.

### Per-request scoping over global state

Context that varies per request (identity, session, agent name) should be captured once at the request boundary and flow down — not stored globally or passed as separate arguments to every function. The Emitter pattern demonstrates this: created once in `process()`, stamps every event it fires.

### Default-deny for access control

Everything is off unless explicitly turned on. Authorization rules are additive — the union of matching rules determines access, starting from nothing. This is safer than default-allow with deny overrides, which has a failure mode of accidentally granting access.

### Name for the domain, not the implementation

Package and type names reflect what they *are*, not how they're built. `event.Service` not `event.Store`. `session.Service` not `session.InMemoryMap`. The implementation can change without renaming the type. If the name includes the implementation strategy, every consumer needs updating when the strategy changes.

### Optimistic over pessimistic for cross-boundary consistency

Prefer version-based conflict detection over locks held across operations. Optimistic locking (check version at write time, retry on conflict) scales to distributed systems where holding a lock across an LLM call or network request is impractical. Design the conflict path (true-up, reload) from the start.

### Progressive disclosure

Show an index, load details on demand. This applies everywhere: system prompts show skill names and memory keys (not full content), configuration exposes what's available (not everything at once), documentation links to detail rather than inlining it. The reader/model gets orientation first, depth when needed.

## Package design

- **One domain concept per package.** `session/`, `event/`, `authz/`, `llm/` — each owns a single concept. If a package name needs "and" to describe it, split it.
- **Interface and implementations colocate.** `llm/llm.go` defines the interface, `llm/anthropic.go` implements it. They're cohesive — the interface exists because of its implementations, not in spite of them.
- **Think about import directionality.** Before creating a package, draw the import graph. Arrows should flow one way. If package A imports B and B needs something from A, one of them is in the wrong place. Flatten the dependency at the boundary rather than introducing a cycle.
- **Export only what callers need.** Unexported fields, unexported types, unexported functions — the default is private. If something is exported, there should be a caller outside the package that needs it. `session.Session` exports `ID()` and `Messages()` but not `version` or `messages` — callers have no reason to see version numbers.
- **`internal/` for framework, public directories for shared components.** Framework packages that agents compose live in `internal/`. Tools, skills, and triggers that agents choose to use live in public directories (`tools/`, `skills/`, `triggers/`). The distinction: framework is always present, components are opt-in.

## Conventions

- Standard library only. No third-party dependencies.
- 3 interfaces: LLM, Tool, Memory. Everything else is a concrete struct.
- Use typed constants for known string sets (e.g., `Role`, `memory.Type`, `event.Type`). Export name constants from each tool.
- Minimize cyclomatic complexity: early returns over if/else, switch over chains. No else when an early return will do.
- Constructor functions are the only way to create types with invariants. Callers never build structs directly when a constructor exists.
- Comments explain *why*, not *what*. If the code needs a comment to explain what it does, the code should be clearer. Comments are for intent, constraints, and non-obvious tradeoffs.
- TODOs document known limitations and future direction with enough context to act on later. A TODO without rationale is noise.
- Framework code under `internal/`. Shared tools in `tools/<category>/`, shared skills in `skills/`, triggers in `triggers/`.
- Each agent is a standalone binary under `agents/<name>/`.
- Triggers take `*agent.Agent` directly. Follow `Run(ctx) error` / `Close() error` convention.
- No shared trigger interface yet — extract one when a consumer needs polymorphism (e.g., YAML-driven agent config).
- Progressive disclosure for skills and memory: system prompt shows lightweight index, full content loaded on demand via tools.
- Skill files use YAML frontmatter parsed by `internal/frontmatter/`.
- Run all commands from the repository root. Paths in agent configs are relative to root.
- Always have a runnable example. When building a new component, create or update a binary under `agents/` or a smoketest. Eat your own dogfood — if it can't be tested end-to-end, it isn't done.

## Architecture decisions

- **LLM is a dumb transport.** The agent decides what tools/context to pass. The LLM just forwards tool definitions to the provider API.
- **Session holds conversation state, system prompt does not.** The system prompt is agent configuration, prepended before each LLM call.
- **Sessions are caller-defined, persistence is the session's concern.** Each `Send` call includes a session ID. The session store creates sessions lazily and loads fresh state on each request. Sessions persist via optimistic locking (per-step Append with version checks). The trigger decides what a session boundary means (per-user, per-conversation, per-request, etc.).
- **Events are fire-and-forget analytics, not workflow.** The event service records what happened for later analysis. It does not drive control flow. Event recording is nil-safe — the agent works identically with or without an event service.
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
