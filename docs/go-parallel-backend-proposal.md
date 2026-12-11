# Go Parallel Backend: Design Proposal

> Replacing the sequential Python backend with a concurrent Go implementation
> to achieve ~12-25x simulation speedup via goroutine-based agent parallelism.

---

## Table of Contents

1. [Motivation](#1-motivation)
2. [Architecture Overview: 3-Phase Step Model](#2-architecture-overview-3-phase-step-model)
3. [Phase 1: Freeze (Sequential)](#3-phase-1-freeze-sequential)
4. [Phase 2: Cognition (Parallel)](#4-phase-2-cognition-parallel)
5. [Phase 3: Resolve, Commit, Reflect, Execute (Sequential)](#5-phase-3-resolve-commit-reflect-execute-sequential)
6. [Conversation Resolution Strategy](#6-conversation-resolution-strategy)
7. [Behavioral Semantics: Python vs Go](#7-behavioral-semantics-python-vs-go)
8. [LLM Client Design](#8-llm-client-design)
9. [Go Project Structure](#9-go-project-structure)
10. [Data Structures](#10-data-structures)
11. [Frontend Compatibility](#11-frontend-compatibility)
12. [Migration Strategy](#12-migration-strategy)
13. [Risk Assessment](#13-risk-assessment)

---

## 1. Motivation

### Current Performance

The Python backend processes 25 agents **sequentially**. Each agent's cognitive pipeline makes 5-40+ LLM API calls per step:

```
Current (Python, sequential):

Step N: Agent 1 [5-30s] → Agent 2 [5-30s] → ... → Agent 25 [5-30s]
        ═══════════════════════════════════════════════════════════
        Total: 125-750s per step

Full week (60,480 steps): 87-525 days of wall-clock time
```

This makes a full simulated week impractical. The bottleneck is **not** compute — it's waiting on sequential HTTP round-trips to the OpenAI API.

### Target Performance

```
Proposed (Go, parallel):

Step N: ┌─ Agent 1  [5-30s] ─┐
        │  Agent 2  [5-30s]  │
        │  Agent 3  [5-30s]  │  Wall clock: max(agents) = 5-30s
        │  ...               │
        └─ Agent 25 [5-30s] ─┘
        ════════════════════
        Total: 10-40s per step

Full week (60,480 steps): 7-28 days of wall-clock time
```

**Expected speedup: ~12-25x** on LLM-bound steps.

### Why Go

| Factor | Go | Rust | Python (asyncio) |
|--------|-----|------|-------------------|
| Concurrency model | Goroutines + channels (trivial to spawn 25) | async/tokio (more complex) | asyncio (viable for I/O-bound work, but shared-state concurrency is error-prone) |
| Learning curve | Moderate | Steep (borrow checker) | N/A (current language) |
| HTTP client | `net/http` with connection pooling built-in | `reqwest` (good, but more boilerplate) | `aiohttp` (capable, but no static typing for concurrent data structures) |
| JSON handling | `encoding/json` (struct tags) | `serde` (powerful but verbose) | Native |
| Deployment | Single static binary | Single static binary | Requires Python + deps |
| Development speed | Fast iteration for research code | Slower due to type system strictness | Fastest |
| Concurrency bugs | Manageable with channels, detected by `-race` | Prevented at compile time | No compile-time data-race detection |

**Note on Python asyncio:** The bottleneck is network I/O, not CPU, so Python asyncio is technically viable for parallelizing LLM calls. However, Go is preferred for: (1) cleaner concurrency boundaries via goroutines and channels, (2) `go test -race` for detecting data races, (3) single-binary deployment for long-running research simulations, and (4) static typing that makes the WorldSnapshot / TentativeAction / Commit boundary enforceable at compile time.

**Decision: Go** — best balance of concurrency ergonomics and development speed for a research project. Goroutines map naturally to "one goroutine per agent," and channels provide clean Phase 2 → Phase 3 coordination.

---

## 2. Architecture Overview: 3-Phase Step Model

The key insight from the [as-is architecture analysis](./as-is-architecture.md) is that inter-agent dependencies cluster into three categories:

1. **Pre-cognition** — Shared world state (maze + all agents' public state) must be frozen before agents perceive
2. **Cognition** — Each agent's perceive/retrieve/planIntent pipeline reads the frozen snapshot + own memory
3. **Post-cognition** — Conversations must be resolved, actions committed to Scratch, and movement executed

This maps to a 3-phase architecture:

```
┌──────────────────────────────────────────────────────────────────────────┐
│                           SIMULATION STEP                                │
│                                                                          │
│  PHASE 1: FREEZE (sequential, single goroutine)                         │
│  ┌────────────────────────────────────────────────────────────────────┐  │
│  │ 1. Clean up previous cycle's object events                         │  │
│  │ 2. Move persona events from old tiles to new tiles                 │  │
│  │ 3. Activate object events for arrived agents                       │  │
│  │ 4. Decrement chatting_with_buffer cooldowns                        │  │
│  │ 5. Build WorldSnapshot (maze state + all agents' public state)     │  │
│  └────────────────────────────────────────────────────────────────────┘  │
│                              │                                           │
│                              ▼                                           │
│  PHASE 2: COGNITION (parallel, one goroutine per agent)                 │
│  ┌───────────────┐ ┌───────────────┐           ┌───────────────┐        │
│  │   Agent 1     │ │   Agent 2     │    ...    │   Agent 25    │        │
│  │               │ │               │           │               │        │
│  │  perceive     │ │  perceive     │           │  perceive     │        │
│  │  retrieve     │ │  retrieve     │           │  retrieve     │        │
│  │  planIntent   │ │  planIntent   │           │  planIntent   │        │
│  │               │ │               │           │               │        │
│  │  Output:      │ │  Output:      │           │  Output:      │        │
│  │  Tentative    │ │  Tentative    │           │  Tentative    │        │
│  │  Action +     │ │  Action +     │           │  Action +     │        │
│  │  TalkIntent?  │ │  TalkIntent?  │           │  TalkIntent?  │        │
│  └───────┬───────┘ └───────┬───────┘           └───────┬───────┘        │
│          │                 │                            │                │
│          └─────────────────┴──────────┬─────────────────┘                │
│                                       ▼                                  │
│  PHASE 3: RESOLVE, COMMIT, REFLECT, EXECUTE (sequential)               │
│  ┌────────────────────────────────────────────────────────────────────┐  │
│  │ 3a. Resolve conversation conflicts (priority matching)             │  │
│  │ 3b. Generate conversations for matched pairs (sequential, atomic)  │  │
│  │ 3c. Commit: promote FinalAction → Scratch via AddNewAction()       │  │
│  │     (chat-react actions replace tentative actions for matched)      │  │
│  │ 3d. Chat state cleanup (clear chatting_with/chat/chatting_end_time │  │
│  │     for agents whose committed action is not "chat with")          │  │
│  │ 3e. Reflect: run reflect() for each agent (sees committed state)   │  │
│  │ 3f. Execute pathfinding, write movement/{step}.json                │  │
│  └────────────────────────────────────────────────────────────────────┘  │
│                                                                          │
│  * planIntent does NOT call AddNewAction() — returns TentativeAction     │
│  * planIntent reads other agents via WorldSnapshot, not live Scratch     │
│  * reflect() runs AFTER commit so it sees the same state as in Python    │
│  * conversations deferred to Phase 3 (see Section 7 for trade-offs)      │
└──────────────────────────────────────────────────────────────────────────┘
```

---

## 3. Phase 1: Freeze (Sequential)

**Purpose:** Establish a consistent world snapshot — including both maze state and all agents' public state — before parallel cognition begins.

Phase 1 must replicate all pre-cognition maintenance that the Python orchestrator performs (reverie.py:330-368) plus the chat state lifecycle cleanup that Python does at the end of `plan()` (plan.py:991-1005). Relocating the cleanup to the start of the next step is safe because no code reads that state between the end of `plan()` and the start of the next step.

**Operations (single goroutine):**

```go
func (o *Orchestrator) PhaseFreeze(step int) *WorldSnapshot {
    // 1. Read frontend output
    envData := o.readEnvironmentJSON(step)

    // 2. Clean up previous cycle's object events (reverie.py:333-337)
    //    Turn all object action events back to their idle/blank form.
    for event, tile := range o.gameObjCleanup {
        o.maze.TurnEventIdle(event, tile)
    }
    o.gameObjCleanup = make(map[Event]TileCoord)

    // 3. Move persona events from old tiles to new tiles (reverie.py:341-353)
    //    Each persona's current event descriptor is removed from the old tile
    //    and added to the new tile.
    for name, pos := range envData {
        oldTile := o.personasTile[name]
        newTile := TileCoord{pos.X, pos.Y}
        o.personasTile[name] = newTile
        o.maze.RemoveSubjectEvents(name, oldTile)
        o.maze.AddEvent(o.personas[name].Scratch.GetCurrEventAndDesc(), newTile)
    }

    // 4. Activate object events for arrived agents (reverie.py:357-368)
    //    When a persona has no planned_path left, it has arrived. We add the
    //    object action event and remove the blank placeholder.
    for name, persona := range o.personas {
        if len(persona.Scratch.PlannedPath) == 0 {
            objEvent := persona.Scratch.GetCurrObjEventAndDesc()
            o.gameObjCleanup[objEvent] = o.personasTile[name]
            o.maze.AddEvent(objEvent, o.personasTile[name])
            blank := Event{Subject: objEvent.Subject} // (object_name, None, None, None)
            o.maze.RemoveEvent(blank, o.personasTile[name])
        }
    }

    // 5. Decrement chatting_with_buffer cooldowns (plan.py:1002-1005)
    //    In Python this runs at the end of plan(). Safe to relocate here
    //    because buffers are only read by lets_talk() during the NEXT step.
    //
    //    NOTE: chatting_with/chat/chatting_end_time clearing is NOT done here.
    //    Those fields must remain visible to reflect() in Phase 3e.
    //    They are cleared in Phase 3d after commit, before reflect.
    for _, persona := range o.personas {
        for targetName, count := range persona.Scratch.ChattingWithBuffer {
            if targetName != persona.Scratch.ChattingWith {
                persona.Scratch.ChattingWithBuffer[targetName] = count - 1
            }
        }
    }

    // 6. Build WorldSnapshot (frozen maze + all agents' public state)
    return o.buildWorldSnapshot()
}
```

**Shared state written:** Maze tile events (additions/removals), per-agent buffer cooldowns
**Output:** `WorldSnapshot` — immutable copy of maze state AND all agents' public state for Phase 2

**What is safe to relocate to Phase 1:** The `chatting_with_buffer` cooldown decrement (plan.py:1002-1005). Only read during the next step's planning.

**What is NOT safe to relocate past reflect():** Clearing `chatting_with`, `chat`, `chatting_end_time` (plan.py:994-997). These are read by post-chat reflection (reflect.py:190-244). In Go, they are cleared in Phase 3d after commit but before reflect, preserving the Python ordering: plan cleanup → reflect.

### WorldSnapshot Design

The snapshot must capture everything that another agent's cognitive pipeline might read during Phase 2. This goes beyond maze tile events — `plan.lets_talk()` reads the target's `act_address`, `act_description`, `chatting_with`, and `chatting_with_buffer` (plan.py:715-738), and `lets_react()` reads `act_start_time`, `act_duration`, and `act_address` (plan.py:746-782).

```go
type WorldSnapshot struct {
    // Maze state (immutable after creation)
    TileEvents    map[TileCoord][]Event       // frozen event sets per tile
    CollisionMaze [][]int                      // pointer to original (never modified mid-step)
    AddressTiles  map[string][]TileCoord       // pointer to original (never modified mid-step)

    // Per-agent public state (frozen copy of fields other agents read)
    AgentStates   map[string]AgentPublicState
}

// AgentPublicState contains the subset of Scratch fields that other agents'
// cognitive pipelines read. Frozen at the start of each step.
type AgentPublicState struct {
    CurrTile           TileCoord
    ActAddress         string
    ActDescription     string
    ActStartTime       time.Time
    ActDuration        int
    ActEvent           EventTriple
    ChattingWith       string
    ChattingWithBuffer map[string]int  // deep copy — plan reads target's buffer
    PlannedPath        []TileCoord     // lets_react checks if path is empty
}
```

**Why not just freeze the maze?** Because `plan.lets_talk()` and `plan.lets_react()` read other agents' Scratch fields directly. Without freezing those, Phase 2 would either read live mutable state (race condition) or stop reading them (behavior change). The `WorldSnapshot` makes the freeze boundary explicit.

---

## 4. Phase 2: Cognition (Parallel)

**Purpose:** Run perceive, retrieve, and planIntent for all 25 agents concurrently. Each agent produces a `TentativeAction` — a proposed action that has **not yet been committed** to Scratch. The action is promoted to a `FinalAction` in Phase 3 after conversation resolution. Reflect is deferred to Phase 3 because it reads committed Scratch state.

### Goroutine Model

```go
func (o *Orchestrator) PhaseCognition(snapshot *WorldSnapshot, currTime time.Time) []TentativeAction {
    results := make([]TentativeAction, len(o.personas))
    var wg sync.WaitGroup

    for i, persona := range o.personaList {
        wg.Add(1)
        go func(idx int, p *Persona) {
            defer wg.Done()
            results[idx] = p.RunCognition(snapshot, currTime)
        }(i, persona)
    }

    wg.Wait()
    return results
}
```

### TentativeAction and FinalAction

Phase 2 produces `TentativeAction`. Phase 3 chooses exactly **one** `FinalAction` per agent — either the tentative action or a chat-react override. This ensures a single, coherent action+schedule artifact is committed per agent.

```go
// TentativeAction is the proposed output of Phase 2. NOT yet committed.
// Phase 3 may replace it entirely if the agent is pulled into a conversation.
type TentativeAction struct {
    PersonaName     string

    // Action fields (mirrors Scratch.AddNewAction parameters)
    Address         string          // act_address
    Duration        int             // act_duration (minutes)
    Description     string          // act_description
    Pronunciatio    string          // emoji
    Event           EventTriple     // act_event (subject, predicate, object)
    ObjDescription  string          // act_obj_description
    ObjPronunciatio string          // act_obj_pronunciatio
    ObjEvent        EventTriple     // act_obj_event
    StartTime       time.Time       // act_start_time

    // Chat fields (nil for non-chat actions)
    ChattingWith    string
    Chat            []ChatMessage
    ChatEndTime     time.Time

    // Schedule: the resulting f_daily_schedule after plan's modifications.
    // This is a range replacement: Schedule[StartIdx:EndIdx] = NewEntries.
    // Nil if plan did not modify the schedule.
    SchedulePatch   *SchedulePatch

    // Conversation intent (resolved in Phase 3)
    TalkIntent      *TalkIntent     // nil if no desire to talk
}

// SchedulePatch represents a slice replacement on f_daily_schedule,
// matching Python's `f_daily_schedule[start_index:end_index] = ret`
// (plan.py:844, used in both _determine_action and _create_react).
type SchedulePatch struct {
    StartIndex  int
    EndIndex    int
    NewEntries  []ScheduleEntry
}

// FinalAction is the committed output per agent. Phase 3 selects exactly one
// per agent: either the TentativeAction or a chat-react override. Both the
// action fields AND the schedule patch come from the same source.
type FinalAction struct {
    TentativeAction  // embeds all action fields
}

type TalkIntent struct {
    TargetName   string        // who they want to talk to
    Priority     float64       // proximity-based priority for conflict resolution
    Context      string        // what they want to discuss (from plan)
    FocusedEvent *ConceptNode  // the perceived event that triggered the reaction
}
```

**Why one FinalAction per agent?** In Python, `_chat_react()` calls `_create_react()` which rewrites a slice of `f_daily_schedule` (plan.py:844) AND calls `add_new_action()` (plan.py:845). The schedule and action are coupled. If we commit the tentative action's schedule patch and then override the action with a chat-react, the agent ends up with a mismatched schedule. The `FinalAction` model ensures the schedule and action always come from the same source.

**TalkIntent does not carry InitiatorName.** The initiator is derived from `TentativeAction.PersonaName` when collecting intents in Phase 3. This keeps ownership clean — the TalkIntent describes the target and priority, not the source.

### What Runs Inside Each Goroutine

```go
func (p *Persona) RunCognition(snapshot *WorldSnapshot, currTime time.Time) TentativeAction {
    // Detect new day
    newDay := p.detectNewDay(currTime)
    p.Scratch.CurrTime = currTime

    // 1. Perceive — reads frozen snapshot, writes only own memory
    perceived := p.Perceive(snapshot)

    // 2. Retrieve — reads only own associative memory
    retrieved := p.Retrieve(perceived)

    // 3. PlanIntent — reads own state + WorldSnapshot for other agents
    //    IMPORTANT: does NOT call add_new_action(). Returns TentativeAction.
    //    Does NOT initiate conversations — only flags intent via TalkIntent.
    return p.PlanWithIntent(snapshot, newDay, retrieved)

    // NOTE: reflect() is NOT called here. It runs in Phase 3e after commit,
    // because it reads chatting_end_time/chat/chatting_with from Scratch
    // (reflect.py:190-244) and needs to see the committed state.
}
```

**Critical invariants:**
- Phase 2 does NOT call `Scratch.AddNewAction()`. Scratch retains its previous-step state throughout Phase 2.
- Phase 2 does NOT call `reflect()`. Reflect reads committed Scratch fields (`chatting_end_time`, `chat`, `chatting_with`) for post-chat reflection (reflect.py:190). Running it before commit would give it stale state.

### Thread Safety Within Phase 2

| Data | Safety Guarantee | Mechanism |
|------|-----------------|-----------|
| Maze events | Safe | Agents read `WorldSnapshot.TileEvents`, not live maze |
| Other agents' state | Safe | Agents read `WorldSnapshot.AgentStates[name]`, not live Scratch |
| Own `AssociativeMemory` | Safe | Each goroutine writes only to its own persona's memory |
| Own `Scratch` | Safe | Each goroutine reads its own Scratch; no writes except `CurrTime` |
| LLM API calls | Safe | HTTP client is inherently concurrent; each goroutine has independent requests |

### Modified `plan` for Phase 2

Two key changes from the Python implementation:

1. **`plan` does not initiate conversations.** It produces a `TalkIntent` instead.
2. **`plan` does not call `add_new_action()`.** It returns a `TentativeAction` struct.

```
Python (current):                          Go (proposed):
─────────────────                          ────────────────
plan._should_react()                       plan.ShouldReact(snapshot)
  → lets_talk()                              → LetsReact(snapshot.AgentStates[target])
  → decide_to_talk (LLM)                    → DecideToTalk (LLM, using snapshot state)
  → _chat_react()          ←── CHANGE ──→   → return TalkIntent{target, priority}
    → agent_chat_v2()                        (conversation deferred to Phase 3)
    → _create_react()
    → scratch.add_new_action()

plan._determine_action()                   plan.DetermineAction()
  → _create_react()                          → return TentativeAction{..., SchedulePatch}
  → f_daily_schedule[s:e] = ret ←─ CHANGE ──→ (schedule patch is part of TentativeAction)
  → scratch.add_new_action()                  (commit deferred to Phase 3)
```

For `lets_talk` and `lets_react`, all reads of the target agent's state go through `snapshot.AgentStates[targetName]` instead of live `personas[targetName].scratch`. This reads the **previous step's** state. See [Section 7: Behavioral Semantics](#7-behavioral-semantics-python-vs-go) for why this is an acceptable trade-off.

---

## 5. Phase 3: Resolve, Commit, Reflect, Execute (Sequential)

**Purpose:** Resolve conversations, commit exactly one `FinalAction` per agent to Scratch, run post-commit lifecycle cleanup and reflection, execute pathfinding, and produce movement output. This phase runs on a single goroutine.

Phase 3 has six sub-phases that must run in order:

```go
func (o *Orchestrator) PhaseResolveCommitReflectExecute(tentatives []TentativeAction, step int) {

    // ─── SUB-PHASE 3a: Resolve conversation conflicts ───
    conversations := o.resolveConversations(tentatives)

    // ─── SUB-PHASE 3b: Generate conversations, build chat-react FinalActions ───
    // For matched pairs, generate the conversation and build a FinalAction that
    // includes BOTH the chat action fields AND the schedule patch from _create_react.
    chatOverrides := make(map[string]FinalAction) // personaName → chat-react override
    for _, conv := range conversations {
        chat, duration := o.generateConversation(conv.Initiator, conv.Target)
        summary := o.generateConvoSummary(o.personas[conv.Initiator], chat)

        for _, role := range []struct{ self, other string }{
            {conv.Initiator, conv.Target},
            {conv.Target, conv.Initiator},
        } {
            p := o.personas[role.self]
            chatEndTime := computeChatEndTime(p.Scratch.CurrTime, duration)

            // Compute the schedule patch for this agent's chat reaction
            // (mirrors _create_react, plan.py:806-844)
            schedulePatch := computeChatSchedulePatch(p, summary, duration)

            chatOverrides[role.self] = FinalAction{TentativeAction{
                PersonaName:     role.self,
                Address:         fmt.Sprintf("<persona> %s", role.other),
                Duration:        duration,
                Description:     summary,
                Pronunciatio:    "💬",
                Event:           EventTriple{role.self, "chat with", role.other},
                ObjDescription:  "",
                ObjPronunciatio: "",
                ObjEvent:        EventTriple{},
                StartTime:       p.Scratch.CurrTime,
                ChattingWith:    role.other,
                Chat:            chat,
                ChatEndTime:     chatEndTime,
                SchedulePatch:   schedulePatch,
                TalkIntent:      nil,
            }}
        }
    }

    // ─── SUB-PHASE 3c: Commit exactly ONE FinalAction per agent ───
    // If the agent was matched for conversation, use the chat-react override.
    // Otherwise, use the TentativeAction from Phase 2.
    // The schedule patch always comes from the SAME source as the action.
    for _, tentative := range tentatives {
        persona := o.personas[tentative.PersonaName]

        var final FinalAction
        if override, matched := chatOverrides[tentative.PersonaName]; matched {
            final = override  // chat-react action + chat schedule patch
        } else {
            final = FinalAction{tentative}  // normal action + normal schedule patch
        }

        // Commit action to Scratch
        persona.Scratch.AddNewAction(
            final.Address, final.Duration, final.Description,
            final.Pronunciatio, final.Event,
            final.ChattingWith, final.Chat,
            final.ChatEndTime,
            final.ObjDescription, final.ObjPronunciatio, final.ObjEvent,
        )

        // Apply the SINGLE schedule patch from this FinalAction
        if final.SchedulePatch != nil {
            persona.Scratch.FDailySchedule = applySchedulePatch(
                persona.Scratch.FDailySchedule,
                final.SchedulePatch.StartIndex,
                final.SchedulePatch.EndIndex,
                final.SchedulePatch.NewEntries,
            )
        }

        // Update chatting_with_buffer for chat agents
        if final.ChattingWith != "" {
            persona.Scratch.ChattingWithBuffer[final.ChattingWith] = 800
        }
    }

    // ─── SUB-PHASE 3d: Chat state cleanup (plan.py:994-997) ───
    // Clear chatting_with, chat, chatting_end_time for agents whose
    // committed action is NOT "chat with". This MUST happen after commit
    // but BEFORE reflect, matching Python ordering (plan cleanup → reflect).
    for _, persona := range o.personas {
        if persona.Scratch.ActEvent.Predicate != "chat with" {
            persona.Scratch.ChattingWith = ""
            persona.Scratch.Chat = nil
            persona.Scratch.ChattingEndTime = time.Time{}
        }
    }

    // ─── SUB-PHASE 3e: Reflect ───
    // reflect() reads chatting_end_time, chat, and chatting_with for
    // post-chat reflection (reflect.py:190-244). It must run AFTER commit
    // and cleanup so it sees the same state as in Python.
    //
    // In Python: plan() → cleanup → reflect() (persona.py:222-223)
    // In Go:     commit → cleanup → reflect() (same ordering preserved)
    for _, persona := range o.personas {
        persona.Reflect()
    }

    // ─── SUB-PHASE 3f: Execute pathfinding and write output ───
    payload := MovementPayload{
        Persona: make(map[string]PersonaMovement),
        Meta:    MetaInfo{CurrTime: o.currTime.Format("January 02, 2006, 15:04:05")},
    }
    for _, tentative := range tentatives {
        persona := o.personas[tentative.PersonaName]
        tile, emoji, desc := persona.Execute(o.maze, o.personas, persona.Scratch.ActAddress)
        payload.Persona[tentative.PersonaName] = PersonaMovement{
            Movement:     [2]int{tile.X, tile.Y},
            Pronunciatio: emoji,
            Description:  desc,
            Chat:         persona.Scratch.Chat,
        }
    }
    o.writeMovementJSON(step, payload)
}
```

### Why this ordering matters

The Python cognitive pipeline is: `perceive → retrieve → plan → reflect → execute` (persona.py:220-231). Within `plan`, the cleanup at lines 991-1005 runs before `plan` returns. So the real ordering of state mutations is:

```
Python:  perceive → retrieve → plan → [add_new_action → schedule patch → cleanup] → reflect → execute
Go:      perceive → retrieve → planIntent ──→ [resolve → commit → cleanup] → reflect → execute
         └──────── Phase 2 (parallel) ──────┘  └───────── Phase 3 (sequential) ──────────────────┘
```

Both achieve: **reflect sees committed + cleaned-up state.** The difference is that in Go, commit happens later (after all agents have planned), and conversation resolution happens between planning and commit.

### Why one FinalAction per agent

In Python, `_create_react()` rewrites `f_daily_schedule[start_index:end_index]` (plan.py:844) and then calls `add_new_action()` (plan.py:845). The schedule patch and the action are a single atomic operation. If Go committed the tentative action's schedule patch and then overwrote the action with a chat-react (as in v2 of this proposal), the schedule would be wrong — it would have the non-chat schedule but the chat action. The `FinalAction` model ensures both come from the same source.

---

## 6. Conversation Resolution Strategy

This is the most complex part of the parallelization. In the Python version, Agent A can initiate a chat with Agent B mid-pipeline, immediately modifying both agents' state. In the Go version, we must defer and resolve.

### Step 1: Collect Talk Intents

After Phase 2, we have a list of `TalkIntent` from agents who want to initiate conversations.

### Step 2: Conflict Resolution

Multiple agents may want to talk to the same target:

```go
// intentWithSource pairs a TalkIntent with the persona who produced it.
// TalkIntent itself does not carry InitiatorName — ownership comes from
// TentativeAction.PersonaName.
type intentWithSource struct {
    Initiator string
    TalkIntent
}

func (o *Orchestrator) resolveConversations(tentatives []TentativeAction) []ConversationPair {
    // Collect all intents, pairing each with its source persona
    intentsByTarget := make(map[string][]intentWithSource)
    for _, t := range tentatives {
        if t.TalkIntent != nil {
            target := t.TalkIntent.TargetName
            intentsByTarget[target] = append(intentsByTarget[target],
                intentWithSource{Initiator: t.PersonaName, TalkIntent: *t.TalkIntent})
        }
    }

    var pairs []ConversationPair
    claimed := make(map[string]bool) // agents already in a conversation

    for target, intents := range intentsByTarget {
        if claimed[target] { continue }

        // Sort by priority (proximity), pick highest
        sort.Slice(intents, func(i, j int) bool {
            return intents[i].Priority > intents[j].Priority
        })

        for _, intent := range intents {
            if claimed[intent.Initiator] { continue }

            // Check target isn't already chatting (from previous step's state)
            targetPersona := o.personas[target]
            if targetPersona.Scratch.ChattingWith != "" { continue }

            pairs = append(pairs, ConversationPair{
                Initiator: intent.Initiator,
                Target:    target,
            })
            claimed[intent.Initiator] = true
            claimed[target] = true
            break
        }
    }

    return pairs
}
```

**Priority calculation:** Based on tile distance between initiator and target (closer = higher priority). In case of tie, randomize.

### Step 3: Generate Conversations

Each matched pair generates a conversation sequentially (same as Python `agent_chat_v2`):

```go
func (o *Orchestrator) generateConversation(initiatorName, targetName string) ([]ChatMessage, int) {
    init := o.personas[initiatorName]
    target := o.personas[targetName]

    // Summarize relationship (2 LLM calls)
    relInit := SummarizeRelationship(init, target)
    relTarget := SummarizeRelationship(target, init)

    // Summarize ideas (1 LLM call)
    ideas := SummarizeIdeas(init, target, relInit)

    // Turn-taking loop (max 8 turns)
    var chat []ChatMessage
    for turn := 0; turn < 8; turn++ {
        speaker, listener := init, target
        if turn % 2 == 1 { speaker, listener = target, init }

        utt, end := GenerateUtterance(speaker, listener, chat, relInit, relTarget)
        chat = append(chat, ChatMessage{Speaker: speaker.Name, Text: utt})
        if end { break }
    }

    duration := computeDuration(chat) // minutes
    return chat, duration
}
```

### Step 4: Commit via Phase 3c

Conversation state is applied through the Commit step in Phase 3c (see [Section 5](#5-phase-3-resolve--commit-sequential)). The Commit step calls `AddNewAction()` on both agents with the chat-react action, setting `chatting_with`, `chat`, `chatting_end_time`, `chatting_with_buffer`, and all action fields.

**Critical: chat memory is NOT written to associative memory here.** In the Python implementation, chat enters associative memory during `perceive()` on the **next step**, when an agent observes its own "chat with" event on the maze tile (perceive.py:155-172). The Go version preserves this path: Phase 3 only sets Scratch state. On the next step, Phase 1 places the "chat with" event on the maze tile, Phase 2's `perceive()` observes it, and perceive adds the chat to `AssociativeMemory.AddChat()`.

If Go also wrote chat to `AssociativeMemory` here in Phase 3, every chat would be stored **twice** — once here and once during the next step's perceive. This is a subtle but important correctness constraint.

---

## 7. Behavioral Semantics: Python vs Go

The Go backend is a **protocol-compatible replacement** with documented behavioral differences, not a bit-for-bit reproduction of the Python backend. This section makes the three key semantic differences explicit.

### Decision A: When Conversations Take Effect

| | Python | Go |
|-|--------|-----|
| **When** | Immediately during initiator's `plan()` step | Deferred to Phase 3, after all agents finish planning |
| **Impact on target** | Target agent sees the mutation when its turn comes in the same step (sequential processing) | Target agent plans without knowing it will be pulled into a conversation |
| **State visibility** | Asymmetric: late agents see early agents' updates | Symmetric: all agents see previous step's state |

**Why this changes behavior:** In Python, if Agent A (processed 3rd) chats with Agent B (processed 15th), then when B's turn comes, B already has `chatting_with = A`. B's `_should_react()` returns False because `persona.scratch.chatting_with` is set (plan.py:785). B skips its normal action determination and continues in chat mode.

In Go, B plans normally in Phase 2 because it doesn't know about the incoming conversation yet. B's TentativeAction is then replaced in Phase 3c's Commit step.

**Consequence:** In rare cases, B may produce a TalkIntent targeting a third agent C. That intent is discarded when B gets matched with A in Phase 3. In Python, B would never have generated that intent because it already knew it was chatting.

**Acceptable because:** The ordering of persona processing in Python is arbitrary (dict iteration order). Agent B seeing or not seeing Agent A's chat depends on which happens to be processed first. Go eliminates this ordering sensitivity by making all agents equally "one step behind" on cross-agent state.

### Decision B: When Chat Memory Is Written

| | Python | Go |
|-|--------|-----|
| **Entry point** | `perceive()` observes own "chat with" event on the **next** step (perceive.py:155-172) | Same: `perceive()` on the next step |
| **What Phase 3 does** | N/A | Sets Scratch state only (`chatting_with`, `chat`, `act_event`). Does NOT call `AssociativeMemory.AddChat()` |

**Why this matters:** If `applyConversation` wrote chat to associative memory AND perceive also added it, every chat would be duplicated. The Python code has a single entry point for chat memories: perceive detects the agent's own "chat with" act_event, computes chat poignancy, and calls `a_mem.add_chat()`. Go preserves this path exactly.

**Memory flow (preserved from Python):**
```
Step N, Phase 3:  Commit sets scratch.chatting_with, scratch.chat, scratch.act_event
Step N+1, Phase 1: Maze gets event (agent_name, "chat with", target_name) on agent's tile
Step N+1, Phase 2: perceive() sees own "chat with" event → calls a_mem.add_chat()
```

### Decision C: What Other-Agent State Is Visible During Planning

| | Python | Go |
|-|--------|-----|
| **State source** | Live `personas[name].scratch` (mix of current-step and previous-step) | `WorldSnapshot.AgentStates[name]` (uniformly previous-step) |
| **Consistency** | Depends on processing order — agents processed later see more current state | All agents see the same snapshot |
| **Bias** | Earlier-processed agents have staler views of late agents | No ordering bias |

**Fields read from other agents during plan (plan.py:715-782):**
- `act_address` — checked for None, "<waiting>", and location matching
- `act_description` — checked for "sleeping", passed to LLM in decide_to_talk
- `chatting_with` — checked to avoid interrupting ongoing chats
- `chatting_with_buffer` — checked for cooldown period
- `act_start_time`, `act_duration` — used to compute wait duration in lets_react
- `planned_path` — lets_react checks if empty (agent has arrived)

All of these are captured in `AgentPublicState` within the `WorldSnapshot`.

---

## 8. LLM Client Design

### Connection Pool Architecture

```go
type LLMClient struct {
    httpClient  *http.Client    // shared, connection-pooled
    apiKey      string
    model       string          // default: "gpt-3.5-turbo"
    embedModel  string          // default: "text-embedding-ada-002"

    rateLimiter *rate.Limiter   // token bucket for API rate limits
    semaphore   chan struct{}    // concurrency limiter (e.g., 50 parallel requests)

    // Metrics
    totalCalls  atomic.Int64
    totalTokens atomic.Int64
}
```

### HTTP Client Configuration

```go
func NewLLMClient(apiKey string) *LLMClient {
    transport := &http.Transport{
        MaxIdleConns:        100,
        MaxIdleConnsPerHost: 100,              // OpenAI is a single host
        MaxConnsPerHost:     100,
        IdleConnTimeout:     90 * time.Second,
        TLSHandshakeTimeout: 10 * time.Second,
    }

    return &LLMClient{
        httpClient: &http.Client{
            Transport: transport,
            Timeout:   60 * time.Second,       // per-request timeout
        },
        rateLimiter: rate.NewLimiter(50, 10),  // 50 requests/sec, burst 10
        semaphore:   make(chan struct{}, 50),   // max 50 concurrent requests
    }
}
```

### Request Methods

```go
// ChatCompletion — used by all 34 prompt functions
func (c *LLMClient) ChatCompletion(ctx context.Context, req ChatRequest) (string, error) {
    c.semaphore <- struct{}{}        // acquire
    defer func() { <-c.semaphore }() // release

    if err := c.rateLimiter.Wait(ctx); err != nil {
        return "", err
    }

    // Marshal request, send HTTP POST, parse response
    // Retry with exponential backoff on 429/500/503
    return c.doRequestWithRetry(ctx, "/v1/chat/completions", req, 3)
}

// Embedding — used by get_embedding()
func (c *LLMClient) Embedding(ctx context.Context, text string) ([]float64, error) {
    // Same concurrency controls
    // POST to /v1/embeddings
}

// BatchEmbeddings — batch multiple texts in one API call
func (c *LLMClient) BatchEmbeddings(ctx context.Context, texts []string) ([][]float64, error) {
    // OpenAI supports batching up to 2048 texts per request
    // Significant latency reduction vs individual calls
}
```

### Retry Strategy

```go
func (c *LLMClient) doRequestWithRetry(ctx context.Context, path string, body any, maxRetries int) (string, error) {
    var lastErr error
    for attempt := 0; attempt <= maxRetries; attempt++ {
        resp, err := c.doRequest(ctx, path, body)
        if err == nil {
            return resp, nil
        }

        lastErr = err
        if !isRetryable(err) {
            return "", err
        }

        // Exponential backoff: 1s, 2s, 4s
        backoff := time.Duration(1<<attempt) * time.Second
        select {
        case <-ctx.Done():
            return "", ctx.Err()
        case <-time.After(backoff):
        }
    }
    return "", fmt.Errorf("max retries exceeded: %w", lastErr)
}
```

### Embedding Cache

Reuse the Python codebase's embedding cache strategy:

```go
type EmbeddingCache struct {
    mu     sync.RWMutex
    cache  map[string][]float64  // description → embedding vector
    dirty  bool                  // needs flush to disk
}

func (ec *EmbeddingCache) GetOrCompute(ctx context.Context, client *LLMClient, text string) ([]float64, error) {
    ec.mu.RLock()
    if vec, ok := ec.cache[text]; ok {
        ec.mu.RUnlock()
        return vec, nil
    }
    ec.mu.RUnlock()

    vec, err := client.Embedding(ctx, text)
    if err != nil {
        return nil, err
    }

    ec.mu.Lock()
    ec.cache[text] = vec
    ec.dirty = true
    ec.mu.Unlock()

    return vec, nil
}
```

---

## 9. Go Project Structure

```
generative_agents/
└── backend_go/
    ├── main.go                        # Entry point, CLI, simulation loop
    ├── go.mod                         # Module definition
    ├── go.sum
    │
    ├── orchestrator/
    │   └── orchestrator.go            # 3-phase step logic
    │                                  #   PhaseFreeze()
    │                                  #   PhaseCognition()  ← goroutine fan-out
    │                                  #   PhaseResolve()
    │                                  #   resolveConversations()
    │
    ├── persona/
    │   ├── persona.go                 # Persona struct, RunCognition(), Execute()
    │   ├── perceive.go                # Perceive(snapshot) → []ConceptNode
    │   ├── retrieve.go                # Retrieve(perceived) → RetrievalResult
    │   │                              #   new_retrieve with recency/relevance/importance scoring
    │   ├── plan.go                    # PlanWithIntent() → (Action, *TalkIntent)
    │   │                              #   _long_term_planning, _determine_action, _should_react
    │   ├── reflect.go                 # Reflect() — threshold check + insight generation
    │   ├── converse.go                # GenerateConversation() — turn-taking chat
    │   └── execute.go                 # Execute() → (tile, emoji, description)
    │
    ├── memory/
    │   ├── associative.go             # ConceptNode, AssociativeMemory
    │   │                              #   AddEvent, AddThought, AddChat
    │   │                              #   keyword indices, Save/Load
    │   ├── spatial.go                 # MemoryTree — world:sector:arena:object tree
    │   │                              #   GetAccessibleSectors/Arenas/Objects
    │   ├── scratch.go                 # Scratch — all per-agent mutable state
    │   │                              #   action state, chat state, schedule, identity
    │   └── embedding_cache.go         # Thread-safe embedding cache with disk persistence
    │
    ├── world/
    │   ├── maze.go                    # Maze struct, tiles, events, Snapshot()
    │   │                              #   AddEvent, RemoveEvent, AccessTile
    │   │                              #   address_tiles reverse lookup
    │   ├── snapshot.go                # WorldSnapshot — immutable frozen state for Phase 2
    │   └── pathfinder.go              # A* pathfinding on collision maze
    │
    ├── llm/
    │   ├── client.go                  # HTTP client, connection pool, rate limiter
    │   │                              #   ChatCompletion, Embedding, BatchEmbeddings
    │   ├── prompts.go                 # All 34 prompt template functions
    │   │                              #   (ported from run_gpt_prompt.py)
    │   └── templates/                 # Prompt template text files
    │       ├── wake_up_hour.txt
    │       ├── daily_plan.txt
    │       ├── hourly_schedule.txt
    │       ├── task_decomp.txt
    │       ├── action_sector.txt
    │       ├── action_arena.txt
    │       ├── action_game_object.txt
    │       ├── pronunciatio.txt
    │       ├── event_triple.txt
    │       ├── act_obj_desc.txt
    │       ├── act_obj_event_triple.txt
    │       ├── decide_to_talk.txt
    │       ├── decide_to_react.txt
    │       ├── new_decomp_schedule.txt
    │       ├── event_poignancy.txt
    │       ├── thought_poignancy.txt
    │       ├── chat_poignancy.txt
    │       ├── focal_pt.txt
    │       ├── insight_and_guidance.txt
    │       ├── agent_chat_summarize_ideas.txt
    │       ├── agent_chat_summarize_relationship.txt
    │       ├── iterative_chat_utt.txt
    │       ├── planning_thought_on_convo.txt
    │       └── memo_on_convo.txt
    │
    ├── io/
    │   ├── frontend.go                # Read environment/*.json, write movement/*.json
    │   │                              #   File polling, curr_step.json protocol
    │   └── storage.go                 # Save/load simulation state
    │                                  #   Compatible with Python JSON format
    │
    └── config/
        └── config.go                  # Configuration: API key, paths, sim params
```

### Module Dependency Graph

```
main.go
  └── orchestrator/
        ├── persona/
        │     ├── memory/        (associative, spatial, scratch, embedding_cache)
        │     └── llm/           (client, prompts)
        ├── world/               (maze, snapshot, pathfinder)
        └── io/                  (frontend, storage)
```

---

## 10. Data Structures

### Core Types

```go
// TileCoord represents a position on the maze grid
type TileCoord struct {
    X, Y int
}

// Event on a tile (subject performing action on object)
type Event struct {
    Subject   string
    Predicate string
    Object    string
    Desc      string
}

// EventTriple for SPO representation
type EventTriple struct {
    Subject   string
    Predicate string
    Object    string
}

// ChatMessage in a conversation
type ChatMessage struct {
    Speaker string
    Text    string
}

// PersonaMovement — per-agent output in movement/{step}.json
// Nested under {"persona": {name: PersonaMovement, ...}, "meta": {...}}
type PersonaMovement struct {
    Movement     [2]int     `json:"movement"`      // [x, y]
    Pronunciatio string     `json:"pronunciatio"`
    Description  string     `json:"description"`
    Chat         [][]string `json:"chat"`           // nil → null in JSON
}

// ConceptNode — single memory entry
type ConceptNode struct {
    NodeID       string
    NodeCount    int
    TypeCount    int
    Type         string      // "event", "thought", "chat"
    Depth        int
    Created      time.Time
    Expiration   time.Time
    LastAccessed time.Time
    Subject      string
    Predicate    string
    Object       string
    Description  string
    EmbeddingKey string
    Poignancy    int         // 1-10
    Keywords     map[string]bool
    Filling      []string    // node IDs of supporting evidence
}

// ScheduleEntry in daily plan
type ScheduleEntry struct {
    Task     string
    Duration int  // minutes
}
```

### Persona Struct

```go
type Persona struct {
    Name    string
    SMem    *memory.MemoryTree
    AMem    *memory.AssociativeMemory
    Scratch *memory.Scratch
    LLM     *llm.Client  // shared reference (thread-safe)
}
```

---

## 11. Frontend Compatibility

The Go backend must be a **protocol-compatible replacement** for the Python backend. The frontend communicates exclusively through JSON files and expects a specific nested structure.

### File Protocol

| File | Direction | Description |
|------|-----------|-------------|
| `movement/{step}.json` | Backend → Frontend | Nested structure with `persona` and `meta` top-level keys (see below) |
| `environment/{step}.json` | Frontend → Backend | `{persona_name: {maze: str, x: int, y: int}}` |
| `curr_step.json` | Sync signal | `{step: int}` — written by backend, deleted by frontend when ready |

### movement/{step}.json Wire Format

The frontend reads this exact structure (main_script.html:435-446). Getting it wrong breaks rendering.

```json
{
  "persona": {
    "Maria Lopez": {
      "movement": [58, 9],
      "pronunciatio": "\ud83d\udca4",
      "description": "sleeping (taking a nap) @ the Ville:artist's co-living space:bedroom 1:bed",
      "chat": null
    },
    "Klaus Mueller": {
      "movement": [38, 12],
      "pronunciatio": "\ud83d\udcdd",
      "description": "working on research paper @ the Ville:Dorm for Oak Hill College:Klaus Mueller's room:desk",
      "chat": [["Klaus Mueller", "Hey, how's it going?"], ["Maria Lopez", "Good, thanks!"]]
    }
  },
  "meta": {
    "curr_time": "February 13, 2023, 07:25:30"
  }
}
```

**Key details from reverie.py:374-405 and main_script.html:435-446:**
- Top-level keys are `"persona"` and `"meta"`, NOT a flat map of persona names
- `movement` is a 2-element array `[x, y]`, not a tuple or object
- `chat` is either `null` or a list of `[speaker_name, utterance]` pairs — the frontend uses this to display conversation bubbles
- `curr_time` is formatted as `"%B %d, %Y, %H:%M:%S"` (e.g., `"February 13, 2023, 07:25:30"`)
- The frontend accesses `execute_movement["meta"]["curr_time"]` and `execute_movement["persona"][name]["movement"]`

**Go struct for serialization:**

```go
type MovementPayload struct {
    Persona map[string]PersonaMovement `json:"persona"`
    Meta    MetaInfo                   `json:"meta"`
}

type PersonaMovement struct {
    Movement     [2]int          `json:"movement"`
    Pronunciatio string          `json:"pronunciatio"`
    Description  string          `json:"description"`
    Chat         [][]string      `json:"chat"` // nil serializes to null
}

type MetaInfo struct {
    CurrTime string `json:"curr_time"`
}
```

### Save Format Compatibility

The Go backend must read and write the same JSON format as the Python backend for:
- `associative_memory/nodes.json` — serialized ConceptNodes
- `associative_memory/embeddings.json` — cached embedding vectors
- `associative_memory/kw_strength.json` — keyword strength counters
- `spatial_memory.json` — MemoryTree
- `scratch.json` — all Scratch fields
- `bootstrap_memory/` — initial persona identity and memories

This ensures:
1. Simulations started in Python can be continued in Go
2. Simulations saved in Go can be loaded in Python for analysis
3. No changes to the Django frontend

---

## 12. Migration Strategy

### Phase A: Architecture Doc + Go Scaffold

**Goal:** Establish foundation, validate tooling.

1. Write as-is architecture documentation (this document set)
2. Set up Go module with project structure
3. Implement core data structures: `ConceptNode`, `Scratch`, `MemoryTree`, `AssociativeMemory`
4. Implement JSON serialization compatible with Python format
5. Implement `LLMClient` with connection pooling and retry logic
6. Unit tests for data structures and serialization

**Validation:** Load a Python-saved simulation state in Go, verify data integrity.

### Phase B: Sequential Cognitive Pipeline

**Goal:** Port all cognitive modules, validate correctness against Python output.

1. Port `maze.go` — tile grid, events, `address_tiles`, `get_nearby_tiles`
2. Port `pathfinder.go` — A* pathfinding on collision maze
3. Port all 34 prompt templates from `run_gpt_prompt.py` to `prompts.go`
4. Port `perceive.go`, `retrieve.go`, `plan.go`, `reflect.go`, `execute.go`, `converse.go`
5. Run single-agent cognitive pipeline **sequentially** (no goroutines yet)
6. Compare output against Python for the same simulation step

**Validation:** Given the same saved state + environment input, Go and Python produce identical or semantically equivalent agent behavior (exact LLM outputs will differ, but action types and conversation patterns should match).

### Phase C: Parallelization

**Goal:** Implement 3-phase architecture with goroutines.

1. Implement `WorldSnapshot` and freeze mechanism (maze state + agent public state)
2. Implement `PlanWithIntent()` — returns `TentativeAction` (with `SchedulePatch`) + `TalkIntent`
3. Implement `resolveConversations()` — conflict resolution, `FinalAction` selection
4. Implement `PhaseCognition()` — goroutine fan-out with `sync.WaitGroup` (perceive/retrieve/planIntent only)
5. Implement `PhaseResolveCommitReflectExecute()` — resolve, commit, cleanup, reflect, execute
6. End-to-end test: run 25 agents for 100 steps, verify no data races

**Validation:**
- `go test -race ./...` passes with no data race reports
- Step timing benchmarks show expected speedup
- Agent behavior remains coherent (conversations make sense, schedules are followed)

### Phase D: Integration + Optimization

**Goal:** Production-ready backend that works with existing frontend.

1. Implement `frontend.go` — file polling, JSON read/write matching Python format
2. Implement `storage.go` — save/load compatible with Python format
3. End-to-end test: Go backend + Django frontend, run 1000 steps
4. Optimize: batch embeddings, tune concurrency limits, profile hot paths
5. Add observability: step timing logs, LLM call counters, token usage tracking

**Validation:**
- Frontend displays agents correctly with Go backend
- Load a Python-saved simulation, continue in Go, verify frontend continuity
- Run full simulated week benchmark

### Timeline Estimate

| Phase | Effort | Dependencies |
|-------|--------|-------------|
| A: Scaffold | 1-2 weeks | None |
| B: Sequential port | 3-4 weeks | Phase A |
| C: Parallelization | 2-3 weeks | Phase B |
| D: Integration | 1-2 weeks | Phase C |
| **Total** | **7-11 weeks** | |

---

## 13. Risk Assessment

### High Risk

| Risk | Impact | Mitigation |
|------|--------|-----------|
| **Conversation timing semantics** — deferring conversations to Phase 3 removes the same-step dependency where target agents see the chat mutation during their turn (see [Section 7A](#decision-a-when-conversations-take-effect)) | Target agents may produce wasted TalkIntents or plan actions that get overwritten | Monitor how often Phase 3 overrides a TentativeAction. If frequent, consider a two-pass Phase 2 where a fast pre-scan identifies likely conversation pairs before full cognition |
| **OpenAI rate limits** — 25 concurrent agents making parallel API calls may hit rate limits faster | API errors, degraded throughput | Configurable rate limiter and concurrency semaphore; exponential backoff; monitor 429 responses |
| **Prompt template drift** — porting 34 prompt templates introduces risk of subtle differences | Wrong agent behavior | Automated diff testing: same input → compare prompt strings character by character |

### Medium Risk

| Risk | Impact | Mitigation |
|------|--------|-----------|
| **JSON serialization mismatches** — Python's JSON serialization quirks (datetime format, None vs null, key ordering) | Can't load Python saves in Go | Write serialization compatibility test suite with real Python-saved data |
| **Chat memory duplication** — if `applyConversation` accidentally writes to AssociativeMemory, perceive will add the same chat again on the next step (see [Section 7B](#decision-b-when-chat-memory-is-written)) | Inflated memory, skewed retrieval scoring | Enforce the rule: Phase 3 only writes Scratch state, never AssociativeMemory. Add assertion in tests. |
| **Floating-point divergence** — cosine similarity and scoring calculations may differ between Python and Go | Different memory retrieval results | Accept small divergence; validate that top-k results overlap >90% |
| **A* pathfinding edge cases** — Python `path_finder` may handle edge cases differently than Go reimplementation | Agents stuck or pathing incorrectly | Port exact algorithm, test with maze collision maps from the simulation |

### Low Risk

| Risk | Impact | Mitigation |
|------|--------|-----------|
| **Goroutine leaks** — if an LLM call hangs, goroutine may not terminate | Memory growth over long simulation | Context-based cancellation with timeouts; monitor goroutine count |
| **Frontend timing** — Go backend may be too fast for frontend to keep up | Steps advance before frontend finishes animating | Respect existing file-polling protocol (wait for `curr_step.json` deletion) |

### Accepted Trade-offs

1. **Symmetric staleness in Phase 2 (intentional change):** All agents see the previous step's state uniformly via `WorldSnapshot`, rather than the Python behavior where late-processed agents see early-processed agents' current-step updates. This eliminates ordering bias but means agents never see same-step mutations from other agents. See [Section 7C](#decision-c-what-other-agent-state-is-visible-during-planning).

2. **Conversation deferral (intentional change):** Conversations are generated in Phase 3, after all agents have finished planning. An agent targeted for conversation plans as if it's not chatting, then its TentativeAction is replaced during Commit. In Python, the target would have seen the chat mutation during its own plan step. See [Section 7A](#decision-a-when-conversations-take-effect).

3. **Chat memory timing (preserved):** Chat enters associative memory via perceive on the next step, not during the step the conversation is generated. This preserves Python behavior exactly. Phase 3 only sets Scratch state. See [Section 7B](#decision-b-when-chat-memory-is-written).

4. **Non-determinism:** The parallel version introduces additional non-determinism (goroutine scheduling, API response ordering). This is acceptable for a research simulation where exact reproducibility was already not guaranteed due to LLM temperature > 0.

5. **TentativeAction overhead:** Phase 2 builds action structs without committing them, and Phase 3 may discard some (for agents pulled into conversations). This is a small computational overhead in exchange for a clean state model where the commit boundary is explicit and auditable.
