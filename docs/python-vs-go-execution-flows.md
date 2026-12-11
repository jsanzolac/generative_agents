# Python vs Go Execution Flows

This document compares how one simulation step is executed in the original Python backend and in the Go backend.

The main difference is architectural:

- Python executes personas sequentially inside one loop and resolves social conflicts implicitly while each persona plans.
- Go freezes the world first, runs cognition in bounded parallel workers, then resolves social conflicts explicitly in a separate orchestration phase before execution.

## Stage Mapping

| Cognitive stage | Python implementation | Go implementation | Notes |
| --- | --- | --- | --- |
| Perceive | `persona/cognitive_modules/perceive.py` via `Persona.perceive()` | `backend_go/persona/cognition.go` via `Persona.Perceive()` | Go merges perceive and retrieve into one file. |
| Retrieve | `persona/cognitive_modules/retrieve.py` via `Persona.retrieve()` | `backend_go/persona/cognition.go` via `Persona.Retrieve()` | Same stage, different file layout. |
| Plan | `persona/cognitive_modules/plan.py` via `Persona.plan()` | `backend_go/persona/planner.go` via `Persona.BuildTentativeAction()` | Go planning returns a tentative action instead of mutating final shared state immediately. |
| Reflect | `persona/cognitive_modules/reflect.py` via `Persona.reflect()` | `backend_go/persona/persona.go` and `backend_go/persona/reflect.go` via `Persona.Reflect()` | Go keeps the entrypoint in `persona.go` and helpers in `reflect.go`. |
| Execute | `persona/cognitive_modules/execute.py` via `Persona.execute()` | `backend_go/persona/persona.go` via `Persona.Execute()` | Go executes after conflict arbitration is complete. |
| Conversation / reaction | Embedded inside `plan.py` | Split between `planner.go`, `conversation.go`, and `orchestrator/orchestrator.go` | This is the biggest flow difference. |

## High-Level Comparison

```mermaid
flowchart LR
    subgraph PY[Python backend]
        PY0[Read current environment]
        PY1[Loop personas sequentially]
        PY2[Perceive]
        PY3[Retrieve]
        PY4[Plan and react in place]
        PY5[Reflect]
        PY6[Execute]
        PY7[Write movement and advance step]
        PY0 --> PY1 --> PY2 --> PY3 --> PY4 --> PY5 --> PY6 --> PY7
    end

    subgraph GO[Go backend]
        GO0[PhaseFreeze snapshot]
        GO1[PhaseCognition in bounded parallel workers]
        GO2[Collect tentative actions]
        GO3[Resolve conversations explicitly]
        GO4[Commit final actions]
        GO5[Reflect]
        GO6[Execute]
        GO7[Write movement state diagnostics and advance step]
        GO0 --> GO1 --> GO2 --> GO3 --> GO4 --> GO5 --> GO6 --> GO7
    end
```

## Python Execution Flow

### Reading of the code

- The runtime loop lives in `reverie/backend_server/reverie.py`.
- Each persona step is driven by `Persona.move()` in `reverie/backend_server/persona/persona.py`.
- The cognitive modules are still physically separate files: `perceive.py`, `retrieve.py`, `plan.py`, `reflect.py`, `execute.py`.
- Conflict resolution is mostly embedded in `plan.py`, especially the `_should_react`, `_chat_react`, and `_wait_react` path.

### Detailed flow

```mermaid
flowchart TD
    A[reverie.py receives environment update] --> B[Sync persona tile positions into backend maze]
    B --> C[Start sequential persona loop]

    C --> D[Persona.move]
    D --> E[Detect First day or New day]
    E --> F[Perceive surrounding events]
    F --> G[Retrieve relevant memories and thoughts]
    G --> H[Plan]

    H --> H1{Current action finished?}
    H1 -->|yes| H2[Determine next action]
    H1 -->|no| H3[Keep current action]
    H2 --> H4[Choose focused retrieved event]
    H3 --> H4

    H4 --> H5{Should react?}
    H5 -->|chat| H6[_chat_react mutates both personas]
    H5 -->|wait| H7[_wait_react mutates current persona]
    H5 -->|no| H8[Keep planned action]
    H6 --> H9[Chat cleanup and buffer decrement]
    H7 --> H9
    H8 --> H9

    H9 --> I[Reflect]
    I --> J[Execute movement]
    J --> K[Store movement chat description]
    K --> L{More personas left?}
    L -->|yes| C
    L -->|no| M[Write movement file]
    M --> N[Advance step and simulation time]

    P1[Parallelism: none]
    P2[Conflict resolution: implicit inside plan.py and loop order]
    P1 -.-> C
    P2 -.-> H6
```

### What this means

- Parallelism: none. Personas are processed one after another in the same loop.
- Shared-state mutation: immediate. A persona can update scratch/chat state while later personas in the same step still have not planned yet.
- Conflict resolution: implicit. Social conflicts are handled as part of planning and reaction, not in a dedicated arbitration phase.
- Determinism risk: loop order matters more because earlier personas can affect the conditions seen by later personas in the same step.

## Go Execution Flow

### Reading of the code

- The runtime loop lives in `backend_go/orchestrator/server.go`.
- A single step is executed by `RunSingleStep()`, which calls `PhaseFreeze()`, `PhaseCognition()`, and `PhaseFinalize()`.
- Persona cognition starts in `backend_go/persona/persona.go` through `RunCognition()`.
- `Perceive()` and `Retrieve()` live together in `backend_go/persona/cognition.go`.
- Planning is in `backend_go/persona/planner.go` and returns a `TentativeAction`.
- Social conflict resolution is explicit in `backend_go/orchestrator/orchestrator.go`.

### Detailed flow

```mermaid
flowchart TD
    A[RunSingleStep] --> B[PhaseFreeze]
    B --> B1[Read environment or synthesize it]
    B1 --> B2[Clean previous object events]
    B2 --> B3[Sync persona positions and scratch state]
    B3 --> B4[Build immutable world snapshot]

    B4 --> C[PhaseCognition]
    C --> C1[Spawn bounded worker pool]

    subgraph PAR[Parallel cognition per persona]
        C1 --> D1[RunCognition for persona A]
        C1 --> D2[RunCognition for persona B]
        C1 --> D3[RunCognition for persona N]

        D1 --> E1[Perceive]
        E1 --> F1[Retrieve]
        F1 --> G1[BuildTentativeAction]

        D2 --> E2[Perceive]
        E2 --> F2[Retrieve]
        F2 --> G2[BuildTentativeAction]

        D3 --> E3[Perceive]
        E3 --> F3[Retrieve]
        F3 --> G3[BuildTentativeAction]
    end

    G1 --> H[Collect tentative actions]
    G2 --> H
    G3 --> H

    H --> I[PhaseFinalize]
    I --> J[ResolveConversations]
    J --> K[BuildChatOverrides]
    K --> L[ChooseFinalActions]
    L --> M[CommitFinalActions]
    M --> N[Reflect all personas]
    N --> O[Cleanup non-chat agents]
    O --> P[Write state snapshot]
    P --> Q[Execute final actions for each persona]
    Q --> R[Write movement next environment and diagnostics]
    R --> S[Advance step and time]

    X1[Parallelism: only in PhaseCognition with bounded workers]
    X2[Conflict resolution: explicit deterministic arbitration after all tentative actions exist]
    X1 -.-> C1
    X2 -.-> J
```

### What this means

- Parallelism: bounded and isolated. Personas can think in parallel because they do not commit final shared outcomes during cognition.
- Shared-state mutation: delayed. Each persona produces a tentative action first, and final state changes are committed only after arbitration.
- Conflict resolution: explicit. Conversation pairing, override generation, and final action commitment are separate orchestrator steps.
- Determinism improvement: the Go backend reduces loop-order sensitivity by sorting targets, indexing results by persona, and resolving conflicts after the full set of intents is known.

## Comparison Summary

| Topic | Python | Go |
| --- | --- | --- |
| Top-level step loop | One sequential runtime loop | Three explicit phases: freeze, cognition, finalize |
| Parallelism | None | Bounded worker fan-out in cognition only |
| Planning output | Immediate scratch mutation | Tentative action |
| Conflict handling | Inside planning/reaction logic | Separate orchestrator arbitration |
| Conversation creation | Triggered during per-persona planning | Triggered after all talk intents are collected |
| Shared state updates | During persona loop | After arbitration in finalize |
| Main tradeoff | Simpler original flow, but order-sensitive | Cleaner orchestration, easier concurrency, clearer arbitration |

## Bottom Line

Python is a single-threaded, in-place execution flow where planning and conflict resolution are tightly coupled.

Go is a staged execution flow where cognition is parallelized, social conflicts are resolved explicitly, and only finalized actions are committed to the shared simulation state.
