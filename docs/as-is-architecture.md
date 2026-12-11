# Generative Agents: As-Is Architecture

> Architecture documentation for the Stanford generative agents simulation
> Source: Park et al., "Generative Agents: Interactive Simulacra of Human Behavior" (UIST 2023)

---

## Table of Contents

1. [System Overview](#1-system-overview)
2. [Orchestrator (reverie.py)](#2-orchestrator-reveriepy)
3. [Cognitive Pipeline (persona.py)](#3-cognitive-pipeline-personapy)
4. [Module Details](#4-module-details)
   - [4.1 Perceive](#41-perceive)
   - [4.2 Retrieve](#42-retrieve)
   - [4.3 Plan](#43-plan)
   - [4.4 Reflect](#44-reflect)
   - [4.5 Execute](#45-execute)
   - [4.6 Converse](#46-converse)
5. [Memory Structures](#5-memory-structures)
   - [5.1 Associative Memory](#51-associative-memory)
   - [5.2 Spatial Memory](#52-spatial-memory)
   - [5.3 Scratch (Working Memory)](#53-scratch-working-memory)
6. [Inter-Agent Dependencies](#6-inter-agent-dependencies)
7. [LLM Call Catalog](#7-llm-call-catalog)
8. [Bottleneck Analysis](#8-bottleneck-analysis)

---

## 1. System Overview

The simulation consists of two servers communicating through file-based IPC:

```
┌──────────────────────────┐        JSON files        ┌──────────────────────────┐
│   Django Frontend Server │ ◄──────────────────────► │   Python Backend Server  │
│   (environment/)         │                           │   (reverie/)             │
│                          │                           │                          │
│  - Phaser.js game engine │  movement/{step}.json ──► │  - ReverieServer class   │
│  - Tile map rendering    │  ◄── environment/*.json   │  - 25 Persona instances  │
│  - Agent sprite movement │                           │  - Maze world model      │
│  - User observation UI   │  curr_step.json (sync)    │  - Cognitive pipeline    │
└──────────────────────────┘                           └──────────────────────────┘
```

**Frontend** (`environment/frontend_server/`):
- Django app serving a Phaser.js tile-based game
- Reads `movement/{step}.json` to animate agent sprites
- Writes `environment/{step}.json` with current tile positions after animation
- Deletes `curr_step.json` to signal ready for next step

**Backend** (`reverie/backend_server/`):
- Pure Python process with interactive terminal (`open_server()`)
- Manages 25 autonomous Persona instances, each with independent memory and cognition
- Writes `movement/{step}.json` with next-step positions and action descriptions
- Reads `environment/{step}.json` to sync world state

**IPC Protocol** (per step):
1. Backend writes `movement/{step}.json` with nested structure (reverie.py:374-405):
   ```json
   {"persona": {"Name": {"movement": [x,y], "pronunciatio": "emoji",
                          "description": "text", "chat": [...] or null}},
    "meta": {"curr_time": "February 13, 2023, 07:25:30"}}
   ```
   The frontend reads `execute_movement["meta"]["curr_time"]` and `execute_movement["persona"][name]["movement"]` (main_script.html:435-446).
2. Frontend animates agents to new positions
3. Frontend writes `environment/{step}.json` → `{persona_name: {maze: "world:sector:arena:object", x: int, y: int}}`
4. Frontend deletes `curr_step.json` to signal completion
5. Backend detects file deletion, reads environment file, processes next step

**Time Model:**
- `sec_per_step`: Configurable seconds of simulation time per step (default: 10)
- `curr_time`: Python `datetime` incremented by `sec_per_step` each step
- A simulated week = 60,480 steps at 10 sec/step

---

## 2. Orchestrator (reverie.py)

**File:** `reverie/backend_server/reverie.py`

### 2.1 Initialization (`__init__`, lines 42-154)

The `ReverieServer` class initializes by forking from a saved simulation state:

1. Copy base simulation directory to create new fork (lines 46-65)
2. Load global variables: `start_time`, `curr_time`, `sec_per_step`, `step` (lines 67-94)
3. Create `Maze` instance from world data (line 89)
4. Load all `Persona` instances into `self.personas` dict (lines 96-131)
5. Build `self.personas_tile` dict mapping persona name → current (x,y) tile

### 2.2 Main Simulation Loop (`start_server`, lines 279-415)

```python
def start_server(self, int_counter):
    # For int_counter steps:
    while True:
        if int_counter == 0: break

        # PHASE A: Wait for frontend sync
        # Poll until environment/{step}.json exists (lines 318-328)

        # PHASE B: Sync world state from frontend
        # 1. Clean up previous object events on tiles (lines 333-337)
        # 2. Update persona positions in backend tiles (lines 341-353)
        #    - Remove persona events from old tile
        #    - Add persona events to new tile
        # 3. Activate object action events when persona reaches destination (lines 357-368)

        # PHASE C: Sequential cognitive processing (lines 374-390)
        movements = {}
        for persona_name, persona in self.personas.items():
            next_tile, pronunciatio, description = persona.move(
                self.maze, self.personas,
                self.personas_tile[persona_name], self.curr_time)
            movements[persona_name] = {
                "movement": next_tile,
                "pronunciatio": pronunciatio,
                "description": description
            }

        # PHASE D: Write output
        # Write movements to movement/{step}.json (lines 403-405)
        # Increment step, advance curr_time by sec_per_step (lines 409-415)
```

**Critical observation:** Phase C processes all 25 personas **sequentially** in a single-threaded loop. Each `persona.move()` call triggers 2-50+ LLM API calls. This is the primary bottleneck.

### 2.3 Interactive Terminal (`open_server`, lines 418-601)

Provides a REPL for controlling the simulation:
- `run N` — Execute N simulation steps
- `finish` — Save and exit
- `print persona schedule` — Inspect persona's daily plan
- `print tile event` — Query maze tile events

### 2.4 Save/Load

Simulation state is persisted to disk:
- Each persona serializes its memory structures (associative, spatial, scratch) to JSON
- Maze state is implicit in persona tile positions
- Forking copies the entire simulation directory for new experiments

---

## 3. Cognitive Pipeline (persona.py)

**File:** `reverie/backend_server/persona/persona.py`

### 3.1 Persona Class Structure (lines 30-48)

```python
class Persona:
    def __init__(self, name, folder_mem_saved):
        self.name = name
        self.s_mem = MemoryTree(f_s_mem_saved)        # Spatial memory (world tree)
        self.a_mem = AssociativeMemory(f_a_mem_saved)  # Long-term memory (events, thoughts, chats)
        self.scratch = Scratch(scratch_saved)           # Working memory (current state)
```

### 3.2 The `move()` Method (lines 185-231)

This is the core cognitive entry point, called once per step per persona:

```python
def move(self, maze, personas, curr_tile, curr_time):
    # 1. Update current state
    self.scratch.curr_tile = curr_tile

    # 2. Detect new day for long-term planning
    new_day = False
    if not self.scratch.curr_time:
        new_day = "First day"
    elif self.scratch.curr_time.strftime('%A %B %d') != curr_time.strftime('%A %B %d'):
        new_day = "New day"
    self.scratch.curr_time = curr_time

    # 3. Execute cognitive pipeline (strictly sequential)
    perceived = self.perceive(maze)                        # Step 1: Observe environment
    retrieved = self.retrieve(perceived)                   # Step 2: Query memory
    plan = self.plan(maze, personas, new_day, retrieved)   # Step 3: Decide action
    self.reflect()                                         # Step 4: Consolidate memory

    # 4. Convert plan to physical movement
    return self.execute(maze, personas, plan)               # Step 5: Pathfind
```

**Output:** `(next_tile, pronunciatio, description)` tuple
- `next_tile`: (x, y) coordinate for the next step
- `pronunciatio`: emoji string representing the action
- `description`: human-readable action description with location

### 3.3 Pipeline Data Flow

```
              ┌──────────────────────────────────────────────────┐
              │                  persona.move()                   │
              │                                                    │
  maze ──────►│  perceive(maze) ──► List[ConceptNode]             │
              │       │                    │                       │
              │       ▼                    ▼                       │
              │  retrieve(perceived) ──► Dict{event: {events,     │
              │       │                         thoughts}}         │
              │       ▼                    │                       │
  personas ──►│  plan(maze, personas, ◄────┘                      │
              │       new_day, retrieved)                          │
              │       │                                            │
              │       ▼  act_address (str)                        │
              │  reflect()  [side-effect: adds thoughts to a_mem] │
              │       │                                            │
              │       ▼                                            │
  maze ──────►│  execute(maze, personas, plan)                    │──► (tile, emoji, desc)
              │                                                    │
              └──────────────────────────────────────────────────┘
```

---

## 4. Module Details

### 4.1 Perceive

**File:** `reverie/backend_server/persona/cognitive_modules/perceive.py`
**Function:** `perceive(persona, maze)` (lines 25-179)

**Purpose:** Scan the environment and identify new events worth remembering.

**Inputs read:**
- `maze.get_nearby_tiles(curr_tile, vision_r)` — tiles within vision radius
- `persona.scratch.curr_tile`, `vision_r`, `att_bandwidth`, `retention`
- `persona.scratch.act_description`, `act_event`, `chat`

**Outputs written:**
- `persona.s_mem.tree` — updates spatial memory with observed locations
- `persona.a_mem.add_event()` — stores new perceived events
- `persona.scratch.importance_trigger_curr` — decrements by poignancy score
- `persona.scratch.importance_ele_n` — increments element counter

**LLM calls:**
| Function | Purpose | Calls |
|----------|---------|-------|
| `run_gpt_prompt_event_poignancy()` | Score event importance (1-10) | 1 per new event |
| `run_gpt_prompt_chat_poignancy()` | Score chat importance (1-10) | 1 per new chat |
| `get_embedding()` | Embed event description | 1 per new event (cache miss) |

**Typical calls per invocation:** 3-6

**Key logic:**
1. Get nearby tiles within `vision_r` radius (default 4 tiles)
2. Filter events on those tiles, limited by `att_bandwidth` (default 3)
3. Check against `retention` recent events to avoid re-perceiving
4. For each new event: compute poignancy score, generate embedding, store in associative memory
5. Accumulate importance for reflection trigger

**Chat memory entry point (perceive.py:155-172):** When perceive detects the agent's own "chat with" event (i.e., `p_event[0] == persona.name and p_event[1] == "chat with"`), it computes chat poignancy, generates an embedding, and calls `persona.a_mem.add_chat()`. This is the **sole entry point** for chat memories into associative memory — conversations are not stored during generation (converse.py) or during plan's `_chat_react()`. This matters for any migration: adding chat to memory at a different point would create duplicates.

---

### 4.2 Retrieve

**File:** `reverie/backend_server/persona/cognitive_modules/retrieve.py`
**Functions:** `retrieve(persona, perceived)` (lines 16-46), `new_retrieve(persona, focal_points, n_count=30)` (lines 199-271)

**Purpose:** Query associative memory for context relevant to perceived events.

**Inputs read:**
- `persona.a_mem.seq_event`, `seq_thought` — all stored memories
- `persona.a_mem.embeddings` — cached embedding vectors
- `persona.scratch.recency_w`, `relevance_w`, `importance_w` — scoring weights
- `persona.scratch.recency_decay` — exponential decay factor (default 0.99)

**Outputs written:**
- `node.last_accessed` — updates access timestamp on retrieved nodes

**LLM calls:**
| Function | Purpose | Calls |
|----------|---------|-------|
| `get_embedding()` | Embed focal point query | 1 per focal point |

**Typical calls per invocation:** 0 (retrieve) or 3-10 embeddings (new_retrieve)

**Scoring formula (three components):**
```
score = recency_w * recency + relevance_w * relevance + importance_w * importance

recency    = decay^(hours_since_last_access)   # exponential decay
relevance  = cosine_sim(event_embedding, focal_point_embedding)
importance = node.poignancy / 10               # normalized 0-1
```

Default weights: `[recency_w=1, relevance_w=1, importance_w=1]`
Top `n_count` (default 30) nodes returned per focal point.

**Helper functions:**
- `cos_sim()` — cosine similarity between embedding vectors
- `normalize_dict_floats()` — min-max normalization
- `top_highest_x_values()` — top-k selection
- `extract_recency()`, `extract_importance()`, `extract_relevance()` — individual scoring components

---

### 4.3 Plan

**File:** `reverie/backend_server/persona/cognitive_modules/plan.py`
**Function:** `plan(persona, maze, personas, new_day, retrieved)` (lines 931-1007)

**Purpose:** Decide what the agent does next. This is the most complex module with three distinct code paths.

**Inputs read:**
- `persona.scratch.f_daily_schedule` — current daily plan
- `persona.scratch.curr_time`, `act_check_finished()` — timing
- `persona.scratch.chatting_with`, `chatting_with_buffer` — chat state
- `persona.s_mem` — accessible locations
- `personas` dict — **reads other agents' scratch state** (for `decide_to_talk`)

**Outputs written:**
- `persona.scratch.f_daily_schedule` — updated schedule
- `persona.scratch.add_new_action()` — sets act_address, act_description, act_event, act_duration, etc.
- `persona.scratch.chatting_with`, `chat`, `chatting_end_time` — chat initiation
- `persona.a_mem.add_thought()` — stores plan as thought

**Code paths:**

#### Path 1: Long-term Planning (new_day = "First day" or "New day")
Called once per simulated day to generate the full daily schedule.

| Function | Purpose | Calls |
|----------|---------|-------|
| `run_gpt_prompt_wake_up_hour()` | Determine wake-up time | 1 |
| `run_gpt_prompt_daily_plan()` | Generate high-level daily plan | 1 |
| `run_gpt_prompt_generate_hourly_schedule()` | Decompose into hourly blocks | 3 |
| `get_embedding()` | Embed plan thought | 1 |

**Calls:** ~5-6

#### Path 2: Action Determination (current action finished)
Determines the next specific action from the daily schedule.

| Function | Purpose | Calls |
|----------|---------|-------|
| `run_gpt_prompt_task_decomp()` | Decompose schedule block into sub-tasks | 1-2 |
| `run_gpt_prompt_action_sector()` | Choose sector (e.g., "double studio") | 1 |
| `run_gpt_prompt_action_arena()` | Choose arena (e.g., "bedroom 1") | 1 |
| `run_gpt_prompt_action_game_object()` | Choose object (e.g., "bed") | 1 |
| `run_gpt_prompt_pronunciatio()` | Generate emoji | 1 |
| `run_gpt_prompt_event_triple()` | Generate (subject, predicate, object) | 1 |
| `run_gpt_prompt_act_obj_desc()` | Describe object state | 1 |
| `run_gpt_prompt_act_obj_event_triple()` | Object event triple | 1 |

**Calls:** ~8-10

#### Path 3: Reaction Planning (perceived events from other agents)
Decides whether to react to nearby agents or events.

**Sub-functions:**
- `_should_react()` (lines 699-803): Evaluates whether to initiate interaction
  - `lets_talk()` — checks sleeping, time, existing chat, buffer cooldown
  - `lets_react()` — checks location proximity
- `_chat_react()` (lines 849-904): Initiates conversation
- `_wait_react()` (lines 907-928): Sets waiting state

| Function | Purpose | Calls |
|----------|---------|-------|
| `run_gpt_prompt_decide_to_talk()` | Should I talk to this agent? | 1 |
| `run_gpt_prompt_decide_to_react()` | What reaction type? | 1 |
| `run_gpt_prompt_new_decomp_schedule()` | Reschedule for reaction | 1 |
| `agent_chat_v2()` | Full conversation (see Converse) | 10-28 |

**Calls:** 2-30+ (varies dramatically with conversation)

**Typical total per invocation:** 10-15 LLM calls (no conversation) or 20-40+ (with conversation)

---

### 4.4 Reflect

**File:** `reverie/backend_server/persona/cognitive_modules/reflect.py`
**Function:** `reflect(persona)` (lines 172-245)

**Purpose:** Consolidate memories into higher-level insights. Triggered when accumulated importance exceeds threshold.

**Inputs read:**
- `persona.scratch.importance_trigger_curr`, `importance_trigger_max` — trigger condition
- `persona.a_mem.seq_event`, `seq_thought` — recent memories
- `persona.scratch.importance_ele_n` — element count for focal point selection
- `persona.scratch.chat`, `chatting_with`, `chatting_end_time` — post-chat reflection

**Outputs written:**
- `persona.a_mem.add_thought()` — stores reflection insights
- `persona.scratch.importance_trigger_curr` — reset to max
- `persona.scratch.importance_ele_n` — reset to 0

**Trigger condition:** `importance_trigger_curr <= 0` (decremented by poignancy scores during perceive)

**Two reflection paths:**

#### Path A: Standard Reflection (importance threshold crossed)

| Function | Purpose | Calls |
|----------|---------|-------|
| `run_gpt_prompt_focal_pt()` | Identify 3 focal points from recent events | 1 |
| `new_retrieve()` | Retrieve memories per focal point | 3 embeddings |
| `run_gpt_prompt_insight_and_guidance()` | Generate insights with evidence | 3 |
| `run_gpt_prompt_event_triple()` | Convert insights to SPO triples | 3 |
| `get_embedding()` | Embed each insight | 3 |

**Calls:** ~13

#### Path B: Post-Chat Reflection (conversation just ended)

| Function | Purpose | Calls |
|----------|---------|-------|
| `run_gpt_prompt_planning_thought_on_convo()` | Planning thought from conversation | 1 |
| `run_gpt_prompt_memo_on_convo()` | Memory note from conversation | 1 |
| `run_gpt_prompt_event_triple()` | Convert to SPO triples | 2 |
| `get_embedding()` | Embed thoughts | 2 |

**Calls:** ~6

**Typical calls per invocation:** 0 (no trigger) or 10-13 (triggered)

---

### 4.5 Execute

**File:** `reverie/backend_server/persona/cognitive_modules/execute.py`
**Function:** `execute(persona, maze, personas, plan)` (lines 15-176)

**Purpose:** Convert the plan (action address string) into physical tile movement using A* pathfinding.

**Inputs read:**
- `persona.scratch.curr_tile`, `act_path_set`, `planned_path`
- `maze.collision_maze`, `maze.address_tiles`, `maze.access_tile()`
- `personas[name].scratch.curr_tile` — other agents' positions (for `<persona>` plans)

**Outputs written:**
- `persona.scratch.planned_path` — computed path
- `persona.scratch.act_path_set` — path validity flag

**LLM calls:** **None.** This module is pure computation (A* pathfinding).

**Plan format branching:**
1. `<persona>` — Target another agent's tile (midpoint strategy for long paths)
2. `<waiting>` — Wait at specified (x, y) coordinates
3. `<random>` — Random tile within action's address area
4. Default — Pathfind to action address tiles

**Key behaviors:**
- Samples up to 4 candidate tiles from `maze.address_tiles[plan]`
- Avoids tiles occupied by other personas when possible
- Finds shortest path among candidates via A*
- Returns one step along the planned path per call

---

### 4.6 Converse

**File:** `reverie/backend_server/persona/cognitive_modules/converse.py`
**Function:** `agent_chat_v2(maze, init_persona, target_persona)` (lines 126-179)

**Purpose:** Generate a multi-turn conversation between two agents. Called from `plan._chat_react()`.

**Inputs read:**
- Both personas' names, current actions, memory
- `new_retrieve()` results for both personas (context-dependent queries)

**Outputs written:**
- `curr_chat` list — `[[speaker_name, utterance], ...]`
- Both personas' memory updated via the calling plan module

**LLM calls:**

| Function | Purpose | Calls |
|----------|---------|-------|
| `run_gpt_prompt_agent_chat_summarize_relationship()` | Summarize relationship context | 2 (one per persona) |
| `run_gpt_prompt_agent_chat_summarize_ideas()` | Summarize discussion ideas | 1 |
| `run_gpt_prompt_generate_iterative_chat_utt()` | Generate each utterance | 4-16 (max 8 turns) |
| `new_retrieve()` | Memory retrieval per turn | 4-16 embeddings |

**Typical calls per conversation:** 13-27

**Conversation protocol:**
1. Summarize relationship between the two personas
2. Summarize ideas each persona wants to discuss
3. Loop for max 8 turns (alternating speakers):
   - Retrieve relevant memories for current speaker based on chat so far
   - Generate utterance
   - Check for conversation end signal
4. Return full chat transcript

**Atomicity:** Both agents participate in the same conversation object. This is a critical constraint for parallelization — conversations must be generated sequentially and atomically for both participants.

---

## 5. Memory Structures

### 5.1 Associative Memory

**File:** `reverie/backend_server/persona/memory_structures/associative_memory.py`

The long-term memory store for each agent, containing all perceived events, generated thoughts, and conversation records.

#### ConceptNode (lines 19-47)

Each memory is stored as a `ConceptNode`:

```python
class ConceptNode:
    node_id: str              # Unique identifier
    node_count: int           # Sequential counter
    type_count: int           # Counter within type
    type: str                 # "event", "thought", or "chat"
    depth: int                # 0 for events/chats, 1+ for thoughts
    created: datetime         # When memory was created
    expiration: datetime      # When memory expires (optional)
    last_accessed: datetime   # Updated on retrieval
    subject: str              # SPO triple: subject
    predicate: str            # SPO triple: predicate
    object: str               # SPO triple: object
    description: str          # Human-readable text
    embedding_key: str        # Key into embeddings dict
    poignancy: int            # Importance score (1-10)
    keywords: set             # Associated keywords
    filling: list             # References to supporting nodes (evidence)
```

#### AssociativeMemory Class (lines 50-333)

**Core data structures:**
- `id_to_node` — Dict: node_id → ConceptNode
- `seq_event`, `seq_thought`, `seq_chat` — Lists of nodes in chronological order
- `kw_to_event`, `kw_to_thought`, `kw_to_chat` — Keyword → node list indices
- `kw_strength_event`, `kw_strength_thought` — Keyword frequency counters (used to trigger reflection)
- `embeddings` — Dict loaded from JSON: embedding_key → vector (cached to disk)

**Key methods:**
- `add_event(created, expiration, s, p, o, description, keywords, poignancy, embedding_pair, filling)` — Store perceived event
- `add_thought(...)` — Store generated thought (depth = 1 + max(filling depths))
- `add_chat(...)` — Store conversation record (depth = 0)
- `retrieve_relevant_events(s, p, o)` — Keyword-based event lookup
- `retrieve_relevant_thoughts(s, p, o)` — Keyword-based thought lookup
- `get_last_chat(target_name)` — Most recent chat with a specific persona
- `save()` — Serialize to JSON files (nodes.json, embeddings.json, kw_strength.json)

---

### 5.2 Spatial Memory

**File:** `reverie/backend_server/persona/memory_structures/spatial_memory.py`

A static tree representing the agent's knowledge of the world's physical layout.

#### MemoryTree Class (lines 15-108)

**Data structure:** Nested dict following hierarchical addressing:
```python
tree = {
    "the Ville": {                          # world
        "Hobbs Cafe": {                      # sector
            "cafe": ["espresso machine",     # arena: [game_objects]
                     "counter", "tables"],
            "kitchen": ["stove", "fridge"]
        },
        "artist's co-living space": {
            "bedroom 1": ["bed", "desk"],
            ...
        }
    }
}
```

**Address format:** `"world:sector:arena:game_object"` — colon-separated path

**Key methods:**
- `get_str_accessible_sectors(curr_world)` → `"Hobbs Cafe, artist's co-living space, ..."`
- `get_str_accessible_sector_arenas(sector)` → `"cafe, kitchen, ..."`
- `get_str_accessible_arena_game_objects(arena)` → `"espresso machine, counter, ..."`

These methods are called by `plan.py` to provide the LLM with valid location options when determining where an action takes place.

---

### 5.3 Scratch (Working Memory)

**File:** `reverie/backend_server/persona/memory_structures/scratch.py`

Per-agent mutable state holding current action, identity, and cognitive parameters. This is the most frequently read/written structure and is **read by other agents** during planning.

#### Key Fields (organized by category)

**Perception Hyperparameters:**
| Field | Default | Purpose |
|-------|---------|---------|
| `vision_r` | 4 | Tile radius for perceiving events |
| `att_bandwidth` | 3 | Max events processed per step |
| `retention` | 5 | Recent events to avoid re-perceiving |

**Identity (stable across simulation):**
| Field | Purpose |
|-------|---------|
| `name`, `first_name`, `last_name` | Agent identity |
| `age` | Agent age |
| `innate` | Core personality traits (L0) |
| `learned` | Acquired knowledge (L1) |
| `currently` | Current behavioral description (L2) |
| `lifestyle` | Lifestyle description |
| `living_area` | Primary residential location |

**Scheduling:**
| Field | Purpose |
|-------|---------|
| `daily_req` | List of daily goals/requirements |
| `f_daily_schedule` | Decomposed action sequence: `[[task, duration_min], ...]` |
| `f_daily_schedule_hourly_org` | Original non-decomposed hourly schedule |

**Current Action State:**
| Field | Purpose |
|-------|---------|
| `act_address` | Location: `"world:sector:arena:object"` |
| `act_start_time` | Action start datetime |
| `act_duration` | Duration in minutes |
| `act_description` | Human-readable description |
| `act_pronunciatio` | Emoji representation |
| `act_event` | (subject, predicate, object) triple |
| `act_obj_description` | Object state description |
| `act_obj_event` | Object event triple |

**Chat State (read by other agents):**
| Field | Purpose |
|-------|---------|
| `chatting_with` | Partner name (str or None) |
| `chat` | List of `[speaker, utterance]` pairs |
| `chatting_with_buffer` | Dict tracking recent interactions (cooldown) |
| `chatting_end_time` | When current chat ends |

**Navigation:**
| Field | Purpose |
|-------|---------|
| `curr_tile` | Current (x, y) position |
| `act_path_set` | Boolean: is path computed? |
| `planned_path` | List of (x, y) waypoints |

**Reflection Trigger:**
| Field | Default | Purpose |
|-------|---------|---------|
| `importance_trigger_max` | 150 | Threshold for reflection |
| `importance_trigger_curr` | 150 | Decremented by poignancy scores |
| `importance_ele_n` | 0 | Count of important elements since last reflection |

**Scoring Weights:**
| Field | Default | Purpose |
|-------|---------|---------|
| `recency_w` | 1 | Weight for recency in retrieval |
| `relevance_w` | 1 | Weight for relevance in retrieval |
| `importance_w` | 1 | Weight for importance in retrieval |
| `recency_decay` | 0.99 | Exponential decay factor |

**Key methods:**
- `add_new_action(...)` — Sets all action fields, resets `act_path_set = False`
- `act_check_finished()` — Returns True if `curr_time >= act_start_time + act_duration`
- `get_f_daily_schedule_index(advance)` — Current index in decomposed schedule
- `get_str_iss()` — Returns formatted identity summary string for LLM prompts

---

## 6. Inter-Agent Dependencies

These are the shared-state dependencies that constrain parallelization:

### 6.1 Maze Events (Shared Mutable State)

**What:** `maze.tiles[y][x]["events"]` — set of event tuples on each tile
**Writers:** `reverie.py` (adds/removes persona events during position sync)
**Readers:** `perceive.py` (scans nearby tiles for events)
**Constraint:** Position updates and event additions must complete before perception begins

### 6.2 Conversation Atomicity

**What:** `agent_chat_v2()` generates a conversation involving two agents simultaneously
**Writers:** Both personas' chat histories are updated
**Constraint:** Both agents must participate in the same conversation object; the conversation cannot be generated independently. One agent initiates (`_chat_react`), and the other's state is read and modified during the conversation.

### 6.3 `chatting_with` / `chatting_with_buffer` Flags

**What:** `persona.scratch.chatting_with` indicates current conversation partner
**Writers:** `plan._chat_react()` sets it on both personas
**Readers:** `plan._should_react()` → `lets_talk()` checks if target is already chatting (line 732-734)
**Constraint:** If Agent A decides to talk to Agent B, Agent B's `chatting_with` flag is checked. If A and C both try to talk to B simultaneously, this creates a race condition.

### 6.4 Decision-to-Talk (Cross-Agent State Reads)

**What:** `run_gpt_prompt_decide_to_talk()` reads the target persona's current action description
**Reader:** `plan.py` line 740: reads `target_persona.scratch.act_description`
**Constraint:** The LLM prompt includes the other agent's current activity. If agents are processed in parallel, the observed state may be stale (from the previous step rather than current step).

### 6.5 Execute Pathfinding (Cross-Agent Position Reads)

**What:** `execute.py` reads other agents' positions to avoid tile overlap
**Reader:** Line 127: `maze.access_tile(i)["events"]` checks for persona events
**Reader:** Line 50: `personas[name].scratch.curr_tile` for `<persona>` targeting
**Constraint:** If agents are pathfinding in parallel, they may plan paths that collide. This is a soft constraint — the original code already accepts occasional overlap.

### 6.6 Chat State Lifecycle (Per-Agent Maintenance)

**What:** At the end of every `plan()` call (plan.py:991-1005), chat-related state is cleaned up:
- If `act_event[1] != "chat with"`: clears `chatting_with`, `chat`, `chatting_end_time`
- For every entry in `chatting_with_buffer`: decrements the cooldown counter (except the current chat partner)

**Writer:** `plan()` (end of function, plan.py:991-1005)
**Readers:** `plan._should_react()` → `lets_talk()` checks `chatting_with` and `chatting_with_buffer`
**Constraint:** This maintenance runs once per step per agent. In a parallel backend, it must be relocated to a sequential phase (either at the end of planning or the start of the next step) to avoid races on buffer decrement.

### Dependency Summary Matrix

| Dependency | Shared Resource | Read By | Written By | Parallelization Impact |
|------------|----------------|---------|-----------|----------------------|
| Maze events | `tiles[y][x]["events"]` | perceive | reverie (orchestrator) | Must freeze before perception |
| Conversations | Chat history | plan, converse | plan._chat_react | Must be sequential for pairs |
| Chat flags | `scratch.chatting_with` | plan._should_react | plan._chat_react | Race condition if parallel |
| Target state | `scratch.act_description` | plan.decide_to_talk | plan._determine_action | Stale reads acceptable |
| Tile overlap | `scratch.curr_tile` | execute | execute | Soft constraint, overlap OK |
| Chat lifecycle | `chatting_with_buffer` | plan.lets_talk | plan (end-of-step cleanup) | Must run sequentially per step |

---

## 7. LLM Call Catalog

Complete inventory of all prompt functions in `run_gpt_prompt.py` (2821+ lines):

### Planning Prompts

| # | Function | Line | Model | Called By | Purpose |
|---|----------|------|-------|-----------|---------|
| 1 | `run_gpt_prompt_wake_up_hour()` | 39 | gpt-3.5-turbo | plan (new day) | Determine wake-up time |
| 2 | `run_gpt_prompt_daily_plan()` | 87 | gpt-3.5-turbo | plan (new day) | Generate daily goals |
| 3 | `run_gpt_prompt_generate_hourly_schedule()` | 161 | gpt-3.5-turbo | plan (new day) | Hourly schedule blocks (×3) |
| 4 | `run_gpt_prompt_task_decomp()` | 297 | gpt-3.5-turbo | plan | Decompose tasks into sub-actions |
| 5 | `run_gpt_prompt_new_decomp_schedule()` | 1090 | gpt-3.5-turbo | plan | Reschedule after reaction |

### Action Location Prompts

| # | Function | Line | Model | Called By | Purpose |
|---|----------|------|-------|-----------|---------|
| 6 | `run_gpt_prompt_action_sector()` | 493 | gpt-3.5-turbo | plan | Choose sector |
| 7 | `run_gpt_prompt_action_arena()` | 631 | gpt-3.5-turbo | plan | Choose arena in sector |
| 8 | `run_gpt_prompt_action_game_object()` | 726 | gpt-3.5-turbo | plan | Choose object in arena |

### Action Description Prompts

| # | Function | Line | Model | Called By | Purpose |
|---|----------|------|-------|-----------|---------|
| 9 | `run_gpt_prompt_pronunciatio()` | 785 | gpt-3.5-turbo | plan | Generate emoji |
| 10 | `run_gpt_prompt_event_triple()` | 876 | gpt-3.5-turbo | plan, reflect | (subject, predicate, object) |
| 11 | `run_gpt_prompt_act_obj_desc()` | 965 | gpt-3.5-turbo | plan | Object state description |
| 12 | `run_gpt_prompt_act_obj_event_triple()` | 1045 | gpt-3.5-turbo | plan | Object event triple |

### Social Decision Prompts

| # | Function | Line | Model | Called By | Purpose |
|---|----------|------|-------|-----------|---------|
| 13 | `run_gpt_prompt_decide_to_talk()` | 1244 | gpt-3.5-turbo | plan | Initiate conversation? |
| 14 | `run_gpt_prompt_decide_to_react()` | 1344 | gpt-3.5-turbo | plan | Reaction type |
| 15 | `run_gpt_prompt_create_conversation()` | 1455 | gpt-3.5-turbo | converse (v1) | Batch conversation |
| 16 | `run_gpt_prompt_summarize_conversation()` | 1591 | gpt-3.5-turbo | converse | Summarize chat |

### Conversation Prompts

| # | Function | Line | Model | Called By | Purpose |
|---|----------|------|-------|-----------|---------|
| 17 | `run_gpt_prompt_agent_chat_summarize_ideas()` | 2196 | gpt-3.5-turbo | converse | Summarize discussion ideas |
| 18 | `run_gpt_prompt_agent_chat_summarize_relationship()` | 2265 | gpt-3.5-turbo | converse | Summarize agent relationship |
| 19 | `run_gpt_prompt_agent_chat()` | 2333 | gpt-3.5-turbo | converse (v1) | Full conversation exchange |
| 20 | `run_gpt_prompt_generate_next_convo_line()` | 2540 | gpt-3.5-turbo | converse | Next utterance |
| 21 | `run_gpt_generate_iterative_chat_utt()` | 2821 | gpt-3.5-turbo | converse (v2) | Iterative utterance |
| 22 | `run_gpt_prompt_generate_whisper_inner_thought()` | 2618 | gpt-3.5-turbo | converse | Inner monologue |

### Memory & Reflection Prompts

| # | Function | Line | Model | Called By | Purpose |
|---|----------|------|-------|-----------|---------|
| 23 | `run_gpt_prompt_event_poignancy()` | 1845 | gpt-3.5-turbo | perceive | Score event importance |
| 24 | `run_gpt_prompt_thought_poignancy()` | 1918 | gpt-3.5-turbo | reflect | Score thought importance |
| 25 | `run_gpt_prompt_chat_poignancy()` | 1989 | gpt-3.5-turbo | perceive | Score chat importance |
| 26 | `run_gpt_prompt_focal_pt()` | 2064 | gpt-3.5-turbo | reflect | Identify reflection focal points |
| 27 | `run_gpt_prompt_insight_and_guidance()` | 2142 | gpt-3.5-turbo | reflect | Generate insights from memories |
| 28 | `run_gpt_prompt_extract_keywords()` | 1665 | gpt-3.5-turbo | various | Extract keywords |
| 29 | `run_gpt_prompt_keyword_to_thoughts()` | 1725 | gpt-3.5-turbo | various | Thoughts from keywords |
| 30 | `run_gpt_prompt_convo_to_thoughts()` | 1769 | gpt-3.5-turbo | reflect | Thoughts from conversation |
| 31 | `run_gpt_prompt_planning_thought_on_convo()` | 2655 | gpt-3.5-turbo | reflect | Post-chat planning thought |
| 32 | `run_gpt_prompt_memo_on_convo()` | 2692 | gpt-3.5-turbo | reflect | Post-chat memory note |
| 33 | `run_gpt_prompt_summarize_ideas()` | 2474 | gpt-3.5-turbo | converse | Summarize ideas |
| 34 | `run_gpt_generate_safety_score()` | 2759 | gpt-3.5-turbo | converse | Safety check |

### Embedding Functions

| # | Function | File | Model | Purpose |
|---|----------|------|-------|---------|
| 35 | `get_embedding()` | gpt_structure.py:276 | text-embedding-ada-002 | Generate embedding vector |

### API Wrapper Functions (gpt_structure.py)

| Function | Line | Model | Retry | Purpose |
|----------|------|-------|-------|---------|
| `ChatGPT_single_request()` | 19 | gpt-3.5-turbo | None | Simple single request |
| `GPT4_request()` | 33 | gpt-4 | None | GPT-4 single request |
| `ChatGPT_request()` | 59 | gpt-3.5-turbo | None | ChatGPT single request |
| `GPT4_safe_generate_response()` | 84 | gpt-4 | 3 | GPT-4 with JSON validation |
| `ChatGPT_safe_generate_response()` | 123 | gpt-3.5-turbo | 3 | ChatGPT with JSON validation |
| `GPT_request()` | 197 | gpt-3.5-turbo | None | Parameterized request |
| `safe_generate_response()` | 255 | gpt-3.5-turbo | 5 | Parameterized with validation |

---

## 8. Bottleneck Analysis

### 8.1 Where Time Is Spent

For a typical simulation step with 25 agents:

```
Step duration breakdown (estimated):
┌─────────────────────────────────────────────────────────┐
│ Orchestrator sync (file I/O, tile updates)    ~0.1s     │
│                                                          │
│ Agent 1:  perceive → retrieve → plan → reflect → exec   │
│           [3-6]      [0-10]    [10-40]  [0-13]    [0]   │
│           ────────────── ~5-30s per agent ──────────     │
│                                                          │
│ Agent 2:  (same pipeline, waits for Agent 1)             │
│ Agent 3:  (same pipeline, waits for Agent 2)             │
│ ...                                                      │
│ Agent 25: (same pipeline, waits for Agent 24)            │
│                                                          │
│ Movement file write                           ~0.01s     │
└─────────────────────────────────────────────────────────┘

Total: 25 agents × ~5-30s = ~125-750s per step (sequential)
```

### 8.2 LLM Call Distribution Per Step

| Scenario | LLM Calls/Agent | ×25 Agents | Estimated Time |
|----------|----------------|------------|----------------|
| Normal step (no reaction) | ~15 | 375 | ~375s |
| Step with conversations (2-3 pairs) | ~20 avg | 500 | ~500s |
| New day (daily planning) | ~25 | 625 | ~625s |
| Reflection trigger + conversation | ~40 | 1000 | ~1000s |

### 8.3 What Blocks What

```
Sequential dependency chain:

  ┌──────────┐    ┌──────────┐    ┌──────────┐    ┌──────────┐    ┌──────────┐
  │ perceive │───►│ retrieve │───►│   plan   │───►│ reflect  │───►│ execute  │
  │          │    │          │    │          │    │          │    │          │
  │ Reads:   │    │ Reads:   │    │ Reads:   │    │ Reads:   │    │ Reads:   │
  │ maze     │    │ own mem  │    │ other    │    │ own mem  │    │ maze     │
  │ events   │    │ only     │    │ agents'  │    │ only     │    │ collision│
  │          │    │          │    │ scratch  │    │          │    │          │
  │ Writes:  │    │ Writes:  │    │ Writes:  │    │ Writes:  │    │ Writes:  │
  │ own mem  │    │ timestamps│   │ own      │    │ own mem  │    │ own path │
  │ own      │    │ only     │    │ scratch  │    │ only     │    │ only     │
  │ scratch  │    │          │    │ + OTHER  │    │          │    │          │
  └──────────┘    └──────────┘    │ agent's  │    └──────────┘    └──────────┘
                                  │ chat     │
                                  └──────────┘
```

**The critical bottleneck is `plan`**: it's the only module that reads AND writes another agent's state (during conversation initiation). All other modules operate on the agent's own memory.

### 8.4 Parallelization Opportunities

| Component | Can Parallelize? | Constraint |
|-----------|-----------------|------------|
| perceive (across agents) | Yes, with frozen maze | Must snapshot maze events first |
| retrieve (across agents) | Yes | Reads only own memory |
| plan (across agents) | Partially | Cross-agent reads for decide_to_talk; conversations are atomic |
| reflect (across agents) | Yes | Writes only own memory |
| execute (across agents) | Yes (soft constraint) | Tile overlap is acceptable |
| LLM API calls (within agent) | Yes (within plan) | Some calls depend on prior outputs |
| Embedding computation | Yes | Embarrassingly parallel |

### 8.5 Theoretical Speedup

With a 3-phase parallel architecture:
- **Phase 1** (sequential): Freeze maze state → ~0.1s
- **Phase 2** (parallel): All 25 agents run perceive/retrieve/plan/reflect concurrently → ~5-30s (wall clock of slowest agent)
- **Phase 3** (sequential): Resolve conversations, execute movements → ~2-10s

**Expected:** ~12-25× speedup on LLM-bound steps (from ~125-750s to ~10-40s per step)
