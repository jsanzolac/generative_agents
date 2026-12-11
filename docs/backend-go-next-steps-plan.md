# backend-go next steps plan

This plan turns the remaining items in `generative_agents/docs/backend-go-implementation-status.md` into a concrete execution order.

Update, April 2026:

- `research` mode fail-closed enforcement is now implemented
- per-step degraded-mode diagnostics are persisted
- the Go backend has been promoted as the primary backend path
- the Python bridge is now explicitly deprecated

That means the main remaining blocking item is no longer backend observability. It is representative provider-backed validation evidence on the target forks.

It assumes the current state is:

- native Go runtime exists
- run-level degraded-mode telemetry exists
- per-step fallback diagnostics are persisted under `storage/<sim>/diagnostics/model/<step>.json`
- `-require-model-backed` can already fail runs that use deterministic embeddings or heuristic fallback paths

## current posture

The backend is now in a better place operationally than behaviorally.

In other words:

- the runtime is real
- the storage and validation plumbing are real
- the backend can now say when it degraded
- the remaining risk is proving that research-facing runs are genuinely model-backed, not mixed-mode heuristic runs

That changes the priority order. The next work should focus less on architecture and more on enforcement, evidence, and cutover discipline.

## phase 1: close the research-integrity gap

Status: implemented for planner-critical fallback and deterministic embeddings.

This is the highest-priority phase.

### 1. fail closed on planner-critical fallback

Today the backend can report degradation. The next step is to stop silently continuing in research mode when planner-critical components fall back.

Implement:

- a strict runtime mode that aborts immediately when any planner-critical component degrades
- a separate strict gate for deterministic embeddings
- a saved terminal status in sim metadata so rejected runs are visibly marked as degraded

Planner-critical components should include:

- `daily_requirements`
- `hourly_schedule`
- `task_decomposition`
- `action_sector`
- `action_arena`
- `action_object`
- `wait_decision`
- `talk_decision`

Acceptance bar:

- a research run cannot complete successfully if one of these components used heuristic fallback
- the rejection reason is written to metadata and surfaced in CLI output

### 2. capture raw schema-failure evidence

Knowing that a fallback happened is necessary but not sufficient.

Implement:

- per-fallback raw output capture for model responses that failed parsing or option validation
- prompt and response snapshots in a debug artifact for replay
- truncation rules so artifacts are useful without becoming unbounded

Acceptance bar:

- every `invalid_json`, `schema_mismatch`, and `invalid_option_selected` event can be traced back to the exact raw model output that caused it

## phase 2: fix the embeddings credibility problem

This is the most important modeling caveat in the entire backend.

### embeddings highlight

The local embedding path is a deterministic 16-dimensional SHA1-derived vector. It is a placeholder, not a semantic embedding model.

That means:

- similarity scores from this path are not research-valid
- retrieval quality in local mode should not be used to support claims about cognition or institution emergence
- any run using deterministic embeddings must be labeled degraded

The practical consequence is simple: a run is not meaningfully "model-backed" if generation used a provider but memory retrieval still used deterministic placeholder embeddings.

Implement:

- hard research-mode prohibition on deterministic embeddings
- explicit embedding mode in every validation and cutover report
- provider-only embedding requirement for any run described as model-backed

Acceptance bar:

- reports distinguish `provider` embeddings from `deterministic` embeddings explicitly
- research runs fail if `embedding_mode != provider`

## phase 3: build representative validation evidence

The repo already has validation infrastructure. The missing part is breadth.

Implement:

- representative validation plans for the forks that matter most to the project
- multi-day runs, not only smoke-scale runs
- drift thresholds based on behavior, not only field equality

Behavioral metrics should include:

- conversation frequency
- topic diversity
- partner diversity
- location diversity
- repeat-contact rate
- overlap patterns across agents

Acceptance bar:

- the team can point to a small set of named representative plans and a clear acceptance threshold for each

## phase 4: separate migration completion from scope expansion

Do not mix migration acceptance with new social-dynamics features.

Migration-completion work:

- strict model-backed enforcement
- representative validation evidence
- repo promotion
- bridge retirement

Scope-expansion work:

- group conversations
- third-party joins
- richer institution-level dynamics

Acceptance bar:

- the Go backend can be declared the primary backend without needing group conversations first

## phase 5: cutover and bridge retirement

Status: promotion completed and bridge deprecation implemented; full removal remains optional follow-through once the team no longer needs the deprecated bridge path.

Only after the evidence above is in place:

- promote `backend_go` as the default backend path
- deprecate the Python bridge
- remove the bridge once the promotion decision is accepted

Acceptance bar:

- cutover is a documented repo decision, not just an informal assumption

## recommended implementation order

1. Add strict fail-closed planner gates and deterministic-embedding gates.
2. Add raw prompt/response debug artifacts for schema failures.
3. Add embedding mode fields to validation reports and cutover summaries.
4. Define representative validation plans and behavioral drift thresholds.
5. Run those plans on the real target forks and review the evidence.
6. Make the repository cutover decision explicitly.
7. Remove or deprecate the Python bridge.

## short rule to keep in mind

Do not call a run model-backed unless both of these are true:

- planner-critical decisions used provider-backed generation without fallback
- memory retrieval used real provider embeddings, not deterministic placeholders
