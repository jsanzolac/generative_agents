# Required Changes to Support More Complex Social Dynamics

> Future architecture and scope document. This is not part of the current implementation plan.

---

## 1. Purpose of This Document

This document describes what would need to change in the system to support more complex social dynamics than the ones currently modeled.

The goal is not to propose immediate implementation. The goal is to document:

1. what social limitations the system has today
2. why those limitations exist
3. what structural changes would be required to remove them
4. what impact those changes would have on the data model, cognitive pipeline, resolver, and persistence model

This document is deliberately **out of scope** for the current Go migration plan.

The current plan only covers safe parallelization of the existing behavior, not expansion of the social domain model.

---

## 2. Executive Summary

Today the system models conversation as a **bilateral interaction** between two agents.

That shows up in three places in the current design:

1. conversation state is stored as `chatting_with`, which represents a single counterpart, in `reverie/backend_server/persona/memory_structures/scratch.py`
2. conversation generation operates on `init_persona` and `target_persona`, in `reverie/backend_server/persona/cognitive_modules/converse.py`
3. the Go backend proposal resolves conversations through pair matching, in `codex-go-parallel-backend-proposal.md`

That means the system does **not** currently model, natively:

1. conversations with three or more participants
2. late entry by a third party into an already active conversation
3. partial departure from a group conversation
4. temporary social coalitions
5. multiple simultaneous social interruptions
6. richer social propagation than a 1-to-1 interaction

Supporting those dynamics would require more than “improving the resolver.” It would require changing the domain model itself.

The reason is simple:

**the current system does not have the concept of a multi-participant social session; it only has the concept of a conversational pair.**

---

## 3. Current Scope and What Is Out of Scope

## 3.1 What the Current Plan Does Cover

The current plan covers:

1. freezing world state before parallel cognition
2. letting each agent produce a `TentativeAction`
3. resolving only bilateral conversation conflicts
4. choosing exactly one `FinalAction` per agent
5. committing to `Scratch`
6. preserving the existing frontend contract

In other words:

**the current plan parallelizes and formalizes the existing behavior**

It does not try to expand the system’s social repertoire.

## 3.2 What Is Out of Scope for Now

The following are currently out of scope:

1. group chat
2. open conversations that new participants can join
3. third-party social interruption
4. conversations with observers and silent listeners
5. rumor spreading or multi-hop social propagation within the same step
6. social negotiation involving more than two agents
7. temporary groups or subgroups
8. social conflicts where an interaction does not fully replace the prior action, but only partially modifies it

This document covers those future extensions.

---

## 4. Limitations of the Current Social Model

## 4.1 Conversation Is Represented as a 1-to-1 Relationship

Today the main social state structure is essentially:

1. `chatting_with`
2. `chat`
3. `chatting_with_buffer`
4. `chatting_end_time`

That model encodes a strong assumption:

**an agent is talking to exactly one other person**

That is not an LLM preference. It is a structural constraint in the state model.

## 4.2 The Transcript Assumes Two Participants

The current transcript is a sequential list of turns with the shape:

```text
[[speaker, utterance], [speaker, utterance], ...]
```

That structure could, in theory, hold more than two names, but the pipeline that produces it is not designed that way. The current conversation generator explicitly works with two roles:

1. initiator
2. target

There is no concept of:

1. additional participant
2. listener
3. observer
4. moderator
5. conversational subgroup

## 4.3 The Current Resolver Performs Pair Matching

The new Go proposal introduces an explicit resolver, but that resolver:

1. groups intents by target
2. sorts by priority
3. chooses a valid match
4. produces pairs

It does not construct groups, does not manage incremental joining, and does not maintain active social sessions with multiple members.

## 4.4 The Current Social Event Is Also Bilateral

The committed social action is represented as something like:

```text
(persona_name, "chat with", other_name)
```

That makes the interaction bilateral in all of these places:

1. the event representation
2. the memory representation that follows from it
3. the next-step perception of that event

## 4.5 Reflection Also Assumes a Bilateral Conversation

Post-conversation reflection uses the last chat with `chatting_with`, which assumes:

1. a single counterpart
2. a last conversation that can be identified through that counterpart

That leaves out cases like:

1. reflection on a group discussion
2. different interpretations of the same conversation across multiple participants
3. partial or selective recall of a group interaction

---

## 5. What We Mean by “More Complex Social Dynamics”

For this document, “more complex social dynamics” means the system can model at least some of the following:

1. **Group conversation:** three or more agents speaking within the same session.
2. **Third-party intervention:** an agent enters a conversation that is already in progress.
3. **Uneven participation:** not everyone speaks equally; some observe, some dominate.
4. **Join and leave behavior:** an agent can enter or exit without ending the whole session.
5. **Sub-conversations:** within a larger group, two agents may interact more intensely with each other.
6. **Contextual social attention:** an agent chooses which nearby conversation to listen to or join.
7. **Group persistence:** a group can remain socially active for multiple steps.
8. **Multi-participant social memory:** the memory is no longer “I spoke with X,” but “I was in a conversation with X, Y, and Z.”

Not all of these capabilities need to be implemented at once. But none of them fit cleanly into the current model without redesign.

---

## 6. Core Principle: This Is Not a Resolver Upgrade, It Is a Domain Change

This is the most important point in the document.

It would be a mistake to think:

**“we just need a slightly smarter resolver”**

That is not the case.

The reason is that the current resolver operates on a very simple domain:

1. agent A wants to talk to agent B
2. the system decides whether that pair is accepted

More complex social dynamics require a different domain:

1. an agent may want to join an existing session
2. an agent may create a new session
3. several agents may want to join the same session
4. an agent may belong to a conversation without speaking yet
5. the primary social unit is no longer the pair, but the session

So the real conceptual jump is this:

**the primary social entity must stop being the “conversational pair” and start being the “social session.”**

---

## 7. Change 1: Introduce `ConversationSession`

## 7.1 Current Problem

Today social state lives inside each agent’s individual `Scratch`.

That works for bilateral interaction because it is enough to store:

1. who I am talking to
2. what transcript we have
3. when it ends

But in a group conversation a new requirement appears:

**the conversation itself must exist as a shared entity**

## 7.2 Required New Entity

Something like this would be needed:

```go
type ConversationSession struct {
    ID             string
    Participants   []string
    ActiveSpeakers []string
    Transcript     []Utterance
    Topic          string
    StartedAt      time.Time
    UpdatedAt      time.Time
    EndsAt         time.Time
    State          SessionState
}
```

## 7.3 What This Entity Solves

It allows the system to model:

1. sessions with multiple participants
2. a shared transcript
3. participants joining and leaving
4. duration and session state as first-class properties
5. access and eligibility rules

## 7.4 Implication

Conversation stops being duplicated as isolated state in each agent and becomes a first-class shared object.

That does not eliminate the need for local agent state, but it changes its role:

1. the session lives as a shared object
2. each agent stores a reference to that session

---

## 8. Change 2: Replace `chatting_with` with Session Membership

## 8.1 Current Problem

`chatting_with` stores a single name.

That makes it impossible to model:

1. group chat
2. listening without speaking
3. entering as a third participant
4. belonging to a conversation with multiple members

## 8.2 Required New Local State

Each agent would need to move from something like:

```text
chatting_with: "Klaus"
```

to something more like:

```go
type SocialParticipationState struct {
    ActiveSessionID string
    Role            ParticipationRole
    JoinedAt        time.Time
    LastSpokeAt     time.Time
    AttentionTarget string
}
```

Possible roles:

1. `speaker`
2. `listener`
3. `observer`
4. `joining`
5. `leaving`

## 8.3 What Happens to `chatting_with_buffer`

The current bilateral buffer prevents loops like “A and B immediately talk to each other again.”

In more complex dynamics that concept would need to be redefined.

Possible directions:

1. buffer per agent, as today
2. buffer per group
3. buffer per session or topic
4. hybrid buffer

The exact choice can be made later. The architectural point is that the current meaning of `chatting_with_buffer` is not sufficient anymore.

---

## 9. Change 3: Expand the Social Intent Type

## 9.1 Current Problem

The current model has an implicit or explicit intent of the form:

**“I want to talk to X”**

That is too limited.

## 9.2 Required New Intent Repertoire

We would need to represent intents such as:

1. create a new conversation
2. join an existing conversation
3. invite a third participant
4. observe without speaking
5. leave a conversation
6. respond within an already active session

## 9.3 Possible Structure

```go
type SocialIntentType string

const (
    StartConversation   SocialIntentType = "start_conversation"
    JoinConversation    SocialIntentType = "join_conversation"
    InviteParticipant   SocialIntentType = "invite_participant"
    ObserveConversation SocialIntentType = "observe_conversation"
    LeaveConversation   SocialIntentType = "leave_conversation"
)

type SocialIntent struct {
    PersonaName   string
    Type          SocialIntentType
    TargetAgent   string
    TargetSession string
    Priority      float64
    Context       string
}
```

## 9.4 Result

The planner would stop producing only “talk or not talk” and start producing a richer set of possible social moves.

---

## 10. Change 4: Replace the Pair Resolver with a `SocialSessionResolver`

## 10.1 Current Problem

The current resolver is basically a bilateral matcher.

It works for:

1. A wants to talk to B
2. C also wants to talk to B
3. the system picks one

It does not work for:

1. A and B are talking and C wants to join
2. D wants to observe without speaking
3. E wants to invite F into an already active conversation
4. two nearby sessions might merge

## 10.2 Required New Component

Something like this would be needed:

```go
type SocialSessionResolver interface {
    Resolve(
        snapshot *WorldSnapshot,
        intents []SocialIntent,
        sessions []ConversationSession,
    ) SocialResolution
}
```

## 10.3 What It Would Need to Resolve

A future resolver would need to decide:

1. which new sessions are created
2. which agents join existing sessions
3. which intents are rejected
4. which sessions close
5. which agents become speakers vs listeners
6. whether a session persists, grows, or splits

## 10.4 Important Note

This component should still be **deterministic backend code**, not an LLM.

The LLM would still be used for:

1. generating the agent’s social intent
2. generating conversational content
3. summarizing and interpreting what happened

But system adjudication should remain programmed backend logic.

---

## 11. Change 5: Redesign Conversation Generation

## 11.1 Current Problem

The current conversation generator assumes two participants alternating turns.

That loop does not generalize cleanly to groups.

## 11.2 What Would Be Needed

Conversation generation would need to operate on a session, not on a fixed pair.

At minimum, it would need:

1. a turn policy
2. speaker selection per turn
3. silence or listening as a valid outcome
4. the ability for a new participant to enter
5. session termination control

## 11.3 Possible Model

```go
type UtteranceTurn struct {
    SessionID   string
    Speaker     string
    Audience    []string
    Text        string
    EndsSession bool
}
```

Generation could still be stepwise, but:

1. it would no longer simply alternate between two people
2. it would need to decide who speaks
3. it would need to allow some participants not to speak on every turn

## 11.4 New Product-Technical Decision

We would also have to decide whether a group conversation is generated:

1. fully within a single step
2. or partially and then continued across steps

The second option would be more socially realistic, but much more complex.

---

## 12. Change 6: Redesign Social Memory

## 12.1 Current Problem

Current chat memory fits well with:

1. two participants
2. one transcript
3. a clear relationship between “me” and “the other”

In group settings that is no longer enough.

## 12.2 What New Memory Needs to Capture

A future social memory should be able to store:

1. session ID
2. list of participants
3. the agent’s role in the session
4. full transcript or session summary
5. subtopics
6. perceived intensity or importance
7. highlighted fragments

## 12.3 Possible New Node Type

```go
type SocialMemoryNode struct {
    SessionID      string
    Participants   []string
    PerspectiveOf  string
    Summary        string
    TranscriptRef  string
    Poignancy      int
    CreatedAt      time.Time
}
```

## 12.4 Consequence

Memory would no longer simply be:

**“I talked to Klaus”**

but something like:

**“I was in a conversation with Klaus, Maria, and Tom, where Maria dominated the discussion and I spoke very little.”**

That kind of representation is much more socially expressive, but it requires a new modeling layer.

---

## 13. Change 7: Richer Social Perception

## 13.1 Current Problem

Current perception detects nearby events on tiles and then the agent reacts to a relatively simple social signal.

## 13.2 What Would Be Needed

To support more complex social dynamics, an agent should be able to perceive:

1. an active social session nearby
2. how many participants are present
3. whether the conversation seems open or closed
4. whether someone is looking at them or expecting them to join
5. whether there is a legitimate opportunity to intervene

## 13.3 Implication

The world would no longer only contain events of the form:

```text
(persona, "chat with", other_persona)
```

It would likely also need session-level events or references such as:

```text
(session_id, "conversation_at", arena)
```

or something equivalent.

That implies redesigning how the world represents active sociality.

---

## 14. Change 8: New Commit Rules

## 14.1 Current Problem

The current proposal assumes that each agent ends the step with one `FinalAction`.

That principle can probably remain, but the meaning of that action would change.

## 14.2 What Would Be Needed

Commit would no longer only say:

1. you are talking to X
2. here is your transcript

It would need to say something more like:

1. you belong to session S
2. your role is listener or speaker
3. your schedule was modified by that session
4. your local social state is updated

## 14.3 Likely New Commit Shape

Commit would probably need to split into two layers:

1. commit of shared session state
2. commit of local participation state per agent

That would preserve consistency between:

1. the shared social object
2. each participant’s local scratch state

---

## 15. Change 9: Schedule and Agenda with Partial Interruption

## 15.1 Current Problem

Today a bilateral conversation override replaces the agent’s tentative action and also replaces the associated schedule patch.

That is correct for the current model.

## 15.2 What Changes Under More Complex Social Dynamics

In group interactions or partial interventions, it may no longer be appropriate to fully replace the agent’s plan.

Examples:

1. an agent may briefly stop to listen and then continue working
2. an agent may intervene once and then leave
3. an agent may observe a conversation without fully abandoning their prior agenda

## 15.3 Required Change

The system would need to support:

1. full overrides
2. partial interruptions
3. temporary degradation of an action
4. explicit resumption of the previous task

That means the schedule model would need more flexibility than the current slice-replacement approach.

---

## 16. Change 10: Explicit Support for Multi-Step Social Continuity

## 16.1 Current Problem

The current proposal is sufficient for bilateral conversations that are resolved within a step and then reflected on.

For group dynamics, the socially meaningful unit often lasts across multiple steps.

## 16.2 What Would Be Needed

The system would need to model:

1. persistent active sessions
2. conversation progress across steps
3. participant changes across steps
4. gradual closing of a session

## 16.3 Strong Implication

That creates a new category of persistent state that does not currently exist as a first-class object.

The simulation would move from:

**agents who occasionally talk**

to:

**agents who can participate in persistent social processes**

---

## 17. Change 11: Possible Frontend Impact

## 17.1 What Probably Would Not Be Strictly Required

It would not be strictly necessary to change the frontend immediately in order for the backend to support richer social dynamics.

The backend could begin modeling groups while the frontend still only shows:

1. a conversation emoji
2. a text description
3. a simplified transcript

## 17.2 What Would Likely Be Desirable Later

To make the new behavior legible, the frontend would eventually benefit from showing:

1. conversation groups
2. active participants
3. group-level bubbles or indicators
4. distinction between speaker and listener

This is not a prerequisite for the domain redesign, but it would matter for product clarity.

---

## 18. Impact on the Current Go Proposal

If the system were later extended to support more complex social dynamics, the current Go proposal would be directly affected in these areas:

1. `TalkIntent` would no longer be sufficient
2. `ResolveConversations` would need to become `ResolveSocialSessions`
3. `BuildChatOverrides` would need to become session-state construction
4. `FinalAction` would need to coexist with a shared session commit
5. `WorldSnapshot` would need to include active social sessions
6. `perceive()` would need to read sessions, not only bilateral events
7. `reflect()` would need to interpret group experiences

In other words:

**the current proposal is a strong foundation for the present bilateral model, but it is not yet a sufficient foundation for group-level social behavior.**

---

## 19. Recommended Scope Strategy

The most prudent recommendation is to separate the work into two stages.

## Stage 1

First implement the current architecture proposal:

1. snapshot
2. parallel cognition
3. tentative intents
4. bilateral resolver
5. safe commit

This already creates value because it:

1. improves performance
2. improves architectural clarity
3. removes implicit dependencies on loop order

## Stage 2

Only after that, evaluate a domain extension for advanced social dynamics:

1. social sessions
2. group chat
3. third-party entry
4. participation roles
5. multi-participant social memory

The reason to separate the stages is simple:

**if parallelization and social-domain redesign are mixed into one effort, the risk of ambiguity and regression increases significantly.**

---

## 20. Minimum Questions to Answer Before Starting This Extension

Before beginning a future initiative for more complex social dynamics, the following questions should be answered explicitly:

1. Do we want only group chat, or a broader notion of social session?
2. Should group participation last for a single step or across multiple steps?
3. Can an agent belong to a session without speaking?
4. Should the agenda be fully replaced or only partially interrupted?
5. Do we want open conversations that third parties can freely join?
6. How do we want to store and retrieve memory for a group conversation?
7. What does the frontend need to show for the new behavior to be understandable?

Without these decisions, any implementation would be technically possible but conceptually unstable.

---

## 21. Conclusion

Supporting more complex social dynamics will require more than heuristic tuning.

It will require changing:

1. the social state model
2. the intent structure
3. the resolver
4. conversation generation
5. social memory
6. social perception
7. the commit model

The key conceptual shift is this:

**the system must move from modeling “conversations between pairs” to modeling “shared social sessions.”**

That shift may be valuable, but it should not be mixed into the current implementation plan.

The best sequencing is:

1. first stabilize the parallel architecture for the current bilateral model
2. then, on top of that clearer foundation, design the extension toward more complex social dynamics

That keeps scope controlled and avoids turning an architecture upgrade into a simultaneous redesign of the entire social domain.
