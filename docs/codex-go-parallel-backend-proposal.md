# Codex Go Parallel Backend Proposal

> Implementation-focused rewrite of the Go backend design, based on the current Python architecture and the revised proposal.

---

## Table of Contents

1. [Architectural Reflection](#1-architectural-reflection)
2. [Goals and Non-Goals](#2-goals-and-non-goals)
3. [Core Design Decisions](#3-core-design-decisions)
4. [Step Model](#4-step-model)
5. [State Model](#5-state-model)
6. [Phase 1: Freeze](#6-phase-1-freeze)
7. [Phase 2: Parallel Cognition](#7-phase-2-parallel-cognition)
8. [Phase 3: Resolve, Commit, Cleanup, Reflect, Execute](#8-phase-3-resolve-commit-cleanup-reflect-execute)
9. [Conversation Resolution](#9-conversation-resolution)
10. [Behavioral Semantics: Python vs Go](#10-behavioral-semantics-python-vs-go)
11. [LLM Runtime Design](#11-llm-runtime-design)
12. [Project Structure](#12-project-structure)
13. [Frontend and Save Compatibility](#13-frontend-and-save-compatibility)
14. [Migration Plan](#14-migration-plan)
15. [Risk Register](#15-risk-register)

---

## 1. Architectural Reflection

The current backend is not primarily a "Python problem." It is a step-orchestration problem.

The real system bottleneck is sequential LLM I/O, but the real architecture risk is shared mutable state. In the Python version, `plan()` can mutate authoritative `Scratch` state mid-step, and conversation logic can rewrite both the initiator and the target before the target's turn runs. That behavior is tolerable in a single-threaded loop, but it does not scale to parallel execution without first making the commit boundary explicit.

The central architectural conclusion is:

1. Parallelism is only safe if Phase 2 is demoted from "state mutation" to "intent production."
2. `Scratch` must remain authoritative, but it cannot be mutated during parallel planning.
3. Every step must choose exactly one committed action per agent.
4. Schedule rewrites and current-action rewrites must be committed together.
5. `reflect()` must run only after committed state and chat cleanup are in place.

This means the correct mental model is not "port the Python functions to Go." The correct mental model is:

```
Freeze shared state
→ run per-agent cognition against a snapshot
→ resolve cross-agent conflicts
→ commit one final action per agent
→ run cleanup and reflection on committed state
→ execute movement and write frontend output
```

Go is then a good fit because it makes this boundary enforceable with explicit types, goroutines, channels, and race detection. But the state model is the real design work.

---

## 2. Goals and Non-Goals

### Goals

1. Reduce per-step wall-clock time by parallelizing the LLM-bound portion of the cognitive pipeline.
2. Preserve the existing frontend file protocol and JSON wire format.
3. Preserve saved-simulation compatibility wherever practical.
4. Make cross-agent effects auditable by moving them behind an explicit commit step.
5. Preserve the current Python semantics where they matter most:
   - chat memory enters associative memory through `perceive()` on the next step
   - `reflect()` sees committed and cleaned-up chat state
   - maze/object event maintenance happens before cognition

### Non-Goals

1. Bit-for-bit reproduction of Python behavior.
2. Preserving Python's sequential ordering bias, where late-processed agents see earlier mutations in the same step.
3. Porting Python function signatures mechanically if a better internal Go API is clearer.
4. Solving determinism. The system is already non-deterministic because of LLM calls and temperature.

---

## 3. Core Design Decisions

### Decision 1: Use a 3-phase step engine

The step engine is:

1. `Freeze`
2. `Parallel Cognition`
3. `Resolve -> Commit -> Cleanup -> Reflect -> Execute`

This keeps the concurrency boundary narrow and explicit.

### Decision 2: Parallel planning produces `TentativeAction`, not live `Scratch` mutations

The current Python `plan()` writes to `Scratch` and sometimes rewrites another agent's state through chat. That cannot survive a parallel backend. In Go, Phase 2 returns an intent object only.

### Decision 3: Commit uses one canonical Go API

The Python backend uses `scratch.add_new_action(...)`. That function is useful as a semantic reference, but it is a poor shape for the Go commit boundary because it encourages positional argument drift.

The Go design should use a single typed method:

```go
func (s *Scratch) ApplyFinalAction(final FinalAction)
```

`ApplyFinalAction` becomes the authoritative write path for Phase 3. It may internally mirror Python field assignments, but the architecture should be described in terms of the typed Go API, not the Python positional signature.

### Decision 4: Schedule patch and action selection are atomic

If a conversation overrides an agent's tentative plan, it must override both:

1. the current action fields
2. the schedule mutation that produced that action

Anything else creates a split-brain state where the committed action and `f_daily_schedule` disagree.

### Decision 5: Cleanup is split across phases

Only the `chatting_with_buffer` cooldown decrement is safe to move into `Freeze`.

It is not safe to clear `chatting_with`, `chat`, or `chatting_end_time` before `reflect()`, because the current Python `reflect()` reads those fields after `plan()` cleanup.

---

## 4. Step Model

### End-to-End Flow

```text
Step N

Phase 1: Freeze
  1. Read environment/{step}.json
  2. Clean previous object events
  3. Move persona events to new tiles
  4. Activate object events for arrived agents
  5. Decrement chatting_with_buffer cooldowns
  6. Build WorldSnapshot

Phase 2: Parallel Cognition
  For each agent, in its own goroutine:
    perceive(snapshot)
    retrieve(perceived)
    planIntent(snapshot, retrieved)
  Output: TentativeAction per agent

Phase 3: Sequential Resolution and Finalization
  3a. Resolve conversation matches
  3b. Generate conversations for matched pairs
  3c. Choose exactly one FinalAction per agent
  3d. Commit FinalAction to Scratch
  3e. Clear stale chat state for non-chat agents
  3f. Run reflect()
  3g. Run execute()
  3h. Write movement/{step}.json
```

### Key Invariants

1. Phase 2 never mutates authoritative cross-agent state.
2. Phase 3 commits at most one final action per agent.
3. `reflect()` never runs on tentative state.
4. Chat memory is not written during commit.
5. The frontend sees the same movement payload shape as it sees today.

---

## 5. State Model

### WorldSnapshot

`WorldSnapshot` is the frozen read model for Phase 2. It must include both maze state and the subset of agent state that other agents read during planning.

```go
type WorldSnapshot struct {
    Step     int
    CurrTime time.Time

    Maze   MazeSnapshot
    Agents map[string]AgentPublicState
}

type MazeSnapshot struct {
    TileEvents    map[TileCoord][]Event
    CollisionMaze [][]int
    AddressTiles  map[string][]TileCoord
}

type AgentPublicState struct {
    CurrTile           TileCoord
    ActAddress         string
    ActDescription     string
    ActStartTime       time.Time
    ActDuration        int
    ActEvent           EventTriple
    ChattingWith       string
    ChattingWithBuffer map[string]int
    PlannedPath        []TileCoord
}
```

This snapshot is required because current planning logic reads other agents' `act_address`, `act_description`, `chatting_with`, `chatting_with_buffer`, `act_start_time`, `act_duration`, and `planned_path`.

### TentativeAction

Phase 2 produces `TentativeAction`.

```go
type TentativeAction struct {
    PersonaName string

    Action ActionFields

    // Nil if this plan did not rewrite the daily schedule.
    SchedulePatch *SchedulePatch

    // Nil if the agent does not want to initiate a conversation.
    TalkIntent *TalkIntent
}

type ActionFields struct {
    Address         string
    Duration        int
    Description     string
    Pronunciatio    string
    Event           EventTriple
    ObjDescription  string
    ObjPronunciatio string
    ObjEvent        EventTriple
    StartTime       time.Time

    ChattingWith string
    Chat         []ChatMessage
    ChatEndTime  time.Time
}

type SchedulePatch struct {
    StartIndex int
    EndIndex   int
    NewEntries []ScheduleEntry
}

type TalkIntent struct {
    TargetName   string
    Priority     float64
    Context      string
    FocusedEvent *ConceptNode
}
```

### FinalAction

Phase 3 chooses `FinalAction`.

```go
type FinalAction struct {
    PersonaName string
    Action      ActionFields

    // Comes from the same source as Action.
    SchedulePatch *SchedulePatch

    // Mirrors Python's chatting_with_buffer update semantics.
    ChatBufferUpdates map[string]int
}
```

`FinalAction` exists because the chosen schedule mutation must come from the same branch as the chosen action. A matched chat pair cannot commit a normal tentative schedule patch and then separately swap in a chat action.

### Scratch Commit API

The Go backend should expose a single commit method:

```go
func (s *Scratch) ApplyFinalAction(final FinalAction) {
    s.ActAddress = final.Action.Address
    s.ActDuration = final.Action.Duration
    s.ActDescription = final.Action.Description
    s.ActPronunciatio = final.Action.Pronunciatio
    s.ActEvent = final.Action.Event

    s.ChattingWith = final.Action.ChattingWith
    s.Chat = final.Action.Chat
    if len(final.ChatBufferUpdates) > 0 {
        for name, value := range final.ChatBufferUpdates {
            s.ChattingWithBuffer[name] = value
        }
    }
    s.ChattingEndTime = final.Action.ChatEndTime

    s.ActObjDescription = final.Action.ObjDescription
    s.ActObjPronunciatio = final.Action.ObjPronunciatio
    s.ActObjEvent = final.Action.ObjEvent

    s.ActStartTime = s.CurrTime
    s.ActPathSet = false

    if final.SchedulePatch != nil {
        s.FDailySchedule = ApplySchedulePatch(
            s.FDailySchedule,
            final.SchedulePatch.StartIndex,
            final.SchedulePatch.EndIndex,
            final.SchedulePatch.NewEntries,
        )
    }
}
```

This is intentionally clearer than a direct translation of Python's positional `add_new_action(...)`.

---

## 6. Phase 1: Freeze

### Purpose

Replicate all pre-cognition world maintenance that the Python orchestrator performs, and produce the immutable snapshot used by Phase 2.

### Responsibilities

1. Read `environment/{step}.json`.
2. Clear previous cycle object-action events.
3. Move persona events from old tiles to new tiles.
4. Activate object events for agents that have arrived.
5. Decrement `chatting_with_buffer` cooldowns.
6. Build `WorldSnapshot`.

### Why only the buffer decrement moves here

The current Python cleanup at the end of `plan()` does two different jobs:

1. decrement buffer cooldowns
2. clear stale chat fields

Only the first can safely move to `Freeze`. Buffer cooldowns are read during future planning. The chat fields must remain available until `reflect()` runs in the current step.

### Phase 1 Pseudocode

```go
func (o *Orchestrator) PhaseFreeze(step int) (*WorldSnapshot, error) {
    envData, err := o.frontend.ReadEnvironment(step)
    if err != nil {
        return nil, err
    }

    for event, tile := range o.gameObjCleanup {
        o.maze.TurnEventIdle(event, tile)
    }
    o.gameObjCleanup = map[Event]TileCoord{}

    for name, pos := range envData {
        oldTile := o.personasTile[name]
        newTile := TileCoord{X: pos.X, Y: pos.Y}

        o.personasTile[name] = newTile
        o.maze.RemoveSubjectEvents(name, oldTile)
        o.maze.AddEvent(o.personas[name].Scratch.GetCurrEventAndDesc(), newTile)
    }

    for name, persona := range o.personas {
        if len(persona.Scratch.PlannedPath) == 0 {
            objEvent := persona.Scratch.GetCurrObjEventAndDesc()
            o.gameObjCleanup[objEvent] = o.personasTile[name]
            o.maze.AddEvent(objEvent, o.personasTile[name])
            o.maze.RemoveBlankObjectEvent(objEvent.Subject, o.personasTile[name])
        }
    }

    for _, persona := range o.personas {
        for target, count := range persona.Scratch.ChattingWithBuffer {
            if target != persona.Scratch.ChattingWith {
                persona.Scratch.ChattingWithBuffer[target] = count - 1
            }
        }
    }

    return o.BuildWorldSnapshot(), nil
}
```

### Phase 1 Write Set

Phase 1 is allowed to mutate:

1. live maze tile events
2. `personasTile`
3. `gameObjCleanup`
4. per-agent `chatting_with_buffer`

Nothing else.

---

## 7. Phase 2: Parallel Cognition

### Purpose

Run the agent-local cognitive work in parallel:

1. `perceive`
2. `retrieve`
3. `planIntent`

### What is parallelized

Each agent runs in its own goroutine. The goroutine may:

1. read `WorldSnapshot`
2. read and write its own memory structures
3. issue LLM requests through the shared client

The goroutine must not:

1. mutate the live maze
2. mutate another agent's memory or scratch
3. commit to `Scratch`
4. call `reflect()`

### Goroutine Fan-Out

```go
func (o *Orchestrator) PhaseCognition(snapshot *WorldSnapshot) ([]TentativeAction, error) {
    results := make([]TentativeAction, len(o.personaList))
    errs := make(chan error, len(o.personaList))

    var wg sync.WaitGroup
    for i, persona := range o.personaList {
        wg.Add(1)
        go func(idx int, p *Persona) {
            defer wg.Done()

            tentative, err := p.RunCognition(snapshot)
            if err != nil {
                errs <- err
                return
            }
            results[idx] = tentative
        }(i, persona)
    }

    wg.Wait()
    close(errs)

    if err := firstErr(errs); err != nil {
        return nil, err
    }
    return results, nil
}
```

### Per-Agent Pipeline

```go
func (p *Persona) RunCognition(snapshot *WorldSnapshot) (TentativeAction, error) {
    newDay := p.detectNewDay(snapshot.CurrTime)
    p.Scratch.CurrTime = snapshot.CurrTime

    perceived, err := p.Perceive(snapshot)
    if err != nil {
        return TentativeAction{}, err
    }

    retrieved, err := p.Retrieve(perceived)
    if err != nil {
        return TentativeAction{}, err
    }

    return p.PlanIntent(snapshot, newDay, retrieved)
}
```

### Thread-Safety Model

| Data | Access Pattern | Why Safe |
|------|----------------|----------|
| `WorldSnapshot` | Read-only by all goroutines | Immutable after creation |
| Maze live state | Not touched in Phase 2 | No concurrent writes |
| Own `AssociativeMemory` | Agent-local read/write | No cross-agent sharing |
| Own `Scratch` | Read-only except `CurrTime` | Single goroutine owns that persona |
| Shared LLM client | Concurrent request handling | Designed for shared use |

### Planning Contract

The Go version of planning should be described as:

```go
func (p *Persona) PlanIntent(
    snapshot *WorldSnapshot,
    newDay string,
    retrieved RetrievalResult,
) (TentativeAction, error)
```

Its responsibilities are:

1. run the same planning logic as Python
2. read other agents through `snapshot.Agents`
3. build a `SchedulePatch` if the daily schedule changes
4. emit a `TalkIntent` instead of initiating a conversation
5. return `TentativeAction` instead of mutating `Scratch`

---

## 8. Phase 3: Resolve, Commit, Cleanup, Reflect, Execute

### Purpose

Apply all cross-agent effects on one goroutine, in a stable order.

### Sequential Sub-Phases

1. `ResolveConversations`
2. `BuildChatOverrides`
3. `ChooseFinalActions`
4. `Commit`
5. `Cleanup`
6. `Reflect`
7. `Execute`
8. `WriteMovement`

### Phase 3 Skeleton

```go
func (o *Orchestrator) PhaseFinalize(
    snapshot *WorldSnapshot,
    tentatives []TentativeAction,
    step int,
) error {
    pairs := o.ResolveConversations(snapshot, tentatives)
    chatOverrides, err := o.BuildChatOverrides(snapshot, pairs)
    if err != nil {
        return err
    }

    finals := o.ChooseFinalActions(tentatives, chatOverrides)

    for _, final := range finals {
        persona := o.personas[final.PersonaName]
        persona.Scratch.ApplyFinalAction(final)
    }

    for _, persona := range o.personas {
        if persona.Scratch.ActEvent.Predicate != "chat with" {
            persona.Scratch.ChattingWith = ""
            persona.Scratch.Chat = nil
            persona.Scratch.ChattingEndTime = time.Time{}
        }
    }

    for _, persona := range o.personas {
        persona.Reflect()
    }

    payload := o.ExecuteAll(step)
    return o.frontend.WriteMovement(step, payload)
}
```

### Why cleanup happens here

This ordering reproduces the semantically important Python behavior:

```text
Python: plan -> cleanup -> reflect -> execute
Go:     commit -> cleanup -> reflect -> execute
```

The exact moment of commit changes. The visibility contract for `reflect()` does not.

### `ChooseFinalActions`

This function must choose exactly one `FinalAction` per agent:

1. if the agent is part of a matched conversation, use the chat-react override
2. otherwise, promote the agent's own tentative action

No agent is allowed to receive:

1. one action from the chat branch and
2. a schedule patch from the non-chat branch

That is the failure mode this design explicitly forbids.

---

## 9. Conversation Resolution

Conversation resolution is the main sequential dependency introduced by parallel planning.

### Step 1: Collect Intents

Every `TentativeAction` with `TalkIntent != nil` becomes an internal candidate:

```go
type IntentWithSource struct {
    Initiator string
    Intent    TalkIntent
}
```

The initiator is derived from `TentativeAction.PersonaName`. It does not need to be duplicated inside `TalkIntent`.

### Step 2: Match by Target

Multiple agents may target the same agent. Matching rules:

1. group intents by `TargetName`
2. sort by `Priority`
3. skip any initiator already matched
4. skip any target already matched
5. skip targets whose snapshot state already shows an ongoing chat

This should be resolved against `WorldSnapshot`, not live `Scratch`, so the selection logic stays grounded in the same frozen state used by planning.

### Step 3: Build Chat Overrides

For each matched pair:

1. generate the conversation transcript
2. compute conversation duration
3. summarize the chat
4. compute the chat-specific schedule patch for each participant
5. build one `FinalAction` per participant

That `FinalAction` must include:

1. chat action fields
2. chat schedule patch
3. `ChatBufferUpdates`

Example:

```go
func BuildChatFinalAction(
    personaName string,
    otherName string,
    summary string,
    chat []ChatMessage,
    duration int,
    patch *SchedulePatch,
    currTime time.Time,
) FinalAction {
    return FinalAction{
        PersonaName: personaName,
        Action: ActionFields{
            Address:         fmt.Sprintf("<persona> %s", otherName),
            Duration:        duration,
            Description:     summary,
            Pronunciatio:    "💬",
            Event:           EventTriple{Subject: personaName, Predicate: "chat with", Object: otherName},
            StartTime:       currTime,
            ChattingWith:    otherName,
            Chat:            chat,
            ChatEndTime:     computeChatEndTime(currTime, duration),
        },
        SchedulePatch: patch,
        ChatBufferUpdates: map[string]int{
            otherName: 800,
        },
    }
}
```

### Critical correctness rule

Phase 3 must not write chat memory to associative memory.

The current Python flow is:

1. Step N commit places chat state in `Scratch`
2. Step N+1 freeze places the chat event on the maze
3. Step N+1 `perceive()` sees the agent's own `"chat with"` event
4. `perceive()` calls `AddChat()`

The Go design preserves that flow. If chat memory is also written during Phase 3, chat entries will be duplicated.

---

## 10. Behavioral Semantics: Python vs Go

This design is protocol-compatible with the current backend, but not behaviorally identical.

### Difference A: Same-Step Visibility of Conversations

In Python, if A chats with B before B's turn runs, B sees that mutation in the same step.

In Go, B plans against snapshot state and is overridden later in Phase 3 if matched with A.

Effect:

1. B may produce a tentative plan or a `TalkIntent` that gets discarded.
2. The system becomes symmetric: every agent sees previous-step state, not an arbitrary mixture of previous-step and current-step state based on loop order.

This is an intentional semantic change.

### Difference B: Snapshot-Based Planning

Python planning reads live `personas[name].scratch`.

Go planning reads `WorldSnapshot.Agents[name]`.

Effect:

1. Go removes loop-order bias.
2. Go prevents races.
3. Go preserves a coherent read model for Phase 2.

This is also intentional.

### Preserved Behavior A: Chat Memory Timing

Chat memory still enters associative memory on the next step through `perceive()`, not during the step when the conversation is generated.

### Preserved Behavior B: Reflect Sees Cleaned-Up State

The current Python order is effectively:

```text
plan cleanup -> reflect
```

The Go order preserves the same visibility:

```text
commit -> cleanup -> reflect
```

### Preserved Behavior C: Frontend Payload

The frontend must continue to receive the same `movement/{step}.json` structure.

---

## 11. LLM Runtime Design

The LLM runtime should be shared and concurrency-safe.

### Client Shape

```go
type LLMClient struct {
    httpClient  *http.Client
    rateLimiter *rate.Limiter
    semaphore   chan struct{}

    model      string
    embedModel string
    apiKey     string
}
```

### Required Properties

1. connection pooling
2. concurrency limit
3. rate limiting
4. retry with backoff on retryable failures
5. per-request timeout
6. metrics for request counts and latency

### Position on Python asyncio vs Go

Python async would be viable for the I/O side of this workload. The reason to prefer Go is not "Python cannot do concurrency." The reason is that Go gives the architecture a better shape:

1. a natural one-goroutine-per-agent model
2. a strong typed boundary between snapshot, tentative state, and committed state
3. built-in race detection
4. simpler deployment for a long-running simulation backend

---

## 12. Project Structure

```text
generative_agents/
└── backend_go/
    ├── main.go
    ├── orchestrator/
    │   └── orchestrator.go
    ├── persona/
    │   ├── persona.go
    │   ├── perceive.go
    │   ├── retrieve.go
    │   ├── plan.go
    │   ├── reflect.go
    │   ├── converse.go
    │   └── execute.go
    ├── memory/
    │   ├── associative.go
    │   ├── spatial.go
    │   ├── scratch.go
    │   └── embedding_cache.go
    ├── world/
    │   ├── maze.go
    │   ├── snapshot.go
    │   └── pathfinder.go
    ├── llm/
    │   ├── client.go
    │   ├── prompts.go
    │   └── templates/
    ├── io/
    │   ├── frontend.go
    │   └── storage.go
    └── config/
        └── config.go
```

### Architectural Boundary by Package

1. `world/` owns the frozen read model
2. `persona/plan.go` produces `TentativeAction`, not commits
3. `memory/scratch.go` owns the final commit operation
4. `orchestrator/` owns the step order and conversation resolution
5. `io/` owns compatibility with existing files

---

## 13. Frontend and Save Compatibility

### Frontend File Protocol

The Go backend must preserve:

1. `movement/{step}.json`
2. `environment/{step}.json`
3. `curr_step.json`

### `movement/{step}.json`

The frontend expects the current nested shape:

```json
{
  "persona": {
    "Maria Lopez": {
      "movement": [58, 9],
      "pronunciatio": "😴",
      "description": "sleeping @ ...",
      "chat": null
    }
  },
  "meta": {
    "curr_time": "February 13, 2023, 07:25:30"
  }
}
```

The top-level keys must remain:

1. `persona`
2. `meta`

The backend must also keep:

1. `movement` as `[x, y]`
2. `chat` as `null` or `[[speaker, utterance], ...]`
3. `curr_time` formatted as `"%B %d, %Y, %H:%M:%S"`

### Save Compatibility

The Go backend should read and write the same serialized state format for:

1. associative memory nodes
2. embeddings cache
3. keyword strengths
4. spatial memory
5. scratch state
6. bootstrap memory

That gives two migration properties:

1. a Python save can be resumed in Go
2. a Go save can still be inspected by Python-side tooling

---

## 14. Migration Plan

### Phase A: Freeze the Contracts

1. finalize the as-is architecture doc
2. freeze the frontend payload contract
3. freeze the saved-state JSON contract
4. define the Go core types: `WorldSnapshot`, `TentativeAction`, `FinalAction`, `SchedulePatch`

Deliverable:

1. contract tests based on real Python output files

### Phase B: Sequential Go Port

Before parallelism, port the backend sequentially.

1. port maze and pathfinding
2. port memory structures
3. port prompt wrappers and templates
4. port `perceive`, `retrieve`, `plan`, `reflect`, `execute`, `converse`
5. run one agent and then all agents sequentially

Deliverable:

1. a Go backend that is still single-threaded but functionally aligned

This phase is important because it isolates "language port" risk from "parallelization" risk.

### Phase C: Introduce the Commit Protocol

1. split planning into `PlanIntent`
2. implement `WorldSnapshot`
3. implement `ApplyFinalAction`
4. implement conversation resolution
5. keep execution sequential

Deliverable:

1. a step engine that already uses the new state model, even before parallel fan-out

### Phase D: Parallelize Phase 2

1. fan out `RunCognition` with goroutines
2. keep Phase 1 and Phase 3 sequential
3. run race detector
4. benchmark step times

Deliverable:

1. the first real speedup with the architectural model already proven

### Phase E: Integration and Hardening

1. run long simulations against the existing frontend
2. validate save/load compatibility
3. add observability
4. tune concurrency and rate limits

Deliverable:

1. a production-usable Go backend

---

## 15. Risk Register

### High Risk

| Risk | Why It Matters | Mitigation |
|------|----------------|------------|
| Conversation override semantics | A target agent now plans before knowing it will be pulled into chat | Measure override frequency; keep override path explicit and testable |
| Prompt drift during port | Small prompt changes can create large behavior drift | Snapshot and diff prompt templates during the port |
| Incorrect commit API | A weak commit API can reintroduce split-brain action/schedule state | Use `ApplyFinalAction` as the only Phase 3 write path |

### Medium Risk

| Risk | Why It Matters | Mitigation |
|------|----------------|------------|
| JSON compatibility bugs | Breaks saves or frontend rendering | Add fixtures from real Python output and round-trip tests |
| Duplicate chat memory | Inflates memory and changes retrieval | Assert that only `perceive()` calls `AddChat()` |
| Rate limits | Parallel fan-out increases instantaneous request load | Use rate limiter, semaphore, retry, and metrics |
| Pathfinding drift | Different pathing changes all downstream behavior | Port the exact logic and validate on real maze data |

### Low Risk

| Risk | Why It Matters | Mitigation |
|------|----------------|------------|
| Goroutine leaks | Long simulations accumulate stuck workers | Use context cancellation and bounded concurrency |
| Frontend pacing mismatch | Backend may outrun animation loop | Preserve the existing file-based synchronization |

### Accepted Trade-Offs

1. Same-step cross-agent visibility is intentionally removed from planning.
2. Some tentative plans will be discarded when conversations override them.
3. Parallel execution increases non-determinism, but the system is already not strictly deterministic.
4. The internal Go API is allowed to diverge from Python helper signatures if it produces a safer architecture.

---

## Final Position

This proposal is not "Go for speed." It is "explicit commit protocol plus Go for concurrency."

If that order is reversed, the port will inherit Python's hidden sequencing assumptions and make them harder to debug. If that order is preserved, the backend becomes simpler to reason about than the current Python implementation, even before it becomes faster.
