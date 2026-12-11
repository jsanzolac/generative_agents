#!/usr/bin/env python3
"""
Compatibility runner for the original Python generative-agents backend.

This is intentionally narrow: it exposes the non-interactive simulation loop
needed by the Go CLI without importing `reverie.py`, which currently pulls in
interactive-only dependencies such as selenium.
"""

from __future__ import annotations

import argparse
import datetime
import json
import os
import sys
from pathlib import Path


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser(description="Run the original Python simulation loop")
    parser.add_argument("--fork", default="", help="simulation code to fork from if target does not exist")
    parser.add_argument("--sim", required=True, help="simulation code to run")
    parser.add_argument("--steps", type=int, default=1, help="number of steps to run")
    return parser.parse_args()


BACKEND_SERVER = Path(__file__).resolve().parents[2] / "reverie" / "backend_server"
PYBRIDGE_DIR = Path(__file__).resolve().parent
if str(PYBRIDGE_DIR) not in sys.path:
    sys.path.insert(0, str(PYBRIDGE_DIR))
if str(BACKEND_SERVER) not in sys.path:
    sys.path.insert(0, str(BACKEND_SERVER))

from global_methods import copyanything  # noqa: E402
from maze import Maze  # noqa: E402
from persona.persona import Persona  # noqa: E402
from utils import fs_storage, fs_temp_storage  # noqa: E402


class BridgeServer:
    def __init__(self, fork_sim_code: str, sim_code: str):
        self.fork_sim_code = fork_sim_code
        self.sim_code = sim_code
        self.sim_folder = Path(fs_storage) / sim_code
        self._ensure_sim_folder()

        reverie_meta = self._load_json(self.sim_folder / "reverie" / "meta.json")

        self.start_time = datetime.datetime.strptime(
            f"{reverie_meta['start_date']}, 00:00:00",
            "%B %d, %Y, %H:%M:%S",
        )
        self.curr_time = datetime.datetime.strptime(
            reverie_meta["curr_time"],
            "%B %d, %Y, %H:%M:%S",
        )
        self.sec_per_step = reverie_meta["sec_per_step"]
        self.maze = Maze(reverie_meta["maze_name"])
        self.step = reverie_meta["step"]

        self.personas = {}
        self.personas_tile = {}

        init_env = self._load_json(self.sim_folder / "environment" / f"{self.step}.json")
        for persona_name in reverie_meta["persona_names"]:
            persona_folder = self.sim_folder / "personas" / persona_name
            p_x = init_env[persona_name]["x"]
            p_y = init_env[persona_name]["y"]
            persona = Persona(persona_name, str(persona_folder))

            self.personas[persona_name] = persona
            self.personas_tile[persona_name] = (p_x, p_y)
            self.maze.tiles[p_y][p_x]["events"].add(persona.scratch.get_curr_event_and_desc())

        self._signal_frontend()

    def _ensure_sim_folder(self) -> None:
        if self.sim_folder.exists():
            return
        if not self.fork_sim_code:
            raise FileNotFoundError(
                f"simulation {self.sim_code!r} does not exist and no fork simulation was provided"
            )

        fork_folder = Path(fs_storage) / self.fork_sim_code
        if not fork_folder.exists():
            raise FileNotFoundError(f"fork simulation {self.fork_sim_code!r} not found")

        copyanything(str(fork_folder), str(self.sim_folder))
        meta_path = self.sim_folder / "reverie" / "meta.json"
        reverie_meta = self._load_json(meta_path)
        reverie_meta["fork_sim_code"] = self.fork_sim_code
        self._write_json(meta_path, reverie_meta)

    def save(self) -> None:
        reverie_meta = {
            "fork_sim_code": self.fork_sim_code,
            "start_date": self.start_time.strftime("%B %d, %Y"),
            "curr_time": self.curr_time.strftime("%B %d, %Y, %H:%M:%S"),
            "sec_per_step": self.sec_per_step,
            "maze_name": self.maze.maze_name,
            "persona_names": list(self.personas.keys()),
            "step": self.step,
        }
        self._write_json(self.sim_folder / "reverie" / "meta.json", reverie_meta)

        for persona_name, persona in self.personas.items():
            save_folder = self.sim_folder / "personas" / persona_name / "bootstrap_memory"
            persona.save(str(save_folder))

    def run_steps(self, steps: int) -> None:
        os.makedirs(self.sim_folder / "movement", exist_ok=True)
        game_obj_cleanup = {}

        for _ in range(steps):
            curr_env_file = self.sim_folder / "environment" / f"{self.step}.json"
            if not curr_env_file.exists():
                raise FileNotFoundError(
                    f"frontend environment file not found for step {self.step}: {curr_env_file}"
                )

            new_env = self._load_json(curr_env_file)

            for key, val in game_obj_cleanup.items():
                self.maze.turn_event_from_tile_idle(key, val)
            game_obj_cleanup = {}

            for persona_name, persona in self.personas.items():
                curr_tile = self.personas_tile[persona_name]
                new_tile = (new_env[persona_name]["x"], new_env[persona_name]["y"])

                self.personas_tile[persona_name] = new_tile
                self.maze.remove_subject_events_from_tile(persona.name, curr_tile)
                self.maze.add_event_from_tile(persona.scratch.get_curr_event_and_desc(), new_tile)

                if not persona.scratch.planned_path:
                    curr_obj = persona.scratch.get_curr_obj_event_and_desc()
                    game_obj_cleanup[curr_obj] = new_tile
                    self.maze.add_event_from_tile(curr_obj, new_tile)
                    blank = (curr_obj[0], None, None, None)
                    self.maze.remove_event_from_tile(blank, new_tile)

            movements = {"persona": {}, "meta": {}}
            for persona_name, persona in self.personas.items():
                next_tile, pronunciatio, description = persona.move(
                    self.maze,
                    self.personas,
                    self.personas_tile[persona_name],
                    self.curr_time,
                )
                movements["persona"][persona_name] = {
                    "movement": next_tile,
                    "pronunciatio": pronunciatio,
                    "description": description,
                    "chat": persona.scratch.chat,
                }

            movements["meta"]["curr_time"] = self.curr_time.strftime("%B %d, %Y, %H:%M:%S")
            self._write_json(self.sim_folder / "movement" / f"{self.step}.json", movements)

            self.step += 1
            self.curr_time += datetime.timedelta(seconds=self.sec_per_step)
            self._signal_frontend()

        self.save()

    def _signal_frontend(self) -> None:
        self._write_json(Path(fs_temp_storage) / "curr_sim_code.json", {"sim_code": self.sim_code})
        self._write_json(Path(fs_temp_storage) / "curr_step.json", {"step": self.step})

    @staticmethod
    def _load_json(path: Path):
        with path.open() as handle:
            return json.load(handle)

    @staticmethod
    def _write_json(path: Path, payload) -> None:
        path.parent.mkdir(parents=True, exist_ok=True)
        with path.open("w") as handle:
            json.dump(payload, handle, indent=2)


def main() -> int:
    args = parse_args()
    server = BridgeServer(args.fork, args.sim)
    server.run_steps(args.steps)
    print(
        f"python compatibility engine ran {args.steps} step(s) for simulation {args.sim}; current step={server.step}"
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
