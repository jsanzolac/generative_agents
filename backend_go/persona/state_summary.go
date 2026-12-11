package persona

import (
	"fmt"
	"strings"

	"generative_agents/backend_go/model"
)

func (p *Persona) StateSummary() model.PersonaStateSummary {
	return model.PersonaStateSummary{
		ActAddress:             p.Scratch.ActAddress,
		ActDescription:         p.Scratch.ActDescription,
		ActDuration:            p.Scratch.ActDuration,
		Currently:              p.Scratch.Currently,
		DailyPlanReq:           p.Scratch.DailyPlanReq,
		ChattingWith:           p.Scratch.ChattingWith,
		ChatLength:             len(p.Scratch.Chat),
		PlannedPathLen:         len(p.Scratch.PlannedPath),
		DailyScheduleLen:       len(p.Scratch.FDailySchedule),
		DailyScheduleSignature: stateScheduleSignature(p),
		ScheduleCurrentTask:    stateCurrentScheduleTask(p),
		ActEvent:               p.Scratch.ActEvent,
		SeqEventLen:            len(p.AMem.SeqEvent),
		SeqThoughtLen:          len(p.AMem.SeqThought),
		SeqChatLen:             len(p.AMem.SeqChat),
	}
}

func stateScheduleSignature(p *Persona) string {
	if p == nil || p.Scratch == nil || len(p.Scratch.FDailySchedule) == 0 {
		return ""
	}
	parts := make([]string, 0, minInt(len(p.Scratch.FDailySchedule), 8))
	for _, entry := range p.Scratch.FDailySchedule[:minInt(len(p.Scratch.FDailySchedule), 8)] {
		parts = append(parts, fmt.Sprintf("%s(%d)", entry.Task, entry.Duration))
	}
	return strings.Join(parts, " | ")
}

func stateCurrentScheduleTask(p *Persona) string {
	if p == nil || p.Scratch == nil || len(p.Scratch.FDailySchedule) == 0 {
		return ""
	}
	index := p.Scratch.DailyScheduleIndex(0)
	if index < 0 {
		index = 0
	}
	if index >= len(p.Scratch.FDailySchedule) {
		index = len(p.Scratch.FDailySchedule) - 1
	}
	return p.Scratch.FDailySchedule[index].Task
}
