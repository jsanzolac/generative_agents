# Go Backend Migration Status

## Cutover update

As of April 2026, `generative_agents/backend_go` is the promoted backend path for the repository.

The migration closeout now uses this narrower definition of done:

1. `research` mode fails closed on planner-critical fallback or deterministic embeddings.
2. Representative provider-backed validation plans pass on the target forks.
3. The Python bridge is deprecated or removed.

## Purpose of this document

This document explains, in one place, what has already been implemented in `generative_agents/backend_go`, what is only partially implemented, and what is still missing before the Go backend can be honestly called a full replacement for the legacy Python backend.

It is intentionally more detailed than `backend_go/README.md`.

The goal is to answer four questions clearly:

1. What exists today in the Go backend.
2. What is functionally working versus what is still approximate.
3. What is still missing for full migration and cutover.
4. What should be done next.

## Short executive summary

The Go backend is no longer a stub. It now includes:

- a native simulation runtime
- native world loading and pathfinding
- native persona state and memory structures
- a native cognition pipeline
- bounded parallel execution for the expensive cognition phase
- comparison and validation tooling
- restart-equivalence testing and validation plans

This means the project has moved well past "proposal" and into "real implementation."

At the same time, it is still important to be precise about what has **not** been fully achieved:

- it is **not yet proven** to be a bug-for-bug or prompt-for-prompt replacement for the Python backend
- it still contains a Python bridge path
- some cognition behavior is still a mix of heuristic logic and optional model-backed generation, rather than strict parity with the original GPT-driven Python logic
- cutover evidence is improving, but final repository promotion and bridge removal have not happened yet

So the honest position is:

**the Go backend is the promoted backend path, with the remaining closeout work focused on research-mode enforcement, representative provider-backed validation evidence, and Python-bridge retirement.**

## Repository area covered

This document is about the code under:

- `generative_agents/backend_go`

Relevant subareas include:

- `backend_go/orchestrator`
- `backend_go/persona`
- `backend_go/memory`
- `backend_go/world`
- `backend_go/io`
- `backend_go/modelclient`
- `backend_go/validator`
- `backend_go/bridge`

## What has been implemented

## 1. Native runtime and orchestration

The Go backend has a real runtime loop in `backend_go/orchestrator/server.go`.

What it does:

- loads a simulation fork or existing sim
- loads meta state, personas, scratch, spatial memory, associative memory, and environment state
- loads the maze from assets
- executes a step loop with these phases:
  - `Freeze`
  - `Parallel Cognition`
  - `Resolve`
  - `Commit`
  - `Cleanup`
  - `Reflect`
  - `Execute`
- advances simulation time and step number
- persists simulation state back to storage
- signals the frontend via temp storage

Important details:

- `PhaseFreeze()` refreshes current environment state, updates persona tiles, moves subject/object events, and produces a `WorldSnapshot`.
- `PhaseCognition()` runs personas concurrently with a bounded semaphore-based worker pool.
- `PhaseFinalize()` resolves conversations, commits final actions, reflects, writes movement output, persists aligned state snapshots, and writes the next environment state for headless progression.

Why this matters:

- The architecture is no longer just "Go wrappers around old files."
- The step orchestration is real and native.
- The commit boundary exists, which is the main architectural requirement for safe parallel execution.

## 2. Bounded parallel cognition

The original migration goal was not only "move code to Go," but "make the cognition phase actually parallel."

That now exists.

Implemented behavior:

- cognition runs concurrently in `PhaseCognition()`
- concurrency is bounded through `MaxCognitionWorkers`
- worker count is configurable from the CLI with `-cognition-workers`
- output ordering remains deterministic because results are written back by persona index, not by completion order

What this solves:

- the backend no longer has to process every persona strictly one after another during the cognition phase
- the architecture now supports the intended `Freeze -> Parallel Cognition -> Resolve -> Commit` structure instead of only describing it

What it does **not** automatically prove:

- exact performance gains on every workload
- absence of all semantic drift relative to Python

Parallelism is implemented. Full parity is still a separate question.

## 3. Native maze, tile state, and pathfinding

The Go backend loads and uses the actual world assets in `backend_go/world/maze.go`.

Implemented capabilities:

- maze metadata loading
- collision loading
- sector/arena/object/spawn matrices
- tile metadata construction
- per-tile event state
- address-to-tile lookup
- nearby tile lookup
- subject/object event manipulation
- BFS pathfinding

This is important because the Go backend is not operating on a fake world model. It is reading the real `the_ville` matrix assets and building a native world representation from them.

What this enables:

- real address resolution
- real movement planning
- real execution against the maze
- event-based perception over nearby tiles

## 4. Frontend-compatible movement output and sim storage

The Go backend includes native I/O for the sim storage format and the frontend movement contract.

Implemented areas:

- `backend_go/io/storage.go`
- `backend_go/io/frontend.go`
- `backend_go/io/state.go`
- `backend_go/io/json.go`

What is implemented:

- simulation forking
- meta loading and saving
- persona loading and saving
- movement payload writing
- aligned state snapshot writing
- generic JSON helpers
- headless environment progression

This matters because the Go backend is not just an in-memory experiment. It reads and writes the existing simulation layout under `environment/frontend_server/storage`.

## 5. Native scratch state and commit boundary

One of the most important architectural decisions in the Go migration is the explicit separation between:

- tentative actions
- final actions
- commit into authoritative state

That has been implemented in practice through:

- `backend_go/model/social.go`
- `backend_go/memory/scratch.go`
- `backend_go/orchestrator/orchestrator.go`

What exists:

- typed action/state structures
- `TentativeAction`
- `FinalAction`
- `SchedulePatch`
- `ApplyFinalAction()` on scratch
- chat buffer updates
- cleanup for non-chat agents
- schedule patch insertion logic for interruptions like chat/wait

Why this is important:

- the original Python backend mutates live agent state inside planning
- that is dangerous under concurrency
- the Go backend now has a cleaner state model where tentative work is produced first and authoritative mutation happens later

This is one of the strongest parts of the migration.

## 6. Native associative memory

The Go backend has a real native associative memory implementation in `backend_go/memory/associative.go`.

Implemented structures:

- event nodes
- thought nodes
- chat nodes
- keyword indexes
- keyword strength maps
- embedding storage
- load/save compatibility

Implemented operations:

- add event/thought/chat nodes
- retrieve relevant events and thoughts
- get latest event summaries
- get recent chats
- maintain embedding cache

What this means:

- the Go backend is not just reading Python JSON blobs passively
- it has a native concept-memory representation it can retrieve from and write to

Important nuance:

- this area is implemented, but not guaranteed to be semantically identical to Python in every ranking and memory-growth detail

## 7. Native spatial memory

The Go backend also has native spatial memory in `backend_go/memory/spatial.go`.

Implemented behavior:

- remember world / sector / arena / object relationships
- maintain the location tree used by planning and perception

This gives the planner a native source of spatial context rather than forcing all place resolution through ad hoc string matching.

## 8. Native perception and retrieval

The persona cognition path includes real `Perceive()` and `Retrieve()` logic in `backend_go/persona/cognition.go`.

Implemented perception behavior:

- inspect nearby tiles within vision range
- update spatial memory from nearby tile metadata
- collect nearby events in the current arena
- apply attention bandwidth limits
- avoid duplicating already summarized events
- create event/chat memory nodes when observation occurs

Implemented retrieval behavior:

- retrieve from both keyword and semantic candidate pools
- score nodes with recency, relevance, and importance
- normalize scores before ranking
- update `LastAccessed`

Why this matters:

- the Go backend is not "only executing previous state"
- personas are perceiving and retrieving context natively before they plan

Important nuance:

- retrieval is much stronger than a raw keyword lookup now
- but it is still not fully proven to match Python retrieval semantics under all situations

## 9. Native planning

Planning is implemented in `backend_go/persona/planner.go`.

This file is one of the largest and most important parts of the migration.

Implemented planning capabilities include:

- long-term day planning
- daily requirements generation
- hourly schedule generation
- block-based schedule synthesis
- new-day identity revision
- planning context extraction from memory
- activity selection based on profile and context
- action determination when the current action finishes
- task decomposition
- sector / arena / object selection
- schedule normalization
- wait reaction selection
- talk-intent generation
- schedule patch generation for interruptions

This means the Go planner is not a toy planner anymore. It builds and maintains a real schedule/action model.

What is strong here:

- there is real planning state
- there is real schedule generation
- there are interruption semantics
- there is integration with reflection carryover and retrieved context

What is still imperfect:

- prompt-level parity with Python `plan.py` is not guaranteed
- some behavior still falls back to deterministic or heuristic logic when a model provider is not configured

## 10. Native conversation generation

Conversation handling is implemented in `backend_go/persona/conversation.go`.

Implemented capabilities:

- conversation preparation from relationship and memory context
- model-backed conversation generation when available
- heuristic fallback when no model is configured
- conversation topic inference
- summary generation
- duration estimation
- target-side counterpart summary generation
- use of follow-up thoughts and previous chat continuity

This is important because the Go backend is not limited to a static "chat started" flag. It can generate an actual social exchange and convert it into state.

Important nuance:

- this is still scoped to bilateral conversations
- it is not a multi-party social session system
- it is not guaranteed to match the exact Python prompt stack

## 11. Native conversation arbitration and commit

Conversation arbitration is implemented in `backend_go/orchestrator/orchestrator.go`.

Implemented behavior:

- collect `TalkIntent` values from tentatives
- group by target
- sort by priority
- avoid claiming already-claimed targets
- skip already-chatting targets
- build conversation pairs
- generate chat overrides
- commit final actions after arbitration

This is one of the core architectural improvements because the legacy Python backend resolved many of these situations implicitly through loop ordering. The Go backend makes the logic explicit.

Important scope limit:

- this is a 1:1 conversation resolver
- richer social dynamics such as group chats, third-party joins, and generalized social arbitration are not part of the current migration target

## 12. Native reflection

Reflection is implemented in `backend_go/persona/reflect.go`.

Implemented behavior includes:

- reflection on important memories
- reflection on completed conversations
- evidence selection for focal points
- generation of follow-up thoughts
- carryover from reflection into planning state
- gated carryover to avoid low-signal routine noise polluting `currently` or `daily_plan_req`

This matters because reflection is not just writing passive thought nodes. It now feeds future planning state.

What is strong:

- reflection has downstream effect
- conversation aftermath is captured
- low-value generic carryover has been reduced

What is still not fully proven:

- exact equivalence with Python `reflect.py`
- exact evidence selection parity under all conditions

## 13. Native execution

Execution is implemented through `Persona.Execute()` and the server finalize flow.

Implemented execution behavior:

- resolve action targets to maze tiles
- support special plans such as:
  - `<persona>`
  - `<waiting>`
  - `<random>`
- compute a path through the maze
- avoid some occupied targets
- consume the planned path over successive steps
- emit movement coordinates, emoji, description, and chat payload

This is no longer a placeholder "stay on the same tile" runtime.

## 14. Model client and pluggable embeddings/text generation

The Go backend has a native model client in `backend_go/modelclient/client.go`.

Implemented features:

- configuration from environment and flags
- local provider
- OpenAI-compatible HTTP provider
- embeddings
- text generation
- request timeout
- retries
- rate limiting

Important behavior:

- local mode uses deterministic embeddings and unsupported text generation
- when a real provider is configured, planning/conversation/reflection can use model-backed calls

Why this matters:

- the Go backend is not architecturally trapped in heuristic-only mode
- there is already a place to plug in real model behavior

What is still true:

- optional model support is implemented
- prompt-level equivalence with the Python backend is still a separate problem

## 15. Python bridge still exists

There is still a Python compatibility path in:

- `backend_go/bridge/python.go`
- `backend_go/pybridge/run_simulation.py`

What this means:

- the Go backend can still invoke Python for comparison workflows
- the repository has **not** fully removed operational dependence on Python yet

This is an important status marker:

**the migration is advanced, but cutover is not complete.**

## 16. Validation and comparison infrastructure

This is one of the strongest implemented areas.

### Compare mode

Implemented in `backend_go/validator/compare.go`.

Capabilities:

- compare a fresh Python run and fresh Go run
- compare two existing stored runs without rerunning Python
- compare movement payloads
- compare aligned persona state
- compare multiple common state snapshot steps
- summarize mismatch fields and top drifting personas

Compared fields include:

- movement
- description
- pronunciatio
- chat transcript / chat length
- action description / duration / address
- chatting state
- planned path length
- schedule shape
- memory/event stream sizes

Important improvement already implemented:

- state comparison no longer compares unaligned heads blindly
- aligned state snapshots are used when available

### Validation suite mode

Implemented in `backend_go/validator/validate.go`.

Capabilities:

- run a continuous native sim
- run a restart-split native sim
- compare continuous vs restarted behavior
- optionally compare the continuous native sim against a Python reference sim
- produce a validation report with pass/fail checks

This is effectively a reusable restart-equivalence and reference-comparison harness.

### Validation plans

Implemented in `backend_go/validator/plan.go`.

Capabilities:

- load custom validation plans from JSON
- resolve built-in validation plans from the repo
- list built-in plans from the CLI
- aggregate scenario reports
- compute a readiness summary
- derive `ready_for_cutover`
- fail strict CI/shell workflows when the plan is not ready

Built-in plans currently include:

- `cutover-gate`
- `cutover-smoke`
- `representative-native`

Important nuance:

`ready_for_cutover=true` on a plan report means:

- the selected scenarios passed the criteria encoded into that plan summary

It does **not** automatically mean:

- the whole migration is universally done for all workloads forever

It is a strong readiness signal, not a magical proof of total equivalence.

## 17. State snapshots and aligned state validation

The Go backend writes aligned state snapshots and uses them in comparison.

Implemented pieces:

- `backend_go/model/state.go`
- `backend_go/persona/state_summary.go`
- `backend_go/io/state.go`

What this enables:

- compare the same simulation state at the same step
- avoid false drift caused by comparing different head times
- compare more than movement files alone

This was a critical improvement because earlier compare workflows could produce misleading mismatches when heads were not aligned.

## 18. Restart equivalence testing

The Go backend includes test coverage for stop/resume equivalence.

What is tested:

- movement files
- state snapshots
- environment files
- meta progression

Why this matters:

- restart safety is one of the real operational risks in long-running simulations
- this area is not being hand-waved; it is explicitly tested

## 19. Test coverage and hardening

The codebase includes tests across multiple subsystems:

- maze loading and pathfinding
- frontend payload compatibility
- scratch commit behavior
- orchestrator behavior
- cognition and retrieval
- planner behavior
- conversation behavior
- reflection behavior
- compare and validate tooling
- validation plan summaries and built-in plan discovery
- restart equivalence

The project has also been run under:

- `go test ./...`
- `go test -race ./...`

That does not prove full product parity, but it does materially improve confidence in internal correctness and race safety.

## What is only partially implemented

The next sections are important because "implemented" does not always mean "finished."

## 1. Planner parity is substantial, but not guaranteed to be identical

The planner is real and capable.

But the following are still only partially solved:

- exact prompt-level equivalence with Python `plan.py`
- exact decomposition behavior under all personas and time windows
- exact schedule rewrite semantics in every social interruption edge case
- exact long-term narrative behavior from the Python GPT stack

So the planner should be described as:

**implemented and operational, but not formally parity-complete.**

## 2. Conversation behavior is richer, but still not guaranteed to match Python GPT behavior

Conversation generation exists and can use a model.

But the following remain partial:

- exact prompt equivalence with the legacy Python prompts
- exact chat style and content distribution
- exact duration and summary parity
- exact context packaging parity

So conversation should be described as:

**implemented, functional, and much stronger than a stub, but not yet proven equivalent.**

## 3. Reflection is operational, but still approximate relative to the original system

Reflection now affects planning state and memory growth.

However, it is still only partially validated with respect to:

- focal point selection
- evidence linking
- thought quality
- long-horizon downstream behavior

So reflection should be described as:

**implemented and behaviorally meaningful, but not fully parity-certified.**

## 4. Retrieval quality is better than before, but not conclusively parity-equivalent

The Go retrieval path now combines:

- keyword retrieval
- semantic candidates
- recency / relevance / importance scoring

That is a major step forward.

But the following remain partial:

- full proof that ranking matches Python retrieval behavior closely enough over representative workloads
- real embedding behavior in every environment
- model-backed retrieval parity under all providers

## 5. Model-backed mode exists, but the default local mode still relies on deterministic fallbacks

This is an important distinction.

The Go backend supports real model-backed generation and embeddings.

But if no provider is configured:

- embeddings fall back to deterministic local generation
- text generation falls back to heuristics

That is a useful implementation strategy, but it means there are effectively two modes:

- model-backed mode
- heuristic fallback mode

Those modes are not equivalent.

## What is still missing

This section is the real "remaining work" list, not a generic wishlist.

## 1. Official repository cutover has not happened

Even though the Go backend is strong, it is still described as a backend candidate.

What is still missing:

- promote `backend_go` as the official backend path
- define the cutover decision formally in repo/process terms
- integrate the new backend into the primary repository workflow and team expectation

In simple terms:

**the code exists, but the organizational cutover has not been completed.**

## 2. The Python bridge has not been removed

This is one of the clearest signs the migration is not "done done."

Still present:

- `backend_go/bridge/python.go`
- `backend_go/pybridge/run_simulation.py`

What is missing:

- a decision that Go is sufficiently validated to stop depending on Python in the backend workflow
- the actual removal or deprecation path

## 3. Broader representative validation evidence is still needed

The validation tooling is strong.

What is still missing is more of the evidence layer:

- more representative validation-plan runs
- larger population runs
- longer multi-day runs
- clearly accepted drift thresholds on representative forks

This is important because passing one smoke plan and one gate plan is strong evidence, but not the same as broad product acceptance.

## 4. Exact parity claims should still be avoided

Today, it would be too strong to say:

- "the Go backend is behaviorally identical to Python"
- "the Go backend is a bug-for-bug port"
- "the Python backend can be safely deleted right now"

What is still missing for those stronger claims:

- more aligned reference comparisons
- more workload diversity
- more evidence around prompt-level behavior in model-backed mode

## 5. Model-backed operational stability at scale is not fully closed

The model client supports:

- retries
- rate limiting
- timeout
- provider configuration

What is still missing before calling this fully production-ready:

- broader evidence under real networked provider load
- rate-limit and retry behavior under heavier sustained runs
- acceptance criteria for model-backed operational stability

## 6. Richer social dynamics are still out of scope

The current migration target still models bilateral conversations and corresponding action overrides.

Not implemented as part of this migration:

- group conversations
- third-party joins
- generalized multi-agent social sessions
- richer social-dynamics redesign

That is not a bug in the migration. It is an explicit scope boundary.

## 7. Git/repo hygiene and promotion work is still pending

The code has been built out, but the final repo-level promotion work is still a distinct step.

What is still missing:

- final git integration decision
- any cleanup needed before official promotion
- final deprecation plan for legacy paths

## What can be honestly claimed today

These statements are defensible based on the current code:

- There is a native Go backend runtime.
- It can run simulations natively.
- It can load and save sim state in the existing storage layout.
- It has bounded parallel cognition.
- It has native world, memory, planner, conversation, reflection, and execution logic.
- It has optional model-backed generation and embeddings.
- It has comparison, validation, and validation-plan tooling.
- It has restart-equivalence coverage.
- It can produce cutover-style readiness reports.

## What should **not** be overstated today

These statements would still be too strong:

- The migration is universally complete in every sense.
- The Go backend is fully parity-identical to Python.
- The Python bridge can be removed immediately with no further acceptance step.
- One `ready_for_cutover=true` report means all future workloads are proven.

## Recommended next steps

If the goal is to finish the migration responsibly, the next steps should be:

1. Run the built-in representative validation plans on the target forks the team actually cares about.
2. Decide the acceptance bar for drift, especially in state and conversation behavior.
3. Document the promotion decision explicitly: when Go becomes the primary backend.
4. Remove or deprecate the Python bridge only after that decision is accepted.
5. Keep the richer social-dynamics work separate from the current migration, because it is a scope expansion, not just a porting task.

## Final assessment

The migration is in a strong state technically.

It is no longer accurate to describe `backend_go` as a speculative prototype. It is a real backend implementation with:

- real orchestration
- real state management
- real cognition plumbing
- real validation tooling
- real cutover scaffolding

But it is also not yet accurate to describe it as fully and finally complete.

The remaining work is now concentrated in:

- parity confidence
- representative validation evidence
- operational promotion
- Python bridge retirement

That is a much better place to be than "migration not started" or "runtime not real." The project has crossed the architecture threshold. What remains is the final stretch of proof and promotion.
