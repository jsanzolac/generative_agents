# backend-go cutover decision

This note records the repository-level promotion decision for the Go backend.

## decision

`generative_agents/backend_go` is the primary backend path for this repository.

The legacy Python backend is no longer the default execution path for normal development, validation, or production-oriented runs.

## what this means in practice

- native Go execution is the default path
- provider-backed `research` mode is the accepted path for research-grade runs
- the Python bridge is deprecated and requires explicit opt-in
- comparison against Python should prefer existing reference simulations over rerunning the Python backend through the bridge

## accepted finish line

The migration is treated as complete when all three of these are true:

1. `research` mode fails closed on planner-critical fallback or deterministic embeddings
2. representative provider-backed validation plans pass on the target forks
3. Go is the promoted backend and the Python bridge is deprecated or removed

## current repo posture

The repo now supports bullet 1 directly in code:

- `-run-mode research` rejects runs that fall back on planner-critical planning components
- `-run-mode research` rejects runs that use deterministic embeddings
- rejected runs are persisted with `run_status=degraded_rejected`

The repo also supports bullet 2 procedurally:

- built-in validation plans include `representative-research`
- `cutover-gate` and `cutover-smoke` now require `research` mode in their scenarios
- validation reports record run mode and embedding mode

Bullet 3 is reflected in repository behavior:

- `backend_go/README.md` documents Go as the primary backend
- the Python bridge is explicitly deprecated in the CLI

## non-blocking work

The following work is useful but does not block cutover:

- richer social dynamics
- additional diagnostics beyond current degraded-mode telemetry
- broader cleanup not required for research-mode enforcement or validation evidence

## command references

Representative provider-backed validation:

```bash
cd generative_agents/backend_go
GOCACHE=/tmp/go-build-cache go run . \
  -engine validate \
  -sim representative-research-check \
  -validate-plan representative-research \
  -model-provider openai-compatible \
  -run-mode research
```

Native research-mode run:

```bash
cd generative_agents/backend_go
GOCACHE=/tmp/go-build-cache go run . \
  -engine native \
  -fork full-week-sim-3 \
  -sim research-run \
  -steps 10 \
  -model-provider openai-compatible \
  -run-mode research
```
