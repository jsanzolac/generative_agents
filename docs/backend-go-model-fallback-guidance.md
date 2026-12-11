# backend-go model fallback guidance

This note captures how to treat planner fallbacks and embedding fallbacks in the Go backend going forward.

The short version:

- the Go backend currently prefers continuity over strictness
- if a model call fails or returns data that does not fit the expected shape, the system often falls back to deterministic heuristics
- this is acceptable for local development and infrastructure testing
- this is not acceptable to silently rely on for research runs that claim model-backed agent cognition

## why this matters

The planner sits upstream of most behavior that later looks "social":

- daily requirements
- hourly schedule shape
- task decomposition
- action location choice
- wait vs talk decisions

If any of those decisions silently degrade into hard-coded logic, the simulation can still run, but parts of the behavior are no longer coming from model-backed reasoning. That means the run may be operationally valid while being epistemically invalid for research conclusions.

## the current risk pattern

Today the common pattern is:

1. try a model call
2. parse the result into a narrow schema
3. if the call fails, times out, returns empty text, or does not parse cleanly, return `false`
4. continue with heuristic logic

That means degradation can happen at the level of an individual decision, not only at the level of the whole run.

Examples:

- model-backed daily requirements, but heuristic hourly schedule
- model-backed schedule, but heuristic task decomposition
- model-backed planning, but heuristic location selection
- model-backed planning, but heuristic wait / talk reactions

This mixed mode is the main thing to make explicit in future work.

## required future posture

The system should treat model-backed behavior as an explicit runtime mode, not as an assumption.

Recommended modes:

- `local-dev`: heuristic fallbacks allowed, warnings visible
- `integration-test`: fallbacks allowed, but every fallback is recorded in telemetry and surfaced in reports
- `research`: fail closed on planner-generation fallback or deterministic embeddings
- `demo`: fallbacks allowed only if the UI clearly labels the run as degraded

## policy for planner fallbacks

Future planner work should follow these rules.

### 1. never hide degradation

Every planner component that can fall back should emit structured telemetry with:

- simulation code
- step
- persona name
- component name
- attempted mode
- actual mode used
- failure reason

Suggested components:

- `daily_requirements`
- `hourly_schedule`
- `identity_revision`
- `task_decomposition`
- `action_sector`
- `action_arena`
- `action_object`
- `wait_decision`
- `talk_decision`

### 2. separate "provider failed" from "schema failed"

These are different problems and should not be merged into one generic fallback bucket.

Track at least:

- `provider_unavailable`
- `timeout`
- `rate_limited`
- `empty_response`
- `invalid_json`
- `schema_mismatch`
- `invalid_option_selected`

This matters because the fix for a provider outage is not the same as the fix for a schema that is too brittle.

### 3. add strict mode for research runs

For research or publication-facing runs, planner fallback should not silently proceed.

Recommended behavior:

- if a planner generation step falls back, stop the run and mark it `degraded_rejected`
- if strict mode is disabled, continue but mark the run `degraded_accepted`

The important part is that a run should never be mistaken for a fully model-backed run when it is not.

### 4. keep fallback code, but demote its role

The heuristic planner should remain in the repo because it is useful for:

- offline development
- regression tests
- storage and orchestration validation
- deterministic smoke tests

But it should be treated as infrastructure support, not as a substitute for research-grade cognition.

### 5. validate behavior, not just schema compliance

A successful JSON parse is not enough.

Future validation should also check:

- schedule diversity
- location diversity
- repeat-contact frequency
- partner diversity
- conversation topic diversity
- time overlap between agents

The risk is that a schema-compliant response can still collapse into repetitive behavior.

## schema guidance

The current planner path is sensitive to parsing failures. In future iterations:

- keep schemas narrow enough to validate reliably
- avoid over-constraining text fields that naturally vary
- when the model must pick from a known list, validate against the list explicitly
- log the raw model output when parsing fails
- preserve the raw output in debug artifacts for replay

Where possible, prefer structured-output mechanisms that reduce free-form parsing risk.

## embeddings highlight

Important: deterministic embeddings are not semantically valid embeddings.

The local fallback embedding path is currently a deterministic 16-dimensional SHA1-derived vector. This is useful as a stable placeholder for code paths that require an embedding-shaped value. It is not a meaningful semantic representation.

Implications:

- cosine similarity over these vectors should not be treated as semantic retrieval
- memory ranking that depends on these embeddings is not research-valid
- any run using deterministic embeddings must be marked as degraded
- research mode should fail if deterministic embeddings are active

Recommended policy:

- `local-dev`: deterministic embeddings allowed with prominent warning
- `integration-test`: deterministic embeddings allowed only to exercise plumbing
- `research`: deterministic embeddings forbidden
- `demo`: deterministic embeddings allowed only if the run is clearly labeled non-research

Recommended telemetry fields:

- `embedding_mode`: `provider` or `deterministic`
- `embedding_provider`
- `embedding_model`
- `deterministic_embedding_count`

Recommended hard gate:

- if `embedding_mode != provider`, do not describe the run as model-backed memory retrieval

## implementation checklist

Near-term implementation steps:

1. add a run-level `degraded` flag and `degradation_reasons` array
2. add per-step planner telemetry for every fallback-capable component
3. add a strict runtime flag for research runs
4. record whether each planner decision came from model or heuristic logic
5. record embedding mode in run metadata and validation reports
6. fail strict runs if deterministic embeddings are used
7. surface degraded mode in CLI output, saved reports, and any UI status panels

## acceptance standard for future work

We should only describe a run as "model-backed" when all of the following are true:

- planner-critical decisions used provider-backed generation
- semantic memory retrieval used real provider embeddings
- no strict-mode degradation gate was tripped
- run metadata records the provider and model used

If any of those are false, the run should be described as degraded, mixed-mode, or heuristic-backed instead.

## recommended wording in reports

Good:

- `model-backed run with no planner fallbacks`
- `mixed-mode run: hourly schedule fallback triggered for 3 personas`
- `degraded run: deterministic embeddings active`

Bad:

- `model-backed run` when deterministic embeddings were active
- `LLM agents` when planner fallbacks decided core behavior
- `semantic retrieval` when deterministic embeddings were used

## closing principle

The goal is not to eliminate every fallback.

The goal is to make fallback behavior observable, correctly labeled, and impossible to confuse with genuine model-backed cognition in research settings.
