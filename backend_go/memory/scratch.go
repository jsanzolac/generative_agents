package memory

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"generative_agents/backend_go/model"
)

const pythonTimeLayout = "January 02, 2006, 15:04:05"

type Scratch struct {
	VisionR                 int `json:"vision_r"`
	AttBandwidth            int `json:"att_bandwidth"`
	Retention               int `json:"retention"`
	CurrTime                time.Time
	CurrTile                *model.TileCoord      `json:"curr_tile"`
	DailyPlanReq            string                `json:"daily_plan_req"`
	Name                    string                `json:"name"`
	FirstName               string                `json:"first_name"`
	LastName                string                `json:"last_name"`
	Age                     int                   `json:"age"`
	Innate                  string                `json:"innate"`
	Learned                 string                `json:"learned"`
	Currently               string                `json:"currently"`
	Lifestyle               string                `json:"lifestyle"`
	LivingArea              string                `json:"living_area"`
	ConceptForget           int                   `json:"concept_forget"`
	DailyReflectionTime     int                   `json:"daily_reflection_time"`
	DailyReflectionSize     int                   `json:"daily_reflection_size"`
	OverlapReflectTH        int                   `json:"overlap_reflect_th"`
	KWStrgEventReflectTH    int                   `json:"kw_strg_event_reflect_th"`
	KWStrgThoughtReflectTH  int                   `json:"kw_strg_thought_reflect_th"`
	RecencyW                float64               `json:"recency_w"`
	RelevanceW              float64               `json:"relevance_w"`
	ImportanceW             float64               `json:"importance_w"`
	RecencyDecay            float64               `json:"recency_decay"`
	ImportanceTriggerMax    int                   `json:"importance_trigger_max"`
	ImportanceTriggerCurr   int                   `json:"importance_trigger_curr"`
	ImportanceEleN          int                   `json:"importance_ele_n"`
	ThoughtCount            int                   `json:"thought_count"`
	DailyReq                []string              `json:"daily_req"`
	FDailySchedule          []model.ScheduleEntry `json:"f_daily_schedule"`
	FDailyScheduleHourlyOrg []model.ScheduleEntry `json:"f_daily_schedule_hourly_org"`
	ActAddress              string                `json:"act_address"`
	ActStartTime            time.Time
	ActDuration             int                 `json:"act_duration"`
	ActDescription          string              `json:"act_description"`
	ActPronunciatio         string              `json:"act_pronunciatio"`
	ActEvent                model.EventTriple   `json:"act_event"`
	ActObjDescription       string              `json:"act_obj_description"`
	ActObjPronunciatio      string              `json:"act_obj_pronunciatio"`
	ActObjEvent             model.EventTriple   `json:"act_obj_event"`
	ChattingWith            string              `json:"chatting_with"`
	Chat                    []model.ChatMessage `json:"chat"`
	ChattingWithBuffer      map[string]int      `json:"chatting_with_buffer"`
	ChattingEndTime         time.Time
	ActPathSet              bool              `json:"act_path_set"`
	PlannedPath             []model.TileCoord `json:"planned_path"`
}

type scratchDisk struct {
	VisionR                 int                   `json:"vision_r"`
	AttBandwidth            int                   `json:"att_bandwidth"`
	Retention               int                   `json:"retention"`
	CurrTime                *string               `json:"curr_time"`
	CurrTile                *model.TileCoord      `json:"curr_tile"`
	DailyPlanReq            string                `json:"daily_plan_req"`
	Name                    string                `json:"name"`
	FirstName               string                `json:"first_name"`
	LastName                string                `json:"last_name"`
	Age                     int                   `json:"age"`
	Innate                  string                `json:"innate"`
	Learned                 string                `json:"learned"`
	Currently               string                `json:"currently"`
	Lifestyle               string                `json:"lifestyle"`
	LivingArea              string                `json:"living_area"`
	ConceptForget           int                   `json:"concept_forget"`
	DailyReflectionTime     int                   `json:"daily_reflection_time"`
	DailyReflectionSize     int                   `json:"daily_reflection_size"`
	OverlapReflectTH        int                   `json:"overlap_reflect_th"`
	KWStrgEventReflectTH    int                   `json:"kw_strg_event_reflect_th"`
	KWStrgThoughtReflectTH  int                   `json:"kw_strg_thought_reflect_th"`
	RecencyW                float64               `json:"recency_w"`
	RelevanceW              float64               `json:"relevance_w"`
	ImportanceW             float64               `json:"importance_w"`
	RecencyDecay            float64               `json:"recency_decay"`
	ImportanceTriggerMax    int                   `json:"importance_trigger_max"`
	ImportanceTriggerCurr   int                   `json:"importance_trigger_curr"`
	ImportanceEleN          int                   `json:"importance_ele_n"`
	ThoughtCount            int                   `json:"thought_count"`
	DailyReq                []string              `json:"daily_req"`
	FDailySchedule          []model.ScheduleEntry `json:"f_daily_schedule"`
	FDailyScheduleHourlyOrg []model.ScheduleEntry `json:"f_daily_schedule_hourly_org"`
	ActAddress              string                `json:"act_address"`
	ActStartTime            *string               `json:"act_start_time"`
	ActDuration             int                   `json:"act_duration"`
	ActDescription          string                `json:"act_description"`
	ActPronunciatio         string                `json:"act_pronunciatio"`
	ActEvent                model.EventTriple     `json:"act_event"`
	ActObjDescription       string                `json:"act_obj_description"`
	ActObjPronunciatio      string                `json:"act_obj_pronunciatio"`
	ActObjEvent             model.EventTriple     `json:"act_obj_event"`
	ChattingWith            string                `json:"chatting_with"`
	Chat                    []model.ChatMessage   `json:"chat"`
	ChattingWithBuffer      map[string]int        `json:"chatting_with_buffer"`
	ChattingEndTime         *string               `json:"chatting_end_time"`
	ActPathSet              bool                  `json:"act_path_set"`
	PlannedPath             []model.TileCoord     `json:"planned_path"`
}

func NewScratch(name string) *Scratch {
	return &Scratch{
		VisionR:                4,
		AttBandwidth:           3,
		Retention:              5,
		Name:                   name,
		ConceptForget:          100,
		DailyReflectionTime:    180,
		DailyReflectionSize:    5,
		OverlapReflectTH:       2,
		KWStrgEventReflectTH:   4,
		KWStrgThoughtReflectTH: 4,
		RecencyW:               1,
		RelevanceW:             1,
		ImportanceW:            1,
		RecencyDecay:           0.99,
		ImportanceTriggerMax:   150,
		ImportanceTriggerCurr:  150,
		ThoughtCount:           5,
		ChattingWithBuffer:     map[string]int{},
	}
}

func LoadScratch(path string) (*Scratch, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var disk scratchDisk
	if err := json.Unmarshal(data, &disk); err != nil {
		return nil, err
	}

	s := NewScratch(disk.Name)
	s.VisionR = disk.VisionR
	s.AttBandwidth = disk.AttBandwidth
	s.Retention = disk.Retention
	s.DailyPlanReq = disk.DailyPlanReq
	s.Name = disk.Name
	s.FirstName = disk.FirstName
	s.LastName = disk.LastName
	s.Age = disk.Age
	s.Innate = disk.Innate
	s.Learned = disk.Learned
	s.Currently = disk.Currently
	s.Lifestyle = disk.Lifestyle
	s.LivingArea = disk.LivingArea
	s.ConceptForget = disk.ConceptForget
	s.DailyReflectionTime = disk.DailyReflectionTime
	s.DailyReflectionSize = disk.DailyReflectionSize
	s.OverlapReflectTH = disk.OverlapReflectTH
	s.KWStrgEventReflectTH = disk.KWStrgEventReflectTH
	s.KWStrgThoughtReflectTH = disk.KWStrgThoughtReflectTH
	s.RecencyW = disk.RecencyW
	s.RelevanceW = disk.RelevanceW
	s.ImportanceW = disk.ImportanceW
	s.RecencyDecay = disk.RecencyDecay
	s.ImportanceTriggerMax = disk.ImportanceTriggerMax
	s.ImportanceTriggerCurr = disk.ImportanceTriggerCurr
	s.ImportanceEleN = disk.ImportanceEleN
	s.ThoughtCount = disk.ThoughtCount
	s.DailyReq = disk.DailyReq
	s.FDailySchedule = disk.FDailySchedule
	s.FDailyScheduleHourlyOrg = disk.FDailyScheduleHourlyOrg
	s.ActAddress = disk.ActAddress
	s.ActDuration = disk.ActDuration
	s.ActDescription = disk.ActDescription
	s.ActPronunciatio = disk.ActPronunciatio
	s.ActEvent = disk.ActEvent
	s.ActObjDescription = disk.ActObjDescription
	s.ActObjPronunciatio = disk.ActObjPronunciatio
	s.ActObjEvent = disk.ActObjEvent
	s.ChattingWith = disk.ChattingWith
	s.Chat = disk.Chat
	s.ChattingWithBuffer = disk.ChattingWithBuffer
	if s.ChattingWithBuffer == nil {
		s.ChattingWithBuffer = map[string]int{}
	}
	s.ActPathSet = disk.ActPathSet
	s.PlannedPath = disk.PlannedPath
	s.CurrTile = disk.CurrTile

	if disk.CurrTime != nil && *disk.CurrTime != "" {
		s.CurrTime, err = time.Parse(pythonTimeLayout, *disk.CurrTime)
		if err != nil {
			return nil, err
		}
	}
	if disk.ActStartTime != nil && *disk.ActStartTime != "" {
		s.ActStartTime, err = time.Parse(pythonTimeLayout, *disk.ActStartTime)
		if err != nil {
			return nil, err
		}
	}
	if disk.ChattingEndTime != nil && *disk.ChattingEndTime != "" {
		s.ChattingEndTime, err = time.Parse(pythonTimeLayout, *disk.ChattingEndTime)
		if err != nil {
			return nil, err
		}
	}

	return s, nil
}

func (s *Scratch) Save(path string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	var currTime *string
	if !s.CurrTime.IsZero() {
		value := s.CurrTime.Format(pythonTimeLayout)
		currTime = &value
	}

	var actStartTime *string
	if !s.ActStartTime.IsZero() {
		value := s.ActStartTime.Format(pythonTimeLayout)
		actStartTime = &value
	}

	var chattingEndTime *string
	if !s.ChattingEndTime.IsZero() {
		value := s.ChattingEndTime.Format(pythonTimeLayout)
		chattingEndTime = &value
	}

	disk := scratchDisk{
		VisionR:                 s.VisionR,
		AttBandwidth:            s.AttBandwidth,
		Retention:               s.Retention,
		CurrTime:                currTime,
		CurrTile:                s.CurrTile,
		DailyPlanReq:            s.DailyPlanReq,
		Name:                    s.Name,
		FirstName:               s.FirstName,
		LastName:                s.LastName,
		Age:                     s.Age,
		Innate:                  s.Innate,
		Learned:                 s.Learned,
		Currently:               s.Currently,
		Lifestyle:               s.Lifestyle,
		LivingArea:              s.LivingArea,
		ConceptForget:           s.ConceptForget,
		DailyReflectionTime:     s.DailyReflectionTime,
		DailyReflectionSize:     s.DailyReflectionSize,
		OverlapReflectTH:        s.OverlapReflectTH,
		KWStrgEventReflectTH:    s.KWStrgEventReflectTH,
		KWStrgThoughtReflectTH:  s.KWStrgThoughtReflectTH,
		RecencyW:                s.RecencyW,
		RelevanceW:              s.RelevanceW,
		ImportanceW:             s.ImportanceW,
		RecencyDecay:            s.RecencyDecay,
		ImportanceTriggerMax:    s.ImportanceTriggerMax,
		ImportanceTriggerCurr:   s.ImportanceTriggerCurr,
		ImportanceEleN:          s.ImportanceEleN,
		ThoughtCount:            s.ThoughtCount,
		DailyReq:                s.DailyReq,
		FDailySchedule:          s.FDailySchedule,
		FDailyScheduleHourlyOrg: s.FDailyScheduleHourlyOrg,
		ActAddress:              s.ActAddress,
		ActStartTime:            actStartTime,
		ActDuration:             s.ActDuration,
		ActDescription:          s.ActDescription,
		ActPronunciatio:         s.ActPronunciatio,
		ActEvent:                s.ActEvent,
		ActObjDescription:       s.ActObjDescription,
		ActObjPronunciatio:      s.ActObjPronunciatio,
		ActObjEvent:             s.ActObjEvent,
		ChattingWith:            s.ChattingWith,
		Chat:                    s.Chat,
		ChattingWithBuffer:      s.ChattingWithBuffer,
		ChattingEndTime:         chattingEndTime,
		ActPathSet:              s.ActPathSet,
		PlannedPath:             s.PlannedPath,
	}

	data, err := json.MarshalIndent(disk, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func ApplySchedulePatch(schedule []model.ScheduleEntry, startIndex, endIndex int, newEntries []model.ScheduleEntry) []model.ScheduleEntry {
	if startIndex < 0 {
		startIndex = 0
	}
	if endIndex < startIndex {
		endIndex = startIndex
	}
	if startIndex > len(schedule) {
		startIndex = len(schedule)
	}
	if endIndex > len(schedule) {
		endIndex = len(schedule)
	}

	updated := make([]model.ScheduleEntry, 0, startIndex+len(newEntries)+(len(schedule)-endIndex))
	updated = append(updated, schedule[:startIndex]...)
	updated = append(updated, newEntries...)
	updated = append(updated, schedule[endIndex:]...)
	return updated
}

func (s *Scratch) ApplyFinalAction(final model.FinalAction) {
	sameAction := s.ActAddress == final.Action.Address &&
		s.ActDescription == final.Action.Description &&
		s.ActDuration == final.Action.Duration &&
		s.ChattingWith == final.Action.ChattingWith &&
		s.ActEvent == final.Action.Event &&
		s.ActObjEvent == final.Action.ObjEvent
	prevStart := s.ActStartTime
	prevPathSet := s.ActPathSet
	prevPath := append([]model.TileCoord(nil), s.PlannedPath...)

	s.ActAddress = final.Action.Address
	s.ActDuration = final.Action.Duration
	s.ActDescription = final.Action.Description
	s.ActPronunciatio = final.Action.Pronunciatio
	s.ActEvent = final.Action.Event

	s.ChattingWith = final.Action.ChattingWith
	s.Chat = final.Action.Chat
	if s.ChattingWithBuffer == nil {
		s.ChattingWithBuffer = map[string]int{}
	}
	for name, value := range final.ChatBufferUpdates {
		s.ChattingWithBuffer[name] = value
	}
	s.ChattingEndTime = final.Action.ChatEndTime

	s.ActObjDescription = final.Action.ObjDescription
	s.ActObjPronunciatio = final.Action.ObjPronunciatio
	s.ActObjEvent = final.Action.ObjEvent
	if sameAction && !prevStart.IsZero() {
		s.ActStartTime = prevStart
		s.ActPathSet = prevPathSet
		s.PlannedPath = prevPath
	} else {
		s.ActStartTime = s.CurrTime
		s.ActPathSet = false
		s.PlannedPath = nil
	}

	if final.SchedulePatch != nil {
		s.FDailySchedule = ApplySchedulePatch(
			s.FDailySchedule,
			final.SchedulePatch.StartIndex,
			final.SchedulePatch.EndIndex,
			final.SchedulePatch.NewEntries,
		)
	}
}

func (s *Scratch) BuildInsertedActionPatch(insertedTask string, insertedDuration int, resumeTask string, resumeDuration int) *model.SchedulePatch {
	if strings.TrimSpace(insertedTask) == "" || insertedDuration <= 0 {
		return nil
	}

	startIndex, endIndex, windowMinutes, ok := s.reactionWindow()
	if !ok {
		index := s.DailyScheduleIndex(0)
		if index < 0 || index > len(s.FDailySchedule) {
			index = len(s.FDailySchedule)
		}
		newEntries := []model.ScheduleEntry{{Task: insertedTask, Duration: insertedDuration}}
		if strings.TrimSpace(resumeTask) != "" && resumeTask != insertedTask {
			if resumeDuration <= 0 {
				resumeDuration = s.ActDuration
			}
			if resumeDuration > 0 {
				newEntries = append(newEntries, model.ScheduleEntry{Task: resumeTask, Duration: resumeDuration})
			}
		}
		return &model.SchedulePatch{
			StartIndex: index,
			EndIndex:   minInt(index+1, len(s.FDailySchedule)),
			NewEntries: newEntries,
		}
	}

	newEntries := []model.ScheduleEntry{{Task: insertedTask, Duration: insertedDuration}}
	resumeTask = strings.TrimSpace(resumeTask)
	if resumeTask != "" && resumeTask != insertedTask {
		remaining := windowMinutes - insertedDuration
		if remaining > 0 {
			newEntries = append(newEntries, model.ScheduleEntry{Task: resumeTask, Duration: remaining})
		}
	}

	return &model.SchedulePatch{
		StartIndex: startIndex,
		EndIndex:   endIndex,
		NewEntries: newEntries,
	}
}

func (s *Scratch) reactionWindow() (int, int, int, bool) {
	if len(s.FDailySchedule) == 0 || len(s.FDailyScheduleHourlyOrg) == 0 {
		return 0, 0, 0, false
	}

	hourIndex := s.HourlyScheduleIndex(0)
	if hourIndex >= len(s.FDailyScheduleHourlyOrg) {
		hourIndex = len(s.FDailyScheduleHourlyOrg) - 1
	}
	if hourIndex < 0 {
		return 0, 0, 0, false
	}

	startMinute := 0
	for idx := 0; idx < hourIndex; idx++ {
		startMinute += s.FDailyScheduleHourlyOrg[idx].Duration
	}

	windowMinutes := s.FDailyScheduleHourlyOrg[hourIndex].Duration
	if windowMinutes < 120 {
		if hourIndex+1 < len(s.FDailyScheduleHourlyOrg) {
			windowMinutes += s.FDailyScheduleHourlyOrg[hourIndex+1].Duration
		} else {
			windowMinutes = maxInt(windowMinutes, 120)
		}
	}
	if windowMinutes <= 0 {
		return 0, 0, 0, false
	}

	endMinute := startMinute + windowMinutes
	durSum := 0
	startIndex := -1
	endIndex := -1
	for idx, entry := range s.FDailySchedule {
		if durSum >= startMinute && startIndex == -1 {
			startIndex = idx
		}
		if durSum >= endMinute && endIndex == -1 {
			endIndex = idx
		}
		durSum += entry.Duration
	}
	if startIndex == -1 {
		startIndex = maxInt(0, len(s.FDailySchedule)-1)
	}
	if endIndex == -1 {
		endIndex = len(s.FDailySchedule)
	}
	return startIndex, endIndex, windowMinutes, true
}

func (s *Scratch) ClearChatStateIfNotChatting() {
	if s.ActEvent.Predicate == "chat with" {
		return
	}

	s.ChattingWith = ""
	s.Chat = nil
	s.ChattingEndTime = time.Time{}
}

func (s *Scratch) CurrentEventAndDesc() model.Event {
	if s.ActAddress == "" {
		return model.Event{Subject: s.Name}
	}
	return model.Event{
		Subject:   s.ActEvent.Subject,
		Predicate: s.ActEvent.Predicate,
		Object:    s.ActEvent.Object,
		Desc:      s.ActDescription,
	}
}

func (s *Scratch) CurrentObjectEventAndDesc() model.Event {
	if s.ActAddress == "" {
		return model.Event{}
	}
	return model.Event{
		Subject:   s.ActAddress,
		Predicate: s.ActObjEvent.Predicate,
		Object:    s.ActObjEvent.Object,
		Desc:      s.ActObjDescription,
	}
}

func (s *Scratch) DailyScheduleIndex(advance int) int {
	if s.CurrTime.IsZero() {
		return 0
	}
	todayMinElapsed := s.CurrTime.Hour()*60 + s.CurrTime.Minute() + advance

	currIndex := 0
	elapsed := 0
	for _, entry := range s.FDailySchedule {
		elapsed += entry.Duration
		if elapsed > todayMinElapsed {
			return currIndex
		}
		currIndex++
	}
	return currIndex
}

func (s *Scratch) HourlyScheduleIndex(advance int) int {
	if s.CurrTime.IsZero() {
		return 0
	}
	todayMinElapsed := s.CurrTime.Hour()*60 + s.CurrTime.Minute() + advance

	currIndex := 0
	elapsed := 0
	for _, entry := range s.FDailyScheduleHourlyOrg {
		elapsed += entry.Duration
		if elapsed > todayMinElapsed {
			return currIndex
		}
		currIndex++
	}
	return currIndex
}

func (s *Scratch) ActionFinished() bool {
	if s.ActAddress == "" {
		return true
	}

	var endTime time.Time
	if s.ChattingWith != "" {
		endTime = s.ChattingEndTime
	} else {
		x := s.ActStartTime
		if x.Second() != 0 {
			x = x.Truncate(time.Minute).Add(time.Minute)
		}
		endTime = x.Add(time.Duration(s.ActDuration) * time.Minute)
	}

	return endTime.Format("15:04:05") == s.CurrTime.Format("15:04:05")
}

func (s *Scratch) Snapshot() model.AgentPublicState {
	buffer := make(map[string]int, len(s.ChattingWithBuffer))
	for name, value := range s.ChattingWithBuffer {
		buffer[name] = value
	}

	path := make([]model.TileCoord, len(s.PlannedPath))
	copy(path, s.PlannedPath)

	currTile := model.TileCoord{}
	if s.CurrTile != nil {
		currTile = *s.CurrTile
	}

	return model.AgentPublicState{
		CurrTile:           currTile,
		ActAddress:         s.ActAddress,
		ActDescription:     s.ActDescription,
		ActStartTime:       s.ActStartTime,
		ActDuration:        s.ActDuration,
		ActEvent:           s.ActEvent,
		ChattingWith:       s.ChattingWith,
		ChattingWithBuffer: buffer,
		PlannedPath:        path,
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
