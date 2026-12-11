# CRSEC vs Current Go Cognitive Module

## Why this document exists

The local paper `cresp.pdf` proposes a substantially different cognitive architecture from the one currently implemented in `backend_go`.

The current Go backend is optimized around:

- believable situated activity planning
- memory retrieval and reflection
- bounded parallel cognition
- explicit social conflict arbitration after tentative actions are produced

The CRSEC architecture from Ren et al. is optimized around:

- explicit norm creation
- norm diffusion through communication and observation
- norm evaluation and synthesis
- norm-aware compliance in plans and actions

If the project goal is to study norm formation with a closer approximation to human normative cognition, CRSEC should not be treated as a prompt tweak inside the existing planner. It should be introduced as an alternative cognitive module that runs inside the same Go runtime and shares the same simulation contract.

The right target is not replacement. The right target is a switchable cognitive architecture layer.

## Executive summary

The current Go module and CRSEC solve different problems.

- The current module asks: given memory, context, and goals, what should this agent do next?
- CRSEC asks: how do agents create, adopt, validate, spread, synthesize, and comply with norms over time?

That means CRSEC is not just a better planner. It is a different state machine with different persistent state, different intermediate artifacts, and different evaluation criteria.

The existing Go architecture is still a good host for it because the runtime already has the boundaries we need:

- `PhaseFreeze` gives a clean snapshot of the world.
- `PhaseCognition` already runs persona cognition independently and in parallel.
- `PhaseFinalize` centralizes conversation arbitration and final action commit.
- `Reflect()` already provides a natural place for post-interaction learning and long-term synthesis.

The recommended path is:

1. Introduce a `CognitiveModule` strategy interface.
2. Wrap the current implementation as the default `classic` module.
3. Add a new `crsec` module with its own persistent norm state.
4. Keep `TentativeAction` as the shared output contract so the orchestrator does not need to be rewritten.
5. Extend diagnostics and validation to measure norm emergence, not just run parity.

## Current Go cognitive architecture

## Runtime shape

Today the main execution path is:

- `backend_go/orchestrator/server.go`
- `PhaseFreeze()`
- `PhaseCognition()`
- `PhaseFinalize()`

Within cognition, each persona currently runs:

- `Persona.Perceive()` in `backend_go/persona/cognition.go`
- `Persona.Retrieve()` in `backend_go/persona/cognition.go`
- `Persona.BuildTentativeAction()` in `backend_go/persona/planner.go`

The orchestration contract is already clean:

- cognition produces a `model.TentativeAction`
- the orchestrator resolves conversations
- final actions are committed centrally
- reflection happens after final action commit

This is important because it means the system already has a shared runtime API for multiple cognition implementations.

## State model

The current module stores agent cognition mainly in three places:

- `SpatialMemory`
- `AssociativeMemory`
- `Scratch`

`Scratch` contains short-horizon planning and action state such as:

- daily requirements
- hourly schedule
- current action
- chat status
- pathing state

What it does not contain is an explicit normative layer:

- no personal norm database
- no norm activation or validity state
- no entrepreneur role
- no explicit normative information extracted from observation or dialogue
- no norm-specific evaluation or synthesis cycle

## Cognitive emphasis

The current Go module is best described as:

- event perception
- memory retrieval
- goal and schedule construction
- action selection
- optional conversation and wait reactions
- reflection that turns recent events and chats into thoughts

Norms may appear indirectly because LLM outputs are trained on human text, but they are not first-class computational objects.

## What the CRSEC paper proposes

The paper in `cresp.pdf` describes a normative architecture called `CRSEC` with four modules:

- Creation & Representation
- Spreading
- Evaluation
- Compliance

The paper's key claim is that norm emergence requires explicit mechanisms for:

- where norms come from
- how they are represented
- how they spread
- how they are sanity-checked
- how they are synthesized over time
- how they shape plans and actions

## Norm representation

CRSEC models a personal norm as a structured object, not as latent prompt text.

The paper represents a personal norm as a quintuple with:

- content in natural language
- utility or importance
- norm type: descriptive or injunctive
- activated flag
- valid flag

That is a fundamentally different state model from the current Go backend, which only has memories, schedules, and actions.

## Norm creation

In CRSEC, some agents are norm entrepreneurs. They generate initial personal norms from their descriptions and values, then store them in a personal norm database.

This means norm formation is seeded as an explicit cognitive process rather than treated as an accidental byproduct of retrieval and planning.

## Norm spreading

CRSEC spreads norms through two explicit channels:

- communication
- observation

Communication path:

- the sender detects conflict between observations and its personal norms
- the sender may decide to initiate a conversation to influence others
- the receiver extracts normative information from the conversation

Observation path:

- the agent generates thoughts from observed behavior
- the agent extracts normative information from those thoughts

In both cases, newly extracted normative information is stored first as unqualified candidate state, not immediately accepted as a norm.

## Evaluation

CRSEC inserts a sanity-check layer between norm detection and norm adoption.

Immediate evaluation checks:

- consistency with the preceding conversation or thought
- duplication against existing norms
- norm-type correctness
- conflict with existing qualified norms

Long-term synthesis:

- groups specific norms
- derives a more abstract norm
- re-evaluates it
- deactivates narrower norms when an abstract one is accepted

This is much closer to how norm consolidation works in human social cognition than the current reflect-and-store-thought loop.

## Compliance

CRSEC treats compliance as a distinct process at two levels:

- compliance in planning
- compliance in actions

This matters because a norm-aware system is not only able to talk about norms. It must let norms constrain what gets planned and what gets executed.

## Head-to-head comparison

| Dimension | Current Go module | CRSEC module | Why it matters |
| --- | --- | --- | --- |
| Primary objective | Produce plausible situated behavior and conversations | Produce norm emergence and norm-aware behavior | The experimental target changes |
| Core state | Spatial memory, associative memory, scratch schedule/action state | All of the current state plus explicit personal norm database | Norms become observable and testable |
| Social learning | Indirect through memories and reflections | Direct through observation and conversation as norm channels | Better fit for studying norm formation |
| Conflict semantics | Conversation and wait reactions, but no explicit normative conflict model | Conflict detection against personal norms is first-class | Important for norm emergence experiments |
| Reflection | Generates thoughts from memories and conversations | Also evaluates candidate norms and synthesizes norm sets | Adds normative consolidation |
| Planning input | Goals, memory, current context | Goals, memory, current context, qualified norms | Makes norms behaviorally consequential |
| Action compliance | Mostly inherited from chosen action and schedule | Explicit norm-aware action generation | Better approximation of situated norm adherence |
| Persistence | Scratch and associative memory | Scratch, associative memory, and module-specific norm state | Needed for restartable norm evolution |
| Evaluation metrics | Parity, restart equivalence, degraded-model diagnostics | Adoption, compliance, conflict decline, descriptive vs injunctive spread | Needed to validate the right phenomenon |
| Research use | Strong for runtime architecture and believable activity traces | Stronger for studying emergence of social norms | Aligns with the stated project goal |

## Bottom-line interpretation

The current Go module is a good base architecture, but it is not an explicit theory of norm formation.

CRSEC is closer to a norm formation theory because it introduces:

- explicit normative memory
- explicit norm diffusion channels
- explicit norm qualification
- explicit norm synthesis
- explicit norm-aware compliance

For the specific goal of approximating human cognitive patterns behind norm formation, CRSEC is the better research module.

For the specific goal of preserving the current backend's runtime and validation posture, the current module is the better default module.

That is why switchability is the right design.

## Recommended architecture change

## Design principle

Keep the current runtime and orchestration stable. Make cognition pluggable.

The orchestrator should continue to expect one common output:

- `model.TentativeAction`

Everything else should be module-owned.

## Proposed module abstraction

Introduce a strategy interface in the Go backend.

Important implementation note:

- the interface should live in `backend_go/persona`, or in another lower-level package that does not import `persona`
- do not place it in a package that imports `persona.Persona` while `persona.Persona` also depends on that package, or Go will form an import cycle

Suggested interface:

```go
type CognitiveModule interface {
	Name() string
	RunCognition(p *Persona, snapshot *model.WorldSnapshot, maze *world.Maze) (model.TentativeAction, error)
	Reflect(p *Persona) error
	SaveState(personaFolder string, p *Persona) error
	LoadState(personaFolder string, p *Persona) error
	StateSummary(p *Persona) map[string]any
}
```

This is intentionally narrow.

- `RunCognition` preserves the current parallel cognition contract.
- `Reflect` gives CRSEC a home for immediate evaluation and long-term synthesis.
- `SaveState` and `LoadState` let each module persist its own data without polluting generic scratch state.
- `StateSummary` supports diagnostics and validation.

## Module kinds

Start with two module kinds:

- `classic`
- `crsec`

Meaning:

- `classic`: today's Go implementation with perceive/retrieve/plan/reflect
- `crsec`: new norm-centric implementation

The `classic` module should wrap the current behavior first before any CRSEC work begins. That is the compatibility anchor.

## Concrete integration points in the existing code

## 1. CLI and server configuration

Add a new flag in `backend_go/main.go`:

- `-cognitive-module classic|crsec`

Thread it into:

- `orchestrator.ServerOptions`
- `orchestrator.NewServerWithOptions(...)`

Persist it in simulation metadata so restart runs cannot accidentally switch module:

- extend `backend_go/io/storage.go` `SimulationMeta`

Suggested metadata field:

- `cognitive_module`

## 2. Persona wiring

Add a module field to `persona.Persona`, for example:

```go
Module CognitiveModule
```

Then change:

- `Persona.RunCognition(...)`
- `Persona.Reflect()`

so that they delegate to the selected module instead of hardcoding the current implementation.

The current logic in:

- `backend_go/persona/cognition.go`
- `backend_go/persona/planner.go`
- `backend_go/persona/reflect.go`

becomes the implementation of `classic`.

## 3. Keep the orchestrator contract stable

`PhaseCognition()` in `backend_go/orchestrator/server.go` should not need conceptual redesign.

It should still do:

- bounded parallel fan-out by persona
- one module run per persona
- deterministic writeback by persona index

This is a major advantage. It means module experimentation does not require reopening the concurrency architecture.

## 4. Module-specific persistence

Do not overload `scratch.json` with CRSEC-only state.

Instead store module state separately, for example:

- `bootstrap_memory/cognitive/classic.json`
- `bootstrap_memory/cognitive/crsec.json`

For CRSEC, persist explicit normative state such as:

- entrepreneur flag
- personal norm database
- candidate normative information
- synthesis thresholds
- counters for detected conflicts and norm-origin events

This avoids contaminating the generic state model and makes A/B experiments cleaner.

## 5. State summaries and diagnostics

Extend `model.PersonaStateSummary` and step diagnostics to expose module-relevant state.

At minimum record:

- `cognitive_module`
- active norm count
- qualified norm count
- invalid candidate norm count
- norm conflicts detected this step
- norm-driven conversations initiated
- norm-compliant action count

Add module diagnostics under a dedicated path, for example:

- `storage/<sim>/diagnostics/cognition/<step>.json`

This is necessary because the current validation stack is mostly parity-oriented, while CRSEC needs process observability.

## How CRSEC maps onto the current Go runtime

## Creation & Representation

Best fit:

- simulation bootstrap
- new-simulation fork creation
- optionally new-day initialization if norms can be revised

Implementation idea:

- assign some agents `entrepreneur=true` from scenario config
- create initial norms from agent description through model prompts
- persist them in the module state before the first step

This should not live in `longTermPlanning()` because it is not just schedule generation.

## Spreading

Best fit:

- observation-based spreading inside cognition
- chat-based spreading inside reflection after conversations conclude

Observation path:

- reuse `Perceive()` output and reflection-style thought generation
- add CRSEC-specific extraction of normative information from observation-derived thoughts

Communication path:

- reuse current talk-intent and conversation machinery
- in the CRSEC module, decide whether detected norm conflict should increase talk priority
- after chat completion, identify normative information from the conversation transcript

Important design rule:

- do not mutate shared social outcomes during parallel cognition

Norm spreading can affect the agent's own module state, talk intent, and later reflection, but conversation pairing should remain centralized in the orchestrator.

## Evaluation

Best fit:

- `Reflect()` in the CRSEC module

Reason:

- it already runs after final action commit
- it already has access to recent conversations and memory traces
- it is the natural place for post-hoc qualification and consolidation

Immediate evaluation can be implemented as:

- consistency check against source thought or chat
- duplication check against qualified norms
- type validation
- conflict check against qualified norms

Long-term synthesis can run:

- on a threshold
- at day boundaries
- or after a fixed number of newly accepted norms

## Compliance

Best fit:

- planning compliance inside the CRSEC module's `RunCognition()`
- action compliance as a final action-generation substep before `TentativeAction` is returned

In the current runtime, the cleanest mapping is:

- generate norm-aware schedule and current-task intent
- then generate norm-aware action details for the current step

That keeps the shared output contract unchanged while still letting CRSEC influence both plans and actions.

## Proposed CRSEC data model

Add a new module-owned state type, for example:

```go
type PersonalNorm struct {
	Content   string `json:"content"`
	Utility   int    `json:"utility"`
	Type      string `json:"type"` // des or inj
	Active    bool   `json:"active"`
	Valid     bool   `json:"valid"`
	Source    string `json:"source"` // seed, chat, observation, synthesis
	CreatedAt string `json:"created_at"`
}
```

And a database wrapper, for example:

```go
type NormDatabase struct {
	Entrepreneur bool           `json:"entrepreneur"`
	Qualified    []PersonalNorm `json:"qualified"`
	Candidates   []PersonalNorm `json:"candidates"`
}
```

Useful optional fields:

- `SourceEvidenceIDs`
- `Theme`
- `AbstractedFrom`
- `LastActivatedAt`
- `AcceptedByEvaluation`

This state should live outside `Scratch`.

## Phased implementation plan

## Phase 1: make cognition switchable without changing behavior

Goal:

- no functional change
- only architecture change

Tasks:

1. Introduce `CognitiveModule`.
2. Implement `classic` by wrapping today's logic.
3. Add `-cognitive-module`.
4. Persist module selection in `meta.json`.
5. Add tests that `classic` produces identical outputs to current behavior.

Exit criteria:

- default runs still behave the same
- restart runs preserve selected module

## Phase 2: add CRSEC state and persistence

Goal:

- establish a real normative data model before prompt work

Tasks:

1. Add module-specific storage under `bootstrap_memory/cognitive/`.
2. Define `PersonalNorm`, candidate norm, and database types.
3. Add entrepreneur role configuration.
4. Expose module and norm counts in state summaries.

Exit criteria:

- CRSEC personas can load and save empty or seeded norm databases
- no planner logic depends on norms yet

## Phase 3: implement Creation & Representation

Goal:

- seed explicit norms from agent descriptions

Tasks:

1. Add a CRSEC initialization pass for entrepreneurs.
2. Generate norms from agent descriptions through model prompts.
3. Store generated norms as qualified initial norms.
4. Add deterministic fallback policy and telemetry for norm creation.

Exit criteria:

- entrepreneurs start with explicit norms
- non-entrepreneurs start with empty databases

## Phase 4: implement Spreading

Goal:

- let norms move through the society

Tasks:

1. Add observation-based normative information extraction.
2. Add chat-based normative information extraction from completed conversations.
3. Add conflict detection between observations and qualified norms.
4. Let norm conflict influence talk initiation and talk priority.

Exit criteria:

- agents accumulate candidate normative information from both observation and chat
- talk behavior changes in norm-relevant situations

## Phase 5: implement Evaluation

Goal:

- stop candidate norms from becoming noise

Tasks:

1. Add consistency checks against source chat or thought.
2. Add duplication detection.
3. Add type validation for descriptive vs injunctive norms.
4. Add conflict checks against accepted norms.
5. Add long-term synthesis and abstraction.

Exit criteria:

- accepted norms are a filtered subset of candidates
- norm database stays compact over longer runs

## Phase 6: implement Compliance

Goal:

- make norms behaviorally real

Tasks:

1. Generate norm-aware plans from goals plus qualified norms.
2. Generate norm-aware current-step actions from plan plus norms.
3. Track when actions explicitly comply with or violate active norms.
4. Record normative action diagnostics for analysis.

Exit criteria:

- accepted norms measurably affect planning and action selection

## Phase 7: add validation for norm emergence

Goal:

- evaluate the right thing, not only runtime correctness

Tasks:

1. Add norm metrics to reports:
   - acceptance rate
   - compliance rate
   - conflict frequency
   - norm-specific conversation volume
   - descriptive vs injunctive emergence rate
2. Add CRSEC scenarios with seeded conflicting preferences.
3. Compare `classic` vs `crsec` on the same fork and same model settings.
4. Preserve current restart-equivalence and degraded-mode reporting.

Exit criteria:

- the repo can compare cognitive modules on norm-formation outcomes

## Proposed experiment structure once switchability exists

For each scenario, run:

- `classic`
- `crsec`

on the same:

- fork
- model provider
- chat model
- embedding model
- step budget
- cognition worker count

Compare:

- social conflict counts over time
- number of norm-relevant chats and thoughts
- adoption rate of candidate and qualified norms
- rate of norm-compliant actions
- whether norm emergence stabilizes or fragments
- whether descriptive norms remain harder than injunctive norms

This matters because the scientific question is comparative:

- does explicit normative cognition produce more human-like norm formation dynamics than the current planner-centric architecture?

Without switchability, that question is hard to answer cleanly.

## Design rules to keep the implementation honest

1. Do not entangle CRSEC with the default module.
2. Do not store CRSEC-only state in generic scratch unless the field is runtime-agnostic.
3. Do not bypass `TentativeAction`; the shared runtime contract is valuable.
4. Do not let module-specific logic mutate shared world state during parallel cognition.
5. Do not evaluate CRSEC only with parity metrics; add norm-emergence metrics.
6. Keep `classic` as the default until CRSEC has its own stable validation story.

## Recommendation

The current Go backend should evolve from:

- one hardcoded cognition path

to:

- one shared runtime
- two selectable cognitive modules

Recommended near-term target:

- keep `classic` as default
- add `crsec` as an experimental module
- make module choice explicit in CLI, metadata, state summaries, and validation reports

That gives the project what it needs:

- continuity for the current backend
- room for a more norm-realistic cognitive theory
- clean A/B comparisons for research on human-like norm formation
