#!/usr/bin/env python3

import argparse
import json
import sys
from pathlib import Path


def load_json(path: Path) -> dict:
    try:
        return json.loads(path.read_text())
    except FileNotFoundError:
        raise SystemExit(f"missing file: {path}")
    except json.JSONDecodeError as exc:
        raise SystemExit(f"invalid json in {path}: {exc}")


def resolve_sim_code(frontend_root: Path, explicit_sim: str | None) -> str:
    if explicit_sim:
        return explicit_sim
    payload = load_json(frontend_root / "temp_storage" / "curr_sim_code.json")
    sim_code = str(payload.get("sim_code", "")).strip()
    if not sim_code:
        raise SystemExit("temp_storage/curr_sim_code.json does not contain sim_code")
    return sim_code


def main() -> int:
    parser = argparse.ArgumentParser(description="Show the current step for a simulation.")
    parser.add_argument("--sim", help="simulation code; defaults to temp_storage/curr_sim_code.json")
    parser.add_argument("--step-only", action="store_true", help="print only the current step")
    parser.add_argument("--target-steps", type=int, default=0, help="optional target step count for progress")
    args = parser.parse_args()

    frontend_root = Path(__file__).resolve().parent
    sim_code = resolve_sim_code(frontend_root, args.sim)
    meta = load_json(frontend_root / "storage" / sim_code / "reverie" / "meta.json")

    step = int(meta.get("step", 0))
    if args.step_only:
        print(step)
        return 0

    print(f"sim: {sim_code}")
    print(f"step: {step}")
    print(f"curr_time: {meta.get('curr_time', 'unknown')}")

    if args.target_steps > 0:
        pct = (step / args.target_steps) * 100
        remaining = max(args.target_steps - step, 0)
        print(f"progress: {pct:.2f}%")
        print(f"remaining_steps: {remaining}")

    return 0


if __name__ == "__main__":
    sys.exit(main())
