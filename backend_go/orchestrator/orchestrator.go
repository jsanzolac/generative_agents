package orchestrator

import (
	"fmt"
	"sort"
	"time"

	"generative_agents/backend_go/model"
	"generative_agents/backend_go/persona"
)

type Orchestrator struct {
	Personas map[string]*persona.Persona
}

func New(personas map[string]*persona.Persona) *Orchestrator {
	return &Orchestrator{Personas: personas}
}

type intentWithSource struct {
	Initiator string
	Intent    model.TalkIntent
}

func (o *Orchestrator) ResolveConversations(snapshot *model.WorldSnapshot, tentatives []model.TentativeAction) []model.ConversationPair {
	intentsByTarget := make(map[string][]intentWithSource)
	for _, tentative := range tentatives {
		if tentative.TalkIntent == nil {
			continue
		}
		if tentative.PersonaName == tentative.TalkIntent.TargetName {
			continue
		}

		target := tentative.TalkIntent.TargetName
		intentsByTarget[target] = append(intentsByTarget[target], intentWithSource{
			Initiator: tentative.PersonaName,
			Intent:    *tentative.TalkIntent,
		})
	}

	targets := make([]string, 0, len(intentsByTarget))
	for target := range intentsByTarget {
		targets = append(targets, target)
	}
	sort.Strings(targets)

	claimed := map[string]bool{}
	pairs := make([]model.ConversationPair, 0)
	for _, target := range targets {
		targetState, ok := snapshot.Agents[target]
		if ok && targetState.ChattingWith != "" {
			continue
		}
		if claimed[target] {
			continue
		}

		intents := intentsByTarget[target]
		sort.Slice(intents, func(i, j int) bool {
			if intents[i].Intent.Priority == intents[j].Intent.Priority {
				return intents[i].Initiator < intents[j].Initiator
			}
			return intents[i].Intent.Priority > intents[j].Intent.Priority
		})

		for _, intent := range intents {
			if claimed[intent.Initiator] {
				continue
			}

			pairs = append(pairs, model.ConversationPair{
				Initiator: intent.Initiator,
				Target:    target,
				Context:   intent.Intent.Context,
			})
			claimed[intent.Initiator] = true
			claimed[target] = true
			break
		}
	}

	return pairs
}

func (o *Orchestrator) ChooseFinalActions(tentatives []model.TentativeAction, overrides map[string]model.FinalAction) []model.FinalAction {
	finals := make([]model.FinalAction, 0, len(tentatives))
	for _, tentative := range tentatives {
		if override, ok := overrides[tentative.PersonaName]; ok {
			finals = append(finals, override)
			continue
		}

		finals = append(finals, model.FinalAction{
			PersonaName:   tentative.PersonaName,
			Action:        tentative.Action,
			SchedulePatch: tentative.SchedulePatch,
		})
	}
	return finals
}

func (o *Orchestrator) BuildChatOverrides(
	snapshot *model.WorldSnapshot,
	pairs []model.ConversationPair,
) map[string]model.FinalAction {
	overrides := make(map[string]model.FinalAction, len(pairs)*2)
	for _, pair := range pairs {
		initiatorPersona, initOK := o.Personas[pair.Initiator]
		targetPersona, targetOK := o.Personas[pair.Target]
		if !initOK || !targetOK {
			continue
		}

		result := initiatorPersona.GenerateConversation(targetPersona, pair.Context)
		initiatorSummary := result.Summary
		targetSummary := targetPersona.CounterpartConversationSummary(pair.Initiator, result.Topic, result.Chat)

		initiatorPatch := o.schedulePatchForConversation(pair.Initiator, initiatorSummary)
		targetPatch := o.schedulePatchForConversation(pair.Target, targetSummary)

		overrides[pair.Initiator] = BuildChatFinalAction(
			pair.Initiator,
			pair.Target,
			initiatorSummary,
			result.Chat,
			result.Duration,
			initiatorPatch,
			snapshot.CurrTime,
		)
		overrides[pair.Target] = BuildChatFinalAction(
			pair.Target,
			pair.Initiator,
			targetSummary,
			result.Chat,
			result.Duration,
			targetPatch,
			snapshot.CurrTime,
		)
	}

	return overrides
}

func (o *Orchestrator) CommitFinalActions(finals []model.FinalAction) error {
	for _, final := range finals {
		persona, ok := o.Personas[final.PersonaName]
		if !ok {
			return fmt.Errorf("commit final action: unknown persona %q", final.PersonaName)
		}
		persona.Scratch.ApplyFinalAction(final)
	}
	return nil
}

func (o *Orchestrator) CleanupNonChatAgents() {
	for _, persona := range o.Personas {
		persona.Scratch.ClearChatStateIfNotChatting()
	}
}

func BuildChatFinalAction(
	personaName string,
	otherName string,
	summary string,
	chat []model.ChatMessage,
	duration int,
	patch *model.SchedulePatch,
	currTime time.Time,
) model.FinalAction {
	return model.FinalAction{
		PersonaName: personaName,
		Action: model.ActionFields{
			Address:      fmt.Sprintf("<persona> %s", otherName),
			Duration:     duration,
			Description:  summary,
			Pronunciatio: "💬",
			Event:        model.EventTriple{Subject: personaName, Predicate: "chat with", Object: otherName},
			StartTime:    currTime,
			ChattingWith: otherName,
			Chat:         chat,
			ChatEndTime:  computeChatEndTime(currTime, duration),
		},
		SchedulePatch: patch,
		ChatBufferUpdates: map[string]int{
			otherName: 800,
		},
	}
}

func computeChatEndTime(currTime time.Time, durationMinutes int) time.Time {
	if currTime.Second() != 0 {
		currTime = currTime.Add(time.Duration(60-currTime.Second()) * time.Second)
	}
	return currTime.Add(time.Duration(durationMinutes) * time.Minute)
}

func (o *Orchestrator) chatDurationMinutes(personaName string) int {
	if persona, ok := o.Personas[personaName]; ok && persona.Scratch.ActDuration > 0 {
		return persona.Scratch.ActDuration
	}
	return 10
}

func (o *Orchestrator) schedulePatchForConversation(personaName string, summary string) *model.SchedulePatch {
	persona, ok := o.Personas[personaName]
	if !ok {
		return nil
	}
	return persona.Scratch.BuildInsertedActionPatch(
		summary,
		o.chatDurationMinutes(personaName),
		persona.Scratch.ActDescription,
		persona.Scratch.ActDuration,
	)
}
