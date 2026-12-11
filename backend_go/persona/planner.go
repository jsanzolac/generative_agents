package persona

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"generative_agents/backend_go/memory"
	"generative_agents/backend_go/model"
	"generative_agents/backend_go/world"
)

type PlanningState struct {
	NewDay    string
	Perceived []*memory.ConceptNode
	Retrieved map[string]RetrievedContext
}

func (p *Persona) BuildTentativeAction(snapshot *model.WorldSnapshot, maze *world.Maze, state PlanningState) model.TentativeAction {
	if state.NewDay != "" {
		p.longTermPlanning(state.NewDay)
	}

	if p.Scratch.ActionFinished() {
		p.determineAction(maze)
	}

	focused, hasFocused := p.chooseFocusedRetrieved(state)
	talkIntent := p.chooseTalkIntent(snapshot, focused, hasFocused)
	action := model.ActionFields{
		Address:         p.Scratch.ActAddress,
		Duration:        p.Scratch.ActDuration,
		Description:     defaultString(p.Scratch.ActDescription, "idle"),
		Pronunciatio:    p.Scratch.ActPronunciatio,
		Event:           p.Scratch.ActEvent,
		ObjDescription:  p.Scratch.ActObjDescription,
		ObjPronunciatio: p.Scratch.ActObjPronunciatio,
		ObjEvent:        p.Scratch.ActObjEvent,
		StartTime:       p.Scratch.ActStartTime,
		ChattingWith:    p.Scratch.ChattingWith,
		Chat:            p.Scratch.Chat,
		ChatEndTime:     p.Scratch.ChattingEndTime,
	}
	var schedulePatch *model.SchedulePatch
	if talkIntent == nil {
		if reactionAction, reactionPatch := p.chooseWaitReaction(snapshot, focused, hasFocused); reactionAction != nil {
			action = *reactionAction
			schedulePatch = reactionPatch
		}
	}

	return model.TentativeAction{
		PersonaName:   p.Name,
		Action:        action,
		SchedulePatch: schedulePatch,
		TalkIntent:    talkIntent,
	}
}

func (p *Persona) chooseFocusedRetrieved(state PlanningState) (RetrievedContext, bool) {
	for _, node := range state.Perceived {
		ctx, ok := state.Retrieved[node.Description]
		if !ok || ctx.CurrEvent == nil || ctx.CurrEvent.Subject == p.Name {
			continue
		}
		if !strings.Contains(ctx.CurrEvent.Subject, ":") && !strings.Contains(strings.ToLower(ctx.CurrEvent.Description), "idle") {
			return ctx, true
		}
	}

	for _, node := range state.Perceived {
		ctx, ok := state.Retrieved[node.Description]
		if !ok || ctx.CurrEvent == nil || ctx.CurrEvent.Subject == p.Name {
			continue
		}
		if !strings.Contains(strings.ToLower(ctx.CurrEvent.Description), "idle") {
			return ctx, true
		}
	}

	for _, node := range state.Perceived {
		ctx, ok := state.Retrieved[node.Description]
		if ok && ctx.CurrEvent != nil && ctx.CurrEvent.Subject != p.Name {
			return ctx, true
		}
	}
	return RetrievedContext{}, false
}

func (p *Persona) longTermPlanning(newDay string) {
	if newDay == "New day" {
		p.reviseIdentity()
	}

	wakeHour := p.inferWakeHour()
	p.Scratch.DailyReq = p.generateDailyRequirements(wakeHour)
	if dailyReq, ok := p.generateDailyRequirementsWithModel(wakeHour); ok && len(dailyReq) > 0 {
		p.Scratch.DailyReq = dailyReq
	}

	p.Scratch.FDailySchedule = p.generateHourlySchedule(wakeHour)
	if schedule, ok := p.generateHourlyScheduleWithModel(wakeHour, p.Scratch.DailyReq); ok && len(schedule) > 0 {
		p.Scratch.FDailySchedule = schedule
	}
	p.Scratch.FDailyScheduleHourlyOrg = append([]model.ScheduleEntry(nil), p.Scratch.FDailySchedule...)

	thought := fmt.Sprintf("This is %s's plan for %s:", p.Scratch.Name, p.Scratch.CurrTime.Format("Monday January 02"))
	for _, req := range p.Scratch.DailyReq {
		thought += " " + req + ","
	}
	thought = strings.TrimSuffix(thought, ",") + "."
	embedding := p.embeddingFor(thought)
	expiration := p.Scratch.CurrTime.Add(30 * 24 * time.Hour)
	p.AMem.AddThought(
		p.Scratch.CurrTime,
		&expiration,
		p.Scratch.Name,
		"plan",
		p.Scratch.CurrTime.Format("Monday January 02"),
		thought,
		[]string{"plan"},
		5,
		thought,
		embedding,
		nil,
	)
}

func (p *Persona) reviseIdentity() {
	statements := p.recentPlanningStatements(10)
	if len(statements) == 0 {
		return
	}

	if currently, dailyPlanReq, ok := p.generateRevisedIdentityWithModel(statements); ok {
		if strings.TrimSpace(currently) != "" {
			p.Scratch.Currently = strings.TrimSpace(currently)
		}
		if strings.TrimSpace(dailyPlanReq) != "" {
			p.Scratch.DailyPlanReq = strings.TrimSpace(dailyPlanReq)
		}
		return
	}

	anchor := statements[0]
	if strings.TrimSpace(p.Scratch.Currently) == "" {
		p.Scratch.Currently = fmt.Sprintf("%s is carrying recent concerns about %s into the day.", p.Name, anchor)
	} else if !strings.Contains(strings.ToLower(p.Scratch.Currently), strings.ToLower(anchor)) {
		p.Scratch.Currently = strings.TrimSpace(strings.TrimSuffix(p.Scratch.Currently, ".")) + ". Recent focus: " + anchor + "."
	}
	if strings.TrimSpace(p.Scratch.DailyPlanReq) == "" {
		p.Scratch.DailyPlanReq = anchor
	}
}

func (p *Persona) recentPlanningStatements(limit int) []string {
	nodes := append([]*memory.ConceptNode{}, p.AMem.SeqThought...)
	nodes = append(nodes, p.AMem.SeqEvent...)
	filtered := make([]string, 0, limit)
	seen := map[string]bool{}
	for _, node := range nodes {
		if node == nil {
			continue
		}
		text := strings.TrimSpace(node.EmbeddingKey)
		lower := strings.ToLower(text)
		if text == "" || strings.Contains(lower, "idle") || seen[lower] {
			continue
		}
		seen[lower] = true
		filtered = append(filtered, text)
		if len(filtered) == limit {
			break
		}
	}
	return filtered
}

func (p *Persona) inferWakeHour() int {
	lifestyle := strings.ToLower(p.Scratch.Lifestyle)
	re := regexp.MustCompile(`(?:awake?s?\s+up|wakes?\s+up)\s+around\s+(\d{1,2})\s*(am|pm)?`)
	if matches := re.FindStringSubmatch(lifestyle); len(matches) == 3 {
		if hour, ok := parseHour(matches[1], matches[2] == "pm"); ok {
			return hour
		}
	}
	re = regexp.MustCompile(`around\s+(\d{1,2})\s*am`)
	if matches := re.FindStringSubmatch(lifestyle); len(matches) == 2 {
		if hour, ok := parseHour(matches[1], false); ok {
			return hour
		}
	}
	return 8
}

func (p *Persona) generateDailyRequirements(wakeHour int) []string {
	blocks := p.defaultDayBlocks(wakeHour)
	reqs := make([]string, 0, len(blocks))
	for _, block := range blocks {
		switch {
		case block.Start == block.End:
			continue
		case block.End-block.Start <= 60:
			reqs = append(reqs, fmt.Sprintf("%s at %s", block.Task, formatClock12(block.Start)))
		default:
			reqs = append(reqs, fmt.Sprintf("%s from %s to %s", block.Task, formatClock12(block.Start), formatClock12(block.End)))
		}
	}
	return reqs
}

func (p *Persona) generateHourlySchedule(wakeHour int) []model.ScheduleEntry {
	blocks := p.blocksFromRequirements(wakeHour, p.Scratch.DailyReq)
	if len(blocks) == 0 {
		blocks = p.defaultDayBlocks(wakeHour)
	}
	return scheduleFromBlocks(blocks)
}

func (p *Persona) primaryActivities() (string, string) {
	profile := strings.ToLower(p.planningProfileText())

	switch {
	case strings.Contains(profile, "physics") || strings.Contains(profile, "college") || strings.Contains(profile, "study"):
		return "studying at Oak Hill College", "studying at Hobbs Cafe"
	case strings.Contains(profile, "stream") || strings.Contains(profile, "gaming") || strings.Contains(profile, "twitch"):
		return "streaming games from home", "playing video games and chatting online"
	case strings.Contains(profile, "paint"):
		return "working on a painting project", "taking a creative break and sketching"
	case strings.Contains(profile, "pub") || strings.Contains(profile, "bar"):
		return "working at the pub", "socializing at The Rose and Crown Pub"
	default:
		return "working on personal tasks", "spending time in town"
	}
}

type dayBlock struct {
	Task  string
	Start int
	End   int
}

func (p *Persona) defaultDayBlocks(wakeHour int) []dayBlock {
	wake := clampMinute(wakeHour * 60)
	bed := clampMinute(p.inferBedHour() * 60)
	if bed <= wake+8*60 {
		bed = clampMinute(wake + 15*60)
	}

	primary, secondary := p.primaryActivities()
	evening := p.eveningActivity()

	morningEnd := clampMinute(wake + 60)
	breakfastEnd := clampMinute(morningEnd + 30)
	lateMorningEnd := clampMinute(maxInt(12*60, breakfastEnd+150))
	lunchStart := lateMorningEnd
	if lunchStart > 13*60 {
		lunchStart = 12 * 60
	}
	lunchEnd := clampMinute(maxInt(lunchStart+45, 13*60))
	afternoonEnd := clampMinute(maxInt(17*60, lunchEnd+180))
	dinnerStart := clampMinute(maxInt(18*60, afternoonEnd))
	dinnerEnd := clampMinute(maxInt(dinnerStart+60, 19*60))
	eveningEnd := clampMinute(maxInt(dinnerEnd+120, bed))

	blocks := []dayBlock{
		{Task: "sleeping", Start: 0, End: wake},
		{Task: "wake up and complete the morning routine", Start: wake, End: morningEnd},
		{Task: "have breakfast", Start: morningEnd, End: breakfastEnd},
		{Task: primary, Start: breakfastEnd, End: lateMorningEnd},
		{Task: "have lunch", Start: lunchStart, End: lunchEnd},
		{Task: secondary, Start: lunchEnd, End: afternoonEnd},
		{Task: "have dinner", Start: dinnerStart, End: dinnerEnd},
		{Task: evening, Start: dinnerEnd, End: eveningEnd},
	}
	if bed > eveningEnd {
		blocks = append(blocks, dayBlock{Task: "sleeping", Start: eveningEnd, End: bed})
	}
	if bed < 24*60 {
		blocks = append(blocks, dayBlock{Task: "sleeping", Start: bed, End: 24 * 60})
	}
	return normalizeDayBlocks(blocks)
}

func (p *Persona) eveningActivity() string {
	profile := strings.ToLower(p.planningProfileText())
	switch {
	case strings.Contains(profile, "stream") || strings.Contains(profile, "twitch"):
		return "streaming games on Twitch"
	case strings.Contains(profile, "pub") || strings.Contains(profile, "bar"):
		return "socializing at The Rose and Crown Pub"
	case strings.Contains(profile, "study") || strings.Contains(profile, "physics"):
		return "reviewing notes and winding down at home"
	case strings.Contains(profile, "paint") || strings.Contains(profile, "creative"):
		return "reflecting on creative work at home"
	default:
		return "relaxing at home"
	}
}

func (p *Persona) planningProfileText() string {
	parts := []string{
		strings.TrimSpace(p.Scratch.DailyPlanReq),
		strings.TrimSpace(p.Scratch.Currently),
		strings.TrimSpace(p.Scratch.Learned),
	}
	parts = append(parts, p.planningContextHighlights(4)...)
	return strings.Join(parts, " ")
}

func (p *Persona) planningContextHighlights(limit int) []string {
	if limit <= 0 {
		return nil
	}

	type scoredHighlight struct {
		text  string
		score int
	}

	candidates := []scoredHighlight{}
	for _, node := range p.AMem.SeqThought {
		if node == nil {
			continue
		}
		text := strings.TrimSpace(node.EmbeddingKey)
		if text == "" {
			continue
		}
		score := node.Poignancy
		switch strings.ToLower(strings.TrimSpace(node.Predicate)) {
		case "plan after chat":
			score += 4
		case "reflect", "remember":
			score += 2
		case "plan":
			score++
		}
		candidates = append(candidates, scoredHighlight{text: text, score: score})
		if len(candidates) >= 24 {
			break
		}
	}

	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].score == candidates[j].score {
			return candidates[i].text < candidates[j].text
		}
		return candidates[i].score > candidates[j].score
	})

	out := make([]string, 0, limit)
	seen := map[string]bool{}
	for _, item := range candidates {
		key := strings.ToLower(item.text)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, item.text)
		if len(out) == limit {
			break
		}
	}
	return out
}

func (p *Persona) inferBedHour() int {
	lifestyle := strings.ToLower(p.Scratch.Lifestyle)
	re := regexp.MustCompile(`(?:go(?:es)?\s+to\s+bed|sleep(?:s|ing)?(?:\s+around)?)\s+around\s+(\d{1,2})\s*(am|pm)?`)
	if matches := re.FindStringSubmatch(lifestyle); len(matches) == 3 {
		if hour, ok := parseHour(matches[1], matches[2] == "pm"); ok {
			return hour
		}
	}
	if strings.Contains(lifestyle, "night owl") {
		return 1
	}
	return 23
}

func (p *Persona) blocksFromRequirements(wakeHour int, reqs []string) []dayBlock {
	parsed := make([]dayBlock, 0, len(reqs)+2)
	for _, req := range reqs {
		if block, ok := parseRequirementBlock(req); ok {
			parsed = append(parsed, block)
		}
	}
	if len(parsed) == 0 {
		return nil
	}
	sort.Slice(parsed, func(i, j int) bool { return parsed[i].Start < parsed[j].Start })

	blocks := []dayBlock{}
	cursor := 0
	for _, block := range parsed {
		block.Start = clampMinute(block.Start)
		block.End = clampMinute(block.End)
		if block.End <= block.Start {
			continue
		}
		if cursor < block.Start {
			filler := fillerTaskForGap(cursor, block.Start, wakeHour)
			blocks = append(blocks, dayBlock{Task: filler, Start: cursor, End: block.Start})
		}
		if block.Start < cursor {
			block.Start = cursor
		}
		if block.End > block.Start {
			blocks = append(blocks, block)
			cursor = block.End
		}
	}
	if cursor < 24*60 {
		filler := fillerTaskForGap(cursor, 24*60, wakeHour)
		blocks = append(blocks, dayBlock{Task: filler, Start: cursor, End: 24 * 60})
	}
	return normalizeDayBlocks(blocks)
}

func parseRequirementBlock(req string) (dayBlock, bool) {
	req = strings.TrimSpace(strings.TrimSuffix(req, "."))
	if req == "" {
		return dayBlock{}, false
	}

	rangeRe := regexp.MustCompile(`(?i)^(.*?)\s+from\s+([0-9: ]+[ap]m)\s+to\s+([0-9: ]+[ap]m)$`)
	if matches := rangeRe.FindStringSubmatch(req); len(matches) == 4 {
		start, okStart := parseClock12(matches[2])
		end, okEnd := parseClock12(matches[3])
		if okStart && okEnd {
			if end <= start {
				end += 12 * 60
			}
			return dayBlock{
				Task:  normalizeRequirementTask(matches[1]),
				Start: start,
				End:   minInt(end, 24*60),
			}, true
		}
	}

	atRe := regexp.MustCompile(`(?i)^(.*?)\s+(?:at|around)\s+([0-9: ]+[ap]m)$`)
	if matches := atRe.FindStringSubmatch(req); len(matches) == 3 {
		start, ok := parseClock12(matches[2])
		if ok {
			task := normalizeRequirementTask(matches[1])
			return dayBlock{
				Task:  task,
				Start: start,
				End:   clampMinute(start + defaultDurationForTask(task)),
			}, true
		}
	}

	return dayBlock{}, false
}

func normalizeRequirementTask(task string) string {
	task = strings.TrimSpace(task)
	for _, prefix := range []string{"1. ", "2. ", "3. ", "4. ", "5. ", "6. ", "7. ", "8. "} {
		task = strings.TrimPrefix(task, prefix)
	}
	return task
}

func scheduleFromBlocks(blocks []dayBlock) []model.ScheduleEntry {
	entries := make([]model.ScheduleEntry, 0, len(blocks))
	for _, block := range normalizeDayBlocks(blocks) {
		duration := block.End - block.Start
		if duration <= 0 || strings.TrimSpace(block.Task) == "" {
			continue
		}
		if len(entries) > 0 && entries[len(entries)-1].Task == block.Task {
			entries[len(entries)-1].Duration += duration
			continue
		}
		entries = append(entries, model.ScheduleEntry{Task: block.Task, Duration: duration})
	}

	total := 0
	for _, entry := range entries {
		total += entry.Duration
	}
	if total < 1440 {
		entries = append(entries, model.ScheduleEntry{Task: "sleeping", Duration: 1440 - total})
	}
	return normalizeScheduleEntries(entries)
}

func normalizeDayBlocks(blocks []dayBlock) []dayBlock {
	filtered := make([]dayBlock, 0, len(blocks))
	for _, block := range blocks {
		block.Start = clampMinute(block.Start)
		block.End = clampMinute(block.End)
		block.Task = strings.TrimSpace(block.Task)
		if block.End <= block.Start || block.Task == "" {
			continue
		}
		filtered = append(filtered, block)
	}
	sort.Slice(filtered, func(i, j int) bool {
		if filtered[i].Start == filtered[j].Start {
			return filtered[i].End < filtered[j].End
		}
		return filtered[i].Start < filtered[j].Start
	})
	normalized := make([]dayBlock, 0, len(filtered))
	cursor := 0
	for _, block := range filtered {
		if block.Start < cursor {
			block.Start = cursor
		}
		if block.End <= block.Start {
			continue
		}
		normalized = append(normalized, block)
		cursor = block.End
		if cursor >= 24*60 {
			break
		}
	}
	return normalized
}

func fillerTaskForGap(start, end, wakeHour int) string {
	if start >= end {
		return ""
	}
	if end <= wakeHour*60 || start >= 22*60 || start < wakeHour*60 {
		return "sleeping"
	}
	if start < 10*60 {
		return "getting ready for the day"
	}
	if start < 18*60 {
		return "working on personal tasks"
	}
	return "relaxing at home"
}

func defaultDurationForTask(task string) int {
	taskLower := strings.ToLower(task)
	switch {
	case containsAny(taskLower, "wake up", "morning routine", "getting ready"):
		return 60
	case containsAny(taskLower, "breakfast", "lunch", "dinner", "meal"):
		return 60
	case containsAny(taskLower, "sleep"):
		return 8 * 60
	case containsAny(taskLower, "study", "work", "paint", "stream", "game", "pub", "relax", "wind down"):
		return 180
	default:
		return 120
	}
}

func clampMinute(value int) int {
	if value < 0 {
		return 0
	}
	if value > 24*60 {
		return 24 * 60
	}
	return value
}

func parseClock12(raw string) (int, bool) {
	raw = strings.ToLower(strings.TrimSpace(raw))
	re := regexp.MustCompile(`^(\d{1,2})(?::(\d{2}))?\s*(am|pm)$`)
	matches := re.FindStringSubmatch(raw)
	if len(matches) != 4 {
		return 0, false
	}
	hour, err := strconv.Atoi(matches[1])
	if err != nil {
		return 0, false
	}
	minute := 0
	if matches[2] != "" {
		minute, err = strconv.Atoi(matches[2])
		if err != nil {
			return 0, false
		}
	}
	if hour == 12 {
		hour = 0
	}
	if matches[3] == "pm" {
		hour += 12
	}
	return hour*60 + minute, true
}

func formatClock12(totalMinutes int) string {
	totalMinutes = clampMinute(totalMinutes)
	if totalMinutes == 24*60 {
		totalMinutes = 23*60 + 59
	}
	hour := totalMinutes / 60
	minute := totalMinutes % 60
	ampm := "am"
	if hour >= 12 {
		ampm = "pm"
	}
	displayHour := hour % 12
	if displayHour == 0 {
		displayHour = 12
	}
	return fmt.Sprintf("%d:%02d %s", displayHour, minute, ampm)
}

func (p *Persona) determineAction(maze *world.Maze) {
	if len(p.Scratch.FDailySchedule) == 0 {
		p.longTermPlanning("")
	}

	p.ensureScheduleDecomposition()

	index := p.Scratch.DailyScheduleIndex(0)
	if index >= len(p.Scratch.FDailySchedule) {
		index = len(p.Scratch.FDailySchedule) - 1
	}
	if index < 0 {
		index = 0
	}

	act := p.Scratch.FDailySchedule[index]
	address, objName := p.addressForTask(maze, act.Task)
	pron, event, objDesc, objEvent := describeAction(p.Name, act.Task, objName)
	p.Scratch.ApplyFinalAction(model.FinalAction{
		PersonaName: p.Name,
		Action: model.ActionFields{
			Address:         address,
			Duration:        act.Duration,
			Description:     act.Task,
			Pronunciatio:    pron,
			Event:           event,
			ObjDescription:  objDesc,
			ObjPronunciatio: pron,
			ObjEvent:        objEvent,
			StartTime:       p.Scratch.CurrTime,
			ChattingWith:    "",
			Chat:            nil,
			ChatEndTime:     time.Time{},
		},
	})
}

func (p *Persona) ensureScheduleDecomposition() {
	if len(p.Scratch.FDailySchedule) == 0 {
		return
	}

	for _, advance := range []int{0, 60} {
		index := p.Scratch.DailyScheduleIndex(advance)
		if index < 0 || index >= len(p.Scratch.FDailySchedule) {
			continue
		}
		entry := p.Scratch.FDailySchedule[index]
		if !shouldDecomposeTask(entry.Task, entry.Duration) {
			continue
		}
		decomposed := decomposeTask(entry.Task, entry.Duration)
		if modeled, ok := p.decomposeTaskWithModel(entry.Task, entry.Duration); ok && len(modeled) > 0 {
			decomposed = modeled
		}
		p.Scratch.FDailySchedule = append(
			append(append([]model.ScheduleEntry{}, p.Scratch.FDailySchedule[:index]...), decomposed...),
			p.Scratch.FDailySchedule[index+1:]...,
		)
	}

	total := 0
	for _, entry := range p.Scratch.FDailySchedule {
		total += entry.Duration
	}
	if total < 1440 {
		p.Scratch.FDailySchedule = append(p.Scratch.FDailySchedule, model.ScheduleEntry{
			Task:     "sleeping",
			Duration: 1440 - total,
		})
	}
	p.Scratch.FDailySchedule = normalizeScheduleEntries(p.Scratch.FDailySchedule)
}

func (p *Persona) generateDailyRequirementsWithModel(wakeHour int) ([]string, bool) {
	prompt := fmt.Sprintf(
		"Persona: %s\nLifestyle: %s\nCurrently: %s\nDaily requirement hint: %s\nRecent memory highlights: %s\nRecent reflection highlights: %s\nWake hour: %d\nReturn a JSON array of 4 to 8 timed daily plan items for today. Each item should use either 'TASK from H:MM am to H:MM pm' or 'TASK at H:MM am'.",
		p.Name,
		p.Scratch.Lifestyle,
		p.Scratch.Currently,
		p.Scratch.DailyPlanReq,
		strings.Join(p.recentPlanningStatements(6), " | "),
		strings.Join(p.planningContextHighlights(4), " | "),
		wakeHour,
	)
	text, ok := p.generateWithModel(
		"daily_requirements",
		"You write concise daily plans for an autonomous social-simulation character. Output only valid JSON.",
		prompt,
		0.3,
	)
	if !ok {
		return nil, false
	}
	var items []string
	if err := decodeJSONArray(text, &items); err != nil || len(items) == 0 {
		if p.Models != nil {
			p.Models.RecordFallbackEvent(p.Name, "daily_requirements", "invalid_json")
		}
		return nil, false
	}
	clean := p.normalizeRequirementList(wakeHour, items)
	if len(clean) == 0 && p.Models != nil {
		p.Models.RecordFallbackEvent(p.Name, "daily_requirements", "schema_mismatch")
	}
	return clean, len(clean) > 0
}

func (p *Persona) generateHourlyScheduleWithModel(wakeHour int, dailyReq []string) ([]model.ScheduleEntry, bool) {
	prompt := fmt.Sprintf(
		"Persona: %s\nCurrent status: %s\nRecent reflection highlights: %s\nWake hour: %d\nDaily requirements: %s\nReturn a JSON array of objects with keys task and duration. Durations are minutes, total must equal 1440, and the schedule should preserve the main timed requirements.",
		p.Name,
		p.Scratch.Currently,
		strings.Join(p.planningContextHighlights(4), " | "),
		wakeHour,
		strings.Join(dailyReq, " | "),
	)
	text, ok := p.generateWithModel(
		"hourly_schedule",
		"You produce an hourly schedule for a simulated character. Output only valid JSON.",
		prompt,
		0.2,
	)
	if !ok {
		return nil, false
	}
	var entries []model.ScheduleEntry
	if err := decodeJSONArray(text, &entries); err != nil || len(entries) == 0 {
		if p.Models != nil {
			p.Models.RecordFallbackEvent(p.Name, "hourly_schedule", "invalid_json")
		}
		return nil, false
	}
	filtered := normalizeScheduleEntries(entries)
	if len(filtered) == 0 {
		if p.Models != nil {
			p.Models.RecordFallbackEvent(p.Name, "hourly_schedule", "schema_mismatch")
		}
		return nil, false
	}
	return filtered, true
}

func (p *Persona) generateRevisedIdentityWithModel(statements []string) (string, string, bool) {
	prompt := fmt.Sprintf(
		"Persona: %s\nPrevious status: %s\nRecent memory statements:\n- %s\nReturn JSON with keys currently and daily_plan_req. currently should be one third-person status sentence. daily_plan_req should be one short planning note for today.",
		p.Name,
		p.Scratch.Currently,
		strings.Join(statements, "\n- "),
	)
	text, ok := p.generateWithModel(
		"identity_revision",
		"You revise the daily identity context for a simulation character. Output only valid JSON.",
		prompt,
		0.3,
	)
	if !ok {
		return "", "", false
	}
	var raw struct {
		Currently    string `json:"currently"`
		DailyPlanReq string `json:"daily_plan_req"`
	}
	if err := decodeJSONObject(text, &raw); err != nil {
		if p.Models != nil {
			p.Models.RecordFallbackEvent(p.Name, "identity_revision", "invalid_json")
		}
		return "", "", false
	}
	ok = strings.TrimSpace(raw.Currently) != "" || strings.TrimSpace(raw.DailyPlanReq) != ""
	if !ok && p.Models != nil {
		p.Models.RecordFallbackEvent(p.Name, "identity_revision", "schema_mismatch")
	}
	return raw.Currently, raw.DailyPlanReq, ok
}

func (p *Persona) decomposeTaskWithModel(task string, duration int) ([]model.ScheduleEntry, bool) {
	profile := locationProfileForTask(task)
	prompt := fmt.Sprintf(
		"Persona: %s\nCurrent status: %s\nRecent reflection highlights: %s\nTask: %s\nDuration: %d\nLikely sectors: %s\nLikely arenas: %s\nLikely objects: %s\nReturn a JSON array of objects with keys task and duration that decompose this task into smaller realistic subtasks. Durations must sum to %d.",
		p.Name,
		p.Scratch.Currently,
		strings.Join(p.planningContextHighlights(3), " | "),
		task,
		duration,
		strings.Join(profile.Sectors, " | "),
		strings.Join(profile.Arenas, " | "),
		strings.Join(profile.Objects, " | "),
		duration,
	)
	text, ok := p.generateWithModel(
		"task_decomposition",
		"You decompose a task for a simulation character. Output only valid JSON.",
		prompt,
		0.3,
	)
	if !ok {
		return nil, false
	}
	var entries []model.ScheduleEntry
	if err := decodeJSONArray(text, &entries); err != nil || len(entries) == 0 {
		if p.Models != nil {
			p.Models.RecordFallbackEvent(p.Name, "task_decomposition", "invalid_json")
		}
		return nil, false
	}
	filtered := normalizeEntriesToDuration(entries, duration, task)
	if len(filtered) == 0 {
		if p.Models != nil {
			p.Models.RecordFallbackEvent(p.Name, "task_decomposition", "schema_mismatch")
		}
		return nil, false
	}
	return filtered, true
}

func shouldDecomposeTask(task string, duration int) bool {
	taskLower := strings.ToLower(task)
	if duration < 60 {
		return false
	}
	if strings.Contains(taskLower, "(") || strings.Contains(taskLower, "chatting with") {
		return false
	}
	if strings.Contains(taskLower, "sleeping") || strings.Contains(taskLower, "in bed") {
		return false
	}
	return true
}

func decomposeTask(task string, duration int) []model.ScheduleEntry {
	taskLower := strings.ToLower(task)
	var labels []string
	switch {
	case strings.Contains(taskLower, "morning routine"):
		labels = []string{"waking up", "washing up", "getting dressed", "eating breakfast", "getting ready to head out"}
	case strings.Contains(taskLower, "breakfast"), strings.Contains(taskLower, "lunch"), strings.Contains(taskLower, "dinner"):
		if strings.Contains(taskLower, "cafe") {
			labels = []string{"walking to Hobbs Cafe", "ordering food and coffee", "eating the meal", "lingering for a short break"}
		} else {
			labels = []string{"walking to the meal spot", "preparing or ordering food", "eating the meal", "cleaning up afterward"}
		}
	case strings.Contains(taskLower, "studying"), strings.Contains(taskLower, "college"), strings.Contains(taskLower, "coursework"):
		if strings.Contains(taskLower, "library") {
			labels = []string{"walking to the library", "settling in with notes", "reading and solving coursework", "taking a short break", "continuing to study"}
		} else if strings.Contains(taskLower, "cafe") {
			labels = []string{"walking to Hobbs Cafe", "ordering a drink and opening notes", "studying coursework", "taking a short break", "continuing to review material"}
		} else {
			labels = []string{"walking to a study spot", "settling in with notes", "studying coursework", "taking a short break", "continuing to study"}
		}
	case strings.Contains(taskLower, "stream"), strings.Contains(taskLower, "game"):
		labels = []string{"setting up the stream", "playing games live", "chatting with viewers", "wrapping up the session"}
	case strings.Contains(taskLower, "painting"), strings.Contains(taskLower, "creative"), strings.Contains(taskLower, "sketch"):
		labels = []string{"setting up materials", "working on the piece", "stepping back to review progress", "continuing the creative work"}
	case strings.Contains(taskLower, "pub"):
		if strings.Contains(taskLower, "working") {
			labels = []string{"opening the shift", "taking orders", "serving drinks", "cleaning up the bar"}
		} else {
			labels = []string{"walking to the pub", "settling in", "chatting with people", "getting back to the night"}
		}
	case strings.Contains(taskLower, "relax"), strings.Contains(taskLower, "town"), strings.Contains(taskLower, "personal tasks"):
		labels = []string{"walking around", "taking in the scene", "checking messages", "getting back to the day"}
	case strings.Contains(taskLower, "work"):
		labels = []string{"settling into work", "making progress on the main task", "taking a quick reset", "wrapping up the current work block"}
	default:
		labels = []string{task}
	}
	return makeEntries(labels, duration)
}

func (p *Persona) normalizeRequirementList(wakeHour int, reqs []string) []string {
	clean := make([]string, 0, len(reqs))
	for _, item := range reqs {
		item = strings.TrimSpace(item)
		if item != "" {
			clean = append(clean, item)
		}
	}
	if len(clean) == 0 {
		return nil
	}

	parsed := make([]dayBlock, 0, len(clean))
	for _, req := range clean {
		if block, ok := parseRequirementBlock(req); ok {
			parsed = append(parsed, block)
		}
	}

	if len(parsed) < maxInt(3, len(clean)/2) {
		return p.generateDailyRequirements(wakeHour)
	}
	return requirementsFromBlocks(parsed)
}

func requirementsFromBlocks(blocks []dayBlock) []string {
	reqs := make([]string, 0, len(blocks))
	for _, block := range normalizeDayBlocks(blocks) {
		switch {
		case block.End-block.Start <= 60:
			reqs = append(reqs, fmt.Sprintf("%s at %s", block.Task, formatClock12(block.Start)))
		default:
			reqs = append(reqs, fmt.Sprintf("%s from %s to %s", block.Task, formatClock12(block.Start), formatClock12(block.End)))
		}
	}
	return reqs
}

func normalizeScheduleEntries(entries []model.ScheduleEntry) []model.ScheduleEntry {
	return normalizeEntriesToDuration(entries, 1440, "sleeping")
}

func normalizeEntriesToDuration(entries []model.ScheduleEntry, targetDuration int, fallbackTask string) []model.ScheduleEntry {
	filtered := make([]model.ScheduleEntry, 0, len(entries))
	for _, entry := range entries {
		entry.Task = strings.TrimSpace(entry.Task)
		if entry.Task == "" || entry.Duration <= 0 {
			continue
		}
		if len(filtered) > 0 && filtered[len(filtered)-1].Task == entry.Task {
			filtered[len(filtered)-1].Duration += entry.Duration
			continue
		}
		filtered = append(filtered, entry)
	}
	if len(filtered) == 0 {
		if strings.TrimSpace(fallbackTask) == "" || targetDuration <= 0 {
			return nil
		}
		return []model.ScheduleEntry{{Task: fallbackTask, Duration: targetDuration}}
	}

	total := 0
	for _, entry := range filtered {
		total += entry.Duration
	}
	if targetDuration <= 0 {
		return filtered
	}

	if total != targetDuration {
		scale := float64(targetDuration) / float64(maxInt(total, 1))
		total = 0
		for idx := range filtered {
			filtered[idx].Duration = maxInt(1, int(float64(filtered[idx].Duration)*scale))
			total += filtered[idx].Duration
		}
		diff := targetDuration - total
		filtered[len(filtered)-1].Duration += diff
		if filtered[len(filtered)-1].Duration <= 0 {
			filtered[len(filtered)-1].Duration = 1
		}
	}

	if len(filtered) > 1 {
		merged := make([]model.ScheduleEntry, 0, len(filtered))
		for _, entry := range filtered {
			if len(merged) > 0 && merged[len(merged)-1].Task == entry.Task {
				merged[len(merged)-1].Duration += entry.Duration
				continue
			}
			merged = append(merged, entry)
		}
		filtered = merged
	}
	return filtered
}

func makeEntries(labels []string, totalDuration int) []model.ScheduleEntry {
	if len(labels) == 0 {
		return []model.ScheduleEntry{{Task: "idle", Duration: totalDuration}}
	}
	if len(labels) == 1 {
		return []model.ScheduleEntry{{Task: labels[0], Duration: totalDuration}}
	}

	base := totalDuration / len(labels)
	remainder := totalDuration % len(labels)
	entries := make([]model.ScheduleEntry, 0, len(labels))
	for idx, label := range labels {
		duration := base
		if idx < remainder {
			duration++
		}
		if duration <= 0 {
			duration = 1
		}
		entries = append(entries, model.ScheduleEntry{Task: label, Duration: duration})
	}
	return entries
}

type taskLocationProfile struct {
	Sectors []string
	Arenas  []string
	Objects []string
}

func (p *Persona) addressForTask(maze *world.Maze, task string) (string, string) {
	if address, obj := p.addressForTaskStructured(maze, task); address != "" {
		return address, obj
	}

	taskLower := strings.ToLower(task)
	candidates := []string{}

	switch {
	case strings.Contains(taskLower, "sleep"):
		candidates = append(candidates, withObjects(p.Scratch.LivingArea, "bed")...)
		candidates = append(candidates, p.Scratch.LivingArea)
	case containsAny(taskLower, "wash", "shower", "toilet", "bathroom"):
		candidates = append(candidates,
			"the Ville:Dorm for Oak Hill College:man's bathroom:bathroom sink",
			"the Ville:Dorm for Oak Hill College:woman's bathroom:bathroom sink",
			"the Ville:Dorm for Oak Hill College:man's bathroom:shower",
			"the Ville:Dorm for Oak Hill College:woman's bathroom:shower",
			p.Scratch.LivingArea,
		)
	case containsAny(taskLower, "breakfast", "lunch", "dinner", "meal", "food"):
		candidates = append(candidates,
			withObjects("the Ville:Hobbs Cafe:cafe", "cafe customer seating", "cooking area")...,
		)
		candidates = append(candidates, withObjects("the Ville:Dorm for Oak Hill College:kitchen", "cooking area", "refrigerator")...)
		candidates = append(candidates, p.Scratch.LivingArea)
	case containsAny(taskLower, "study", "coursework", "notes", "college", "class"):
		candidates = append(candidates,
			withObjects("the Ville:Oak Hill College:library", "library table", "bookshelf", "library sofa")...,
		)
		candidates = append(candidates,
			withObjects("the Ville:Oak Hill College:classroom", "classroom student seating", "blackboard")...,
		)
		candidates = append(candidates,
			withObjects("the Ville:Hobbs Cafe:cafe", "cafe customer seating")...,
		)
		candidates = append(candidates, withObjects(p.Scratch.LivingArea, "desk", "computer", "blackboard")...)
	case containsAny(taskLower, "stream", "viewer"):
		candidates = append(candidates, withObjects(p.Scratch.LivingArea, "computer", "desk", "microphone")...)
		candidates = append(candidates, p.Scratch.LivingArea)
	case containsAny(taskLower, "game", "gaming"):
		candidates = append(candidates, withObjects(p.Scratch.LivingArea, "game console", "computer", "desk")...)
		candidates = append(candidates, p.Scratch.LivingArea)
	case containsAny(taskLower, "pub", "drink", "bar", "night"):
		candidates = append(candidates, withObjects("the Ville:The Rose and Crown Pub:pub", "bar customer seating", "behind the bar counter")...)
	case containsAny(taskLower, "paint", "creative", "sketch"):
		candidates = append(candidates, withObjects(p.Scratch.LivingArea, "easel", "desk")...)
		candidates = append(candidates, p.Scratch.LivingArea)
	default:
		candidates = append(candidates, withObjects(p.Scratch.LivingArea, "desk", "bed")...)
		candidates = append(candidates, withObjects("the Ville:Hobbs Cafe:cafe", "cafe customer seating")...)
		candidates = append(candidates, p.Scratch.LivingArea)
	}

	for _, candidate := range candidates {
		if candidate == "" {
			continue
		}
		if tiles := resolveAddressTiles(maze, candidate); len(tiles) > 0 {
			return candidate, lastPathSegment(candidate)
		}
	}

	if p.Scratch.CurrTile != nil {
		tile := maze.AccessTile(*p.Scratch.CurrTile)
		address := fmt.Sprintf("%s:%s:%s", tile.World, tile.Sector, tile.Arena)
		if tile.GameObject != "" {
			address += ":" + tile.GameObject
		}
		return address, tile.GameObject
	}
	return "", ""
}

func (p *Persona) addressForTaskStructured(maze *world.Maze, task string) (string, string) {
	if maze == nil {
		return "", ""
	}

	worldName, fallbackSector, fallbackArena := p.defaultLocationContext(maze)
	if worldName == "" {
		return "", ""
	}
	profile := locationProfileForTask(task)

	sector := p.selectActionSector(maze, worldName, fallbackSector, task, profile)
	if sector == "" {
		sector = fallbackSector
	}
	if sector == "" {
		return "", ""
	}

	arena := p.selectActionArena(maze, worldName, sector, fallbackArena, task, profile)
	if arena == "" {
		return "", ""
	}

	baseAddress := fmt.Sprintf("%s:%s:%s", worldName, sector, arena)
	objectName := p.selectActionObject(maze, baseAddress, task, profile)
	if objectName != "" && len(resolveAddressTiles(maze, baseAddress+":"+objectName)) > 0 {
		return baseAddress + ":" + objectName, objectName
	}
	if len(resolveAddressTiles(maze, baseAddress)) > 0 {
		return baseAddress, objectName
	}
	return "", ""
}

func (p *Persona) defaultLocationContext(maze *world.Maze) (string, string, string) {
	if p.Scratch.CurrTile != nil {
		tile := maze.AccessTile(*p.Scratch.CurrTile)
		if tile != nil {
			return tile.World, tile.Sector, tile.Arena
		}
	}
	parts := splitAddress(p.Scratch.LivingArea)
	if len(parts) >= 3 {
		return parts[0], parts[1], parts[2]
	}
	for worldName, sectors := range p.SMem.Tree {
		for sector, arenas := range sectors {
			for arena := range arenas {
				return worldName, sector, arena
			}
		}
	}
	for key := range maze.AddressTiles {
		parts := splitAddress(key)
		if len(parts) >= 3 {
			return parts[0], parts[1], parts[2]
		}
	}
	return "", "", ""
}

func (p *Persona) selectActionSector(maze *world.Maze, worldName, fallbackSector, task string, profile taskLocationProfile) string {
	options := p.SMem.Sectors(worldName)
	if len(options) == 0 {
		options = sectorsFromMaze(maze, worldName)
	}
	if choice, ok := p.generateActionSectorWithModel(task, worldName, options); ok {
		return choice
	}
	if choice := matchProfileOption(options, profile.Sectors); choice != "" {
		return choice
	}
	if containsAny(strings.ToLower(task), "sleep", "wash", "shower", "dress") && fallbackSector != "" {
		return fallbackSector
	}
	if fallbackSector != "" && containsString(options, fallbackSector) {
		return fallbackSector
	}
	if len(options) > 0 {
		return options[0]
	}
	return ""
}

func (p *Persona) selectActionArena(maze *world.Maze, worldName, sector, fallbackArena, task string, profile taskLocationProfile) string {
	options := p.SMem.Arenas(worldName, sector)
	if len(options) == 0 {
		options = arenasFromMaze(maze, worldName, sector)
	}
	if choice, ok := p.generateActionArenaWithModel(task, worldName, sector, options); ok {
		return choice
	}
	if choice := matchProfileOption(options, profile.Arenas); choice != "" {
		return choice
	}
	if fallbackArena != "" && containsString(options, fallbackArena) {
		return fallbackArena
	}
	if len(options) > 0 {
		return options[0]
	}
	return ""
}

func (p *Persona) selectActionObject(maze *world.Maze, arenaAddress, task string, profile taskLocationProfile) string {
	parts := splitAddress(arenaAddress)
	if len(parts) < 3 {
		return ""
	}
	options := p.SMem.Objects(parts[0], parts[1], parts[2])
	if len(options) == 0 {
		options = objectsFromMaze(maze, arenaAddress)
	}
	if len(options) == 0 {
		return ""
	}
	if choice, ok := p.generateActionObjectWithModel(task, arenaAddress, options); ok {
		return choice
	}
	if choice := matchProfileOption(options, profile.Objects); choice != "" {
		return choice
	}
	return options[0]
}

func locationProfileForTask(task string) taskLocationProfile {
	taskLower := strings.ToLower(task)
	switch {
	case strings.Contains(taskLower, "sleep"):
		return taskLocationProfile{
			Sectors: []string{"Dorm", "home"},
			Arenas:  []string{"room", "bedroom"},
			Objects: []string{"bed"},
		}
	case containsAny(taskLower, "wash", "shower", "toilet", "bathroom"):
		return taskLocationProfile{
			Sectors: []string{"Dorm", "home"},
			Arenas:  []string{"bathroom"},
			Objects: []string{"bathroom sink", "shower"},
		}
	case containsAny(taskLower, "breakfast", "lunch", "dinner", "meal", "food", "coffee"):
		return taskLocationProfile{
			Sectors: []string{"Hobbs Cafe", "Dorm"},
			Arenas:  []string{"cafe", "kitchen"},
			Objects: []string{"cafe customer seating", "cooking area", "refrigerator"},
		}
	case containsAny(taskLower, "study", "coursework", "notes", "college", "class", "library"):
		return taskLocationProfile{
			Sectors: []string{"Oak Hill College", "Hobbs Cafe", "Dorm"},
			Arenas:  []string{"library", "classroom", "cafe", "room"},
			Objects: []string{"library table", "bookshelf", "classroom student seating", "desk", "computer", "blackboard"},
		}
	case containsAny(taskLower, "stream", "viewer"):
		return taskLocationProfile{
			Sectors: []string{"Dorm", "home"},
			Arenas:  []string{"room"},
			Objects: []string{"computer", "desk", "microphone"},
		}
	case containsAny(taskLower, "game", "gaming"):
		return taskLocationProfile{
			Sectors: []string{"Dorm", "home"},
			Arenas:  []string{"room"},
			Objects: []string{"game console", "computer", "desk"},
		}
	case containsAny(taskLower, "pub", "drink", "bar", "night"):
		return taskLocationProfile{
			Sectors: []string{"The Rose and Crown Pub"},
			Arenas:  []string{"pub"},
			Objects: []string{"bar customer seating", "behind the bar counter"},
		}
	case containsAny(taskLower, "paint", "creative", "sketch", "art"):
		return taskLocationProfile{
			Sectors: []string{"Dorm", "home"},
			Arenas:  []string{"room"},
			Objects: []string{"easel", "desk"},
		}
	default:
		return taskLocationProfile{
			Sectors: []string{"Dorm", "Hobbs Cafe", "Oak Hill College"},
			Arenas:  []string{"room", "cafe", "library"},
			Objects: []string{"desk", "bed", "cafe customer seating"},
		}
	}
}

func (p *Persona) generateActionSectorWithModel(task, worldName string, options []string) (string, bool) {
	if len(options) == 0 {
		return "", false
	}
	prompt := fmt.Sprintf(
		"Persona: %s\nCurrent status: %s\nTask: %s\nWorld: %s\nAvailable sectors: %s\nReturn exactly one sector name from the list.",
		p.Name,
		p.Scratch.Currently,
		task,
		worldName,
		strings.Join(options, " | "),
	)
	text, ok := p.generateWithModel(
		"action_sector",
		"You choose a sector for a simulation character action. Output exactly one option from the provided list.",
		prompt,
		0.1,
	)
	if !ok {
		return "", false
	}
	choice := matchOption(strings.TrimSpace(text), options)
	if choice == "" {
		retryPrompt := fmt.Sprintf(
			"Previous answer was invalid: %s\nTask: %s\nWorld: %s\nAvailable sectors: %s\nReturn exactly one sector name from the list with no extra words.",
			text,
			task,
			worldName,
			strings.Join(options, " | "),
		)
		retryText, retryOK := p.generateWithModel(
			"action_sector",
			"You repair an invalid sector selection for a simulation character. Output exactly one option from the provided list.",
			retryPrompt,
			0,
		)
		if retryOK {
			choice = matchOption(strings.TrimSpace(retryText), options)
		}
	}
	if choice == "" && p.Models != nil {
		p.Models.RecordFallbackEvent(p.Name, "action_sector", "invalid_option_selected")
	}
	return choice, choice != ""
}

func (p *Persona) generateActionArenaWithModel(task, worldName, sector string, options []string) (string, bool) {
	if len(options) == 0 {
		return "", false
	}
	prompt := fmt.Sprintf(
		"Persona: %s\nTask: %s\nWorld: %s\nSector: %s\nAvailable arenas: %s\nReturn exactly one arena name from the list.",
		p.Name,
		task,
		worldName,
		sector,
		strings.Join(options, " | "),
	)
	text, ok := p.generateWithModel(
		"action_arena",
		"You choose an arena for a simulation character action. Output exactly one option from the provided list.",
		prompt,
		0.1,
	)
	if !ok {
		return "", false
	}
	choice := matchOption(strings.TrimSpace(text), options)
	if choice == "" {
		retryPrompt := fmt.Sprintf(
			"Previous answer was invalid: %s\nTask: %s\nWorld: %s\nSector: %s\nAvailable arenas: %s\nReturn exactly one arena name from the list with no extra words.",
			text,
			task,
			worldName,
			sector,
			strings.Join(options, " | "),
		)
		retryText, retryOK := p.generateWithModel(
			"action_arena",
			"You repair an invalid arena selection for a simulation character. Output exactly one option from the provided list.",
			retryPrompt,
			0,
		)
		if retryOK {
			choice = matchOption(strings.TrimSpace(retryText), options)
		}
	}
	if choice == "" && p.Models != nil {
		p.Models.RecordFallbackEvent(p.Name, "action_arena", "invalid_option_selected")
	}
	return choice, choice != ""
}

func (p *Persona) generateActionObjectWithModel(task, arenaAddress string, options []string) (string, bool) {
	if len(options) == 0 {
		return "", false
	}
	prompt := fmt.Sprintf(
		"Persona: %s\nTask: %s\nArena address: %s\nAvailable objects: %s\nReturn exactly one object name from the list.",
		p.Name,
		task,
		arenaAddress,
		strings.Join(options, " | "),
	)
	text, ok := p.generateWithModel(
		"action_object",
		"You choose a game object for a simulation character action. Output exactly one option from the provided list.",
		prompt,
		0.1,
	)
	if !ok {
		return "", false
	}
	choice := matchOption(strings.TrimSpace(text), options)
	if choice == "" {
		retryPrompt := fmt.Sprintf(
			"Previous answer was invalid: %s\nTask: %s\nArena address: %s\nAvailable objects: %s\nReturn exactly one object name from the list with no extra words.",
			text,
			task,
			arenaAddress,
			strings.Join(options, " | "),
		)
		retryText, retryOK := p.generateWithModel(
			"action_object",
			"You repair an invalid object selection for a simulation character. Output exactly one option from the provided list.",
			retryPrompt,
			0,
		)
		if retryOK {
			choice = matchOption(strings.TrimSpace(retryText), options)
		}
	}
	if choice == "" && p.Models != nil {
		p.Models.RecordFallbackEvent(p.Name, "action_object", "invalid_option_selected")
	}
	return choice, choice != ""
}

func sectorsFromMaze(maze *world.Maze, worldName string) []string {
	seen := map[string]bool{}
	out := []string{}
	for key := range maze.AddressTiles {
		parts := splitAddress(key)
		if len(parts) < 2 || parts[0] != worldName || seen[parts[1]] {
			continue
		}
		seen[parts[1]] = true
		out = append(out, parts[1])
	}
	sort.Strings(out)
	return out
}

func arenasFromMaze(maze *world.Maze, worldName, sector string) []string {
	seen := map[string]bool{}
	out := []string{}
	for key := range maze.AddressTiles {
		parts := splitAddress(key)
		if len(parts) < 3 || parts[0] != worldName || parts[1] != sector || seen[parts[2]] {
			continue
		}
		seen[parts[2]] = true
		out = append(out, parts[2])
	}
	sort.Strings(out)
	return out
}

func objectsFromMaze(maze *world.Maze, arenaAddress string) []string {
	seen := map[string]bool{}
	out := []string{}
	for key := range maze.AddressTiles {
		if !strings.HasPrefix(strings.ToLower(key), strings.ToLower(arenaAddress)+":") {
			continue
		}
		parts := splitAddress(key)
		if len(parts) < 4 || seen[parts[3]] {
			continue
		}
		seen[parts[3]] = true
		out = append(out, parts[3])
	}
	sort.Strings(out)
	return out
}

func splitAddress(address string) []string {
	if strings.TrimSpace(address) == "" {
		return nil
	}
	parts := strings.Split(address, ":")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

func matchProfileOption(options []string, hints []string) string {
	for _, hint := range hints {
		if choice := matchOption(hint, options); choice != "" {
			return choice
		}
	}
	return ""
}

func matchOption(raw string, options []string) string {
	for _, candidate := range optionResponseCandidates(raw) {
		if choice := matchOptionCandidate(candidate, options); choice != "" {
			return choice
		}
	}
	return ""
}

func matchOptionCandidate(raw string, options []string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}

	rawNormalized := normalizeOptionText(raw)
	if rawNormalized == "" {
		return ""
	}

	for _, option := range options {
		if strings.EqualFold(strings.TrimSpace(option), raw) {
			return option
		}
	}

	type scoredOption struct {
		option string
		score  int
	}
	best := scoredOption{}
	for _, option := range options {
		optionTrimmed := strings.TrimSpace(option)
		optionNormalized := normalizeOptionText(optionTrimmed)
		if optionNormalized == "" {
			continue
		}
		score := 0
		switch {
		case optionNormalized == rawNormalized:
			score = 100
		case strings.Contains(rawNormalized, optionNormalized):
			score = 90 + len(optionNormalized)
		case strings.Contains(optionNormalized, rawNormalized):
			score = 80 + len(rawNormalized)
		default:
			score = tokenContainmentScore(rawNormalized, optionNormalized)
		}
		if score > best.score {
			best = scoredOption{option: optionTrimmed, score: score}
		}
	}
	if best.score >= 75 {
		return best.option
	}
	return ""
}

func optionResponseCandidates(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}

	candidates := []string{raw}
	if trimmedFence := stripMarkdownCodeFence(raw); trimmedFence != raw {
		candidates = append(candidates, trimmedFence)
	}

	var decoded any
	if err := decodeJSONObject(raw, &decoded); err == nil {
		candidates = append(candidates, extractOptionCandidatesFromJSON(decoded)...)
	}

	lines := strings.Split(raw, "\n")
	for _, line := range lines {
		line = strings.TrimSpace(strings.TrimLeft(line, "-*0123456789.) "))
		if line == "" {
			continue
		}
		if _, value, ok := strings.Cut(line, ":"); ok {
			line = strings.TrimSpace(value)
		}
		candidates = append(candidates, line)
	}

	out := []string{}
	seen := map[string]bool{}
	for _, candidate := range candidates {
		candidate = strings.TrimSpace(candidate)
		if candidate == "" || seen[candidate] {
			continue
		}
		seen[candidate] = true
		out = append(out, candidate)
	}
	return out
}

func stripMarkdownCodeFence(raw string) string {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimPrefix(raw, "```json")
	raw = strings.TrimPrefix(raw, "```")
	raw = strings.TrimSuffix(raw, "```")
	return strings.TrimSpace(raw)
}

func extractOptionCandidatesFromJSON(value any) []string {
	switch typed := value.(type) {
	case string:
		return []string{typed}
	case map[string]any:
		out := []string{}
		for _, key := range []string{"choice", "option", "sector", "arena", "object", "name", "answer", "selection"} {
			if value, ok := typed[key]; ok {
				out = append(out, extractOptionCandidatesFromJSON(value)...)
			}
		}
		for _, value := range typed {
			switch nested := value.(type) {
			case string, []any, map[string]any:
				out = append(out, extractOptionCandidatesFromJSON(nested)...)
			}
		}
		return out
	case []any:
		out := []string{}
		for _, item := range typed {
			out = append(out, extractOptionCandidatesFromJSON(item)...)
		}
		return out
	default:
		return nil
	}
}

func normalizeOptionText(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		return ""
	}
	replacer := strings.NewReplacer(
		"`", " ",
		"\"", " ",
		"'", " ",
		"{", " ",
		"}", " ",
		"[", " ",
		"]", " ",
		"(", " ",
		")", " ",
		":", " ",
		";", " ",
		",", " ",
		".", " ",
		"\n", " ",
		"\t", " ",
	)
	value = replacer.Replace(value)
	value = strings.Join(strings.Fields(value), " ")
	return value
}

func tokenContainmentScore(candidate, option string) int {
	optionTokens := strings.Fields(option)
	candidateTokens := strings.Fields(candidate)
	if len(optionTokens) == 0 || len(candidateTokens) == 0 {
		return 0
	}
	candidateSet := map[string]bool{}
	for _, token := range candidateTokens {
		candidateSet[token] = true
	}
	matched := 0
	for _, token := range optionTokens {
		if candidateSet[token] {
			matched++
		}
	}
	if matched == len(optionTokens) {
		return 75 + matched
	}
	if matched > 0 && matched*2 >= len(optionTokens) {
		return 50 + matched
	}
	return 0
}

func containsString(values []string, needle string) bool {
	for _, value := range values {
		if strings.EqualFold(value, needle) {
			return true
		}
	}
	return false
}

func withObjects(base string, objects ...string) []string {
	out := make([]string, 0, len(objects))
	for _, object := range objects {
		out = append(out, base+":"+object)
	}
	return out
}

func describeAction(name, task, objName string) (string, model.EventTriple, string, model.EventTriple) {
	taskLower := strings.ToLower(task)
	pron := "🙂"
	predicate := "is"
	object := task
	objDesc := objectUsageDescription(task, objName)
	objPredicate := "use"
	objObject := name

	switch {
	case strings.Contains(taskLower, "sleep"):
		pron = "💤"
		predicate = "is"
		object = "sleeping"
		objDesc = objectUsageDescription("resting on the bed", objName)
	case containsAny(taskLower, "eat", "lunch", "dinner", "breakfast", "meal"):
		pron = "🍽️"
		predicate = "is"
		object = "eating"
		objDesc = objectUsageDescription("serving a meal", objName)
	case containsAny(taskLower, "study", "college", "coursework", "notes"):
		pron = "📚"
		predicate = "study"
		object = "coursework"
		objDesc = objectUsageDescription("being used for studying", objName)
	case containsAny(taskLower, "stream", "game", "viewer"):
		pron = "🎮"
		predicate = "stream"
		object = "games"
		objDesc = objectUsageDescription("running a game session", objName)
	case containsAny(taskLower, "pub", "drink", "bar"):
		pron = "🍻"
		predicate = "socialize at"
		object = "pub"
		objDesc = objectUsageDescription("hosting a social moment", objName)
	case containsAny(taskLower, "paint", "creative", "sketch"):
		pron = "🎨"
		predicate = "work on"
		object = "creative project"
		objDesc = objectUsageDescription("supporting creative work", objName)
	default:
		pron = "📝"
		predicate = "work on"
		object = task
		objDesc = objectUsageDescription("being used", objName)
	}

	if objName == "" {
		objName = "location"
	}
	return pron,
		model.EventTriple{Subject: name, Predicate: predicate, Object: object},
		objDesc,
		model.EventTriple{Subject: objName, Predicate: objPredicate, Object: objObject}
}

func objectUsageDescription(base, objName string) string {
	base = strings.TrimSpace(base)
	objName = strings.TrimSpace(objName)
	if base == "" {
		base = "being used"
	}
	if objName == "" || objName == "location" {
		return base
	}
	if strings.Contains(strings.ToLower(base), strings.ToLower(objName)) {
		return base
	}
	return fmt.Sprintf("%s on the %s", base, objName)
}

func (p *Persona) chooseTalkIntent(snapshot *model.WorldSnapshot, focused RetrievedContext, ok bool) *model.TalkIntent {
	if !ok || focused.CurrEvent == nil {
		return nil
	}
	if p.Scratch.ChattingWith != "" || p.Scratch.ActAddress == "" {
		return nil
	}

	subject := focused.CurrEvent.Subject
	if strings.Contains(subject, ":") || subject == p.Name {
		return nil
	}
	target, exists := snapshot.Agents[subject]
	if !exists {
		return nil
	}
	if target.ChattingWith != "" || containsAny(strings.ToLower(target.ActDescription), "sleep", "waiting") {
		return nil
	}
	if value := p.Scratch.ChattingWithBuffer[subject]; value > 0 {
		return nil
	}
	if manhattan(p.Scratch.CurrTile, target.CurrTile) > 2 {
		return nil
	}

	priority := 0.45
	followUpContext, hasFollowUp := p.followUpConversationContext(subject)
	if manhattan(p.Scratch.CurrTile, target.CurrTile) <= 1 {
		priority += 0.25
	}
	if last := p.AMem.GetLastChat(subject); last != nil {
		priority += 0.15
	}
	if len(focused.Events)+len(focused.Thoughts) > 0 {
		priority += 0.1
	}
	if hasFollowUp {
		priority += 0.15
	}
	if containsAny(strings.ToLower(target.ActDescription), "study", "coursework", "work") {
		priority -= 0.1
	}
	if priority < 0.2 {
		return nil
	}

	if decision, usedModel := p.shouldTalkWithModel(subject, focused, followUpContext); usedModel && !decision {
		return nil
	}

	context := focused.CurrEvent.Description
	if hasFollowUp && !strings.Contains(strings.ToLower(context), strings.ToLower(followUpContext)) {
		context = context + " | follow-up: " + followUpContext
	}

	return &model.TalkIntent{
		TargetName:   subject,
		Priority:     priority,
		Context:      context,
		FocusedEvent: &model.ConceptRef{NodeID: focused.CurrEvent.NodeID},
	}
}

func (p *Persona) followUpConversationContext(targetName string) (string, bool) {
	targetLower := strings.ToLower(strings.TrimSpace(targetName))
	if targetLower == "" {
		return "", false
	}
	for _, node := range p.AMem.SeqThought {
		if node == nil {
			continue
		}
		predicate := strings.ToLower(strings.TrimSpace(node.Predicate))
		if predicate != "plan after chat" && predicate != "remember" && predicate != "reflect" {
			continue
		}
		text := strings.TrimSpace(node.EmbeddingKey)
		if text == "" {
			continue
		}
		textLower := strings.ToLower(text)
		if strings.Contains(strings.ToLower(node.Object), targetLower) ||
			strings.Contains(strings.ToLower(node.Subject), targetLower) ||
			strings.Contains(textLower, targetLower) {
			return text, true
		}
	}
	return "", false
}

func (p *Persona) chooseWaitReaction(snapshot *model.WorldSnapshot, focused RetrievedContext, ok bool) (*model.ActionFields, *model.SchedulePatch) {
	if !ok || focused.CurrEvent == nil {
		return nil, nil
	}
	if p.Scratch.ChattingWith != "" || strings.Contains(p.Scratch.ActAddress, "<waiting>") {
		return nil, nil
	}
	if p.Scratch.CurrTile == nil || p.Scratch.ActAddress == "" || p.Scratch.ActDescription == "" || len(p.Scratch.PlannedPath) == 0 {
		return nil, nil
	}
	if containsAny(strings.ToLower(p.Scratch.ActDescription), "sleep") || p.Scratch.CurrTime.Hour() == 23 {
		return nil, nil
	}

	subject := focused.CurrEvent.Subject
	if strings.Contains(subject, ":") || subject == p.Name {
		return nil, nil
	}
	target, exists := snapshot.Agents[subject]
	if !exists {
		return nil, nil
	}
	if target.ActAddress == "" || target.ActDescription == "" || target.ChattingWith != "" {
		return nil, nil
	}
	if containsAny(strings.ToLower(target.ActDescription), "sleep", "waiting") {
		return nil, nil
	}
	if p.Scratch.ActAddress != target.ActAddress {
		return nil, nil
	}

	waitUntil, waitDuration, shouldWait := p.shouldWaitForTarget(subject, target, focused)
	if !shouldWait || waitDuration <= 0 {
		return nil, nil
	}

	description := fmt.Sprintf("waiting to start %s", p.Scratch.ActDescription)
	action := &model.ActionFields{
		Address:      fmt.Sprintf("<waiting> %d %d", p.Scratch.CurrTile.X, p.Scratch.CurrTile.Y),
		Duration:     waitDuration,
		Description:  description,
		Pronunciatio: "⌛",
		Event:        model.EventTriple{Subject: p.Name, Predicate: "waiting to start", Object: p.Scratch.ActDescription},
		StartTime:    p.Scratch.CurrTime,
	}
	patch := p.Scratch.BuildInsertedActionPatch(description, waitDuration, p.Scratch.ActDescription, p.Scratch.ActDuration)
	if !waitUntil.IsZero() && patch != nil && len(patch.NewEntries) > 0 {
		last := patch.NewEntries[len(patch.NewEntries)-1]
		if last.Task == p.Scratch.ActDescription && last.Duration <= 0 {
			patch.NewEntries = patch.NewEntries[:len(patch.NewEntries)-1]
		}
	}
	return action, patch
}

func (p *Persona) shouldWaitForTarget(targetName string, target model.AgentPublicState, focused RetrievedContext) (time.Time, int, bool) {
	waitUntil := target.ActStartTime
	if waitUntil.IsZero() || target.ActDuration <= 0 {
		return time.Time{}, 0, false
	}
	waitUntil = waitUntil.Add(time.Duration(maxInt(0, target.ActDuration-1)) * time.Minute)
	waitDuration := int(waitUntil.Sub(p.Scratch.CurrTime).Minutes()) + 1
	if waitDuration <= 1 {
		return time.Time{}, 0, false
	}

	if decision, usedModel := p.shouldWaitWithModel(targetName, focused, waitDuration); usedModel {
		if !decision {
			return time.Time{}, 0, false
		}
		return waitUntil, waitDuration, true
	}

	if target.ActStartTime.After(p.Scratch.CurrTime) {
		return time.Time{}, 0, false
	}
	if waitDuration > minInt(90, maxInt(15, p.Scratch.ActDuration)) {
		return time.Time{}, 0, false
	}
	if containsAny(strings.ToLower(target.ActDescription), "study", "work", "meal", "breakfast", "lunch", "dinner") {
		return waitUntil, waitDuration, true
	}
	return time.Time{}, 0, false
}

func (p *Persona) shouldWaitWithModel(target string, focused RetrievedContext, waitDuration int) (bool, bool) {
	if focused.CurrEvent == nil {
		return false, false
	}
	memoryHints := []string{}
	for _, node := range append(append([]*memory.ConceptNode{}, focused.Events...), focused.Thoughts...) {
		memoryHints = append(memoryHints, node.EmbeddingKey)
		if len(memoryHints) == 6 {
			break
		}
	}
	prompt := fmt.Sprintf(
		"Persona: %s\nCurrent action: %s\nObserved target: %s\nObserved event: %s\nShared address: %s\nWait duration if waiting: %d minutes\nRelevant memory: %s\nAnswer only yes or no: should %s wait for %s to finish before starting the action?",
		p.Name,
		p.Scratch.ActDescription,
		target,
		focused.CurrEvent.Description,
		p.Scratch.ActAddress,
		waitDuration,
		strings.Join(memoryHints, " | "),
		p.Name,
		target,
	)
	text, ok := p.generateWithModel(
		"wait_decision",
		"You decide whether a simulation character should wait before starting an action. Output only yes or no.",
		prompt,
		0.1,
	)
	if !ok {
		return false, false
	}
	text = strings.ToLower(strings.TrimSpace(text))
	if !strings.HasPrefix(text, "y") && !strings.HasPrefix(text, "n") {
		if p.Models != nil {
			p.Models.RecordFallbackEvent(p.Name, "wait_decision", "schema_mismatch")
		}
		return false, false
	}
	return strings.HasPrefix(text, "y"), true
}

func (p *Persona) shouldTalkWithModel(target string, focused RetrievedContext, followUpContext string) (bool, bool) {
	if focused.CurrEvent == nil {
		return false, false
	}
	memoryHints := []string{}
	for _, node := range append(append([]*memory.ConceptNode{}, focused.Events...), focused.Thoughts...) {
		memoryHints = append(memoryHints, node.EmbeddingKey)
		if len(memoryHints) == 6 {
			break
		}
	}
	prompt := fmt.Sprintf(
		"Persona: %s\nCurrent action: %s\nObserved target: %s\nObserved event: %s\nRelevant memory: %s\nFollow-up context: %s\nAnswer only yes or no: should %s start a short conversation right now?",
		p.Name,
		p.Scratch.ActDescription,
		target,
		focused.CurrEvent.Description,
		strings.Join(memoryHints, " | "),
		followUpContext,
		p.Name,
	)
	text, ok := p.generateWithModel(
		"talk_decision",
		"You decide whether a simulation character should start a conversation. Output only yes or no.",
		prompt,
		0.1,
	)
	if !ok {
		return false, false
	}
	text = strings.ToLower(strings.TrimSpace(text))
	if !strings.HasPrefix(text, "y") && !strings.HasPrefix(text, "n") {
		if p.Models != nil {
			p.Models.RecordFallbackEvent(p.Name, "talk_decision", "schema_mismatch")
		}
		return false, false
	}
	return strings.HasPrefix(text, "y"), true
}

func manhattan(a *model.TileCoord, b model.TileCoord) int {
	if a == nil {
		return 999
	}
	dx := a.X - b.X
	if dx < 0 {
		dx = -dx
	}
	dy := a.Y - b.Y
	if dy < 0 {
		dy = -dy
	}
	return dx + dy
}

func parseHour(raw string, pm bool) (int, bool) {
	hour, err := strconv.Atoi(strings.TrimSpace(raw))
	if err == nil {
		if pm && hour < 12 {
			hour += 12
		}
		if !pm && hour == 12 {
			hour = 0
		}
		return hour, true
	}
	return 0, false
}

func defaultString(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

func decodeJSONArray[T any](text string, out *T) error {
	text = strings.TrimSpace(text)
	start := strings.Index(text, "[")
	end := strings.LastIndex(text, "]")
	if start >= 0 && end >= start {
		text = text[start : end+1]
	}
	return json.Unmarshal([]byte(text), out)
}
