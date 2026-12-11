# backend_go

Primary Go backend for the generative agents simulation.

## What exists today

- Native simulation runtime with `Freeze -> Parallel Cognition -> Resolve -> Commit -> Cleanup -> Reflect -> Execute`
- Configurable bounded worker pool for Phase 2 cognition
- Native maze loading, pathfinding, movement output writing, and headless environment progression
- Native planner, conversation, and reflection paths with heuristic fallback behavior
- Optional model-backed generation and embeddings through a configurable HTTP provider
- Python-vs-Go comparison mode for validation
- Validation suite mode for restart consistency and optional reference comparison
- `research` run mode that fails closed on planner-critical fallback or deterministic embeddings
- Per-step degraded-mode diagnostics under `storage/<sim>/diagnostics/model/<step>.json`

## Run the native backend

```bash
cd generative_agents/backend_go
GOCACHE=/tmp/go-build-cache go run . \
  -engine native \
  -fork base_the_ville_isabella_maria_klaus \
  -sim my-go-sim \
  -steps 10 \
  -cognition-workers 8
```

## Run with a model provider

The backend can use a model provider for embeddings and text generation.

Environment variables:

```bash
export GA_MODEL_PROVIDER=openai-compatible
export GA_MODEL_BASE_URL=https://api.openai.com/v1
export GA_MODEL_API_KEY=...
export GA_MODEL_CHAT_MODEL=gpt-4.1-mini
export GA_MODEL_EMBED_MODEL=text-embedding-3-small
```

Then run:

```bash
GOCACHE=/tmp/go-build-cache go run . \
  -engine native \
  -run-mode research \
  -fork full-week-sim-3 \
  -sim model-backed-go-sim \
  -steps 25 \
  -cognition-workers 12
```

The local default provider still works without network or API keys. In that case the backend falls back to deterministic embeddings and heuristic text generation.

That local mode is useful for development and infrastructure smoke tests. It is not accepted as a research-mode run.

## Run modes

- `standard`: continue on degraded model behavior and record it in saved diagnostics and reports
- `research`: fail closed if any planner-critical component falls back or if embeddings are deterministic

Example:

```bash
GOCACHE=/tmp/go-build-cache go run . \
  -engine native \
  -run-mode research \
  -fork full-week-sim-3 \
  -sim research-check \
  -steps 10 \
  -cognition-workers 8
```

If `research` mode rejects a run, the sim metadata is marked with `run_status=degraded_rejected`.

## Compare Python and Go

```bash
GOCACHE=/tmp/go-build-cache go run . \
  -engine compare \
  -fork full-week-sim-3 \
  -sim parity-check \
  -steps 5
```

This produces:

- `parity-check-python`
- `parity-check-go`
- `storage/parity-check-comparison-report.json`

The report compares movement payloads and persona state drift, including:

- movement coordinates
- description and emoji
- chat length
- action address/description/duration
- chatting state
- planned path length
- daily schedule shape
- event and memory stream sizes

When both runs have step-aligned state snapshots available, compare mode evaluates state drift across all common snapshot steps, not just the latest head step.

If the Python runtime is not available locally, you can compare two existing runs already present in storage:

```bash
GOCACHE=/tmp/go-build-cache go run . \
  -engine compare \
  -sim codex_native_daytime_smoke_4 \
  -compare-python-sim some-existing-python-run \
  -compare-go-sim codex_native_daytime_smoke_4
```

## Run the validation suite

```bash
GOCACHE=/tmp/go-build-cache go run . \
  -engine validate \
  -fork full-week-sim-3 \
  -sim validation-check \
  -steps 5 \
  -cognition-workers 8 \
  -validate-python-sim full-week-sim-3
```

This creates:

- `validation-check-continuous`
- `validation-check-restart`
- `storage/validation-check-validation-report.json`

The suite runs a continuous native sim, reruns the same workload with a stop/resume split, compares those runs, and optionally compares the continuous native run against an existing Python reference sim.

## Run a validation plan

Validation plans let you run several representative validation suites and aggregate them into one report.

Built-in plans currently available in the repo:

- `cutover-gate`
- `cutover-smoke`
- `representative-native`
- `representative-research`

List them from the CLI with:

```bash
GOCACHE=/tmp/go-build-cache go run . -list-validation-plans
```

Plan reports include an aggregate summary with:

- passed and failed scenario counts
- total movement/state mismatch counts across nested comparisons
- total aligned state steps compared
- `ready_for_cutover`
- `unmet_criteria`

Example plan file:

```json
{
  "name": "cutover-smoke",
  "scenarios": [
    {
      "name": "full-week-reference",
      "fork_sim_code": "full-week-sim-3",
      "steps": 2,
      "reference_python_sim": "full-week-sim-3",
      "cognition_workers": 8
    }
  ]
}
```

Run it with:

```bash
GOCACHE=/tmp/go-build-cache go run . \
  -engine validate \
  -sim validation-plan-check \
  -validate-plan cutover-smoke
```

This creates `storage/validation-plan-check-validation-plan-report.json`.

You can still point `-validate-plan` at any JSON file path if you want a custom plan.

Validation commands are strict by default: if a suite or plan fails, or if a plan is not `ready_for_cutover`, the process exits with status `1`. Use `-validation-strict=false` only when you want to inspect reports without failing the shell/CI step.

For representative provider-backed validation, use:

```bash
GOCACHE=/tmp/go-build-cache go run . \
  -engine validate \
  -sim representative-research-check \
  -validate-plan representative-research \
  -model-provider openai-compatible \
  -run-mode research
```

## Promotion status

The Go backend is the promoted backend path for this repository.

The remaining acceptance path is narrower:

1. `go test ./...` passes consistently, including `go test -race ./...`
2. Representative validation plans pass in provider-backed `research` mode on the target forks
3. The Python bridge path is treated as deprecated and is no longer needed for normal execution

## Python bridge

The Python bridge is deprecated.

- `-engine python` now requires `-allow-deprecated-python-bridge`
- `-engine compare` without `-compare-python-sim` also requires `-allow-deprecated-python-bridge`
- the promoted workflow is native Go execution plus comparison against existing Python reference sims when needed
