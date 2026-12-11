package model

type PersonaStateSummary struct {
	ActAddress             string      `json:"act_address"`
	ActDescription         string      `json:"act_description"`
	ActDuration            int         `json:"act_duration"`
	Currently              string      `json:"currently"`
	DailyPlanReq           string      `json:"daily_plan_req"`
	ChattingWith           string      `json:"chatting_with"`
	ChatLength             int         `json:"chat_length"`
	PlannedPathLen         int         `json:"planned_path_len"`
	DailyScheduleLen       int         `json:"daily_schedule_len"`
	DailyScheduleSignature string      `json:"daily_schedule_signature"`
	ScheduleCurrentTask    string      `json:"schedule_current_task"`
	ActEvent               EventTriple `json:"act_event"`
	SeqEventLen            int         `json:"seq_event_len"`
	SeqThoughtLen          int         `json:"seq_thought_len"`
	SeqChatLen             int         `json:"seq_chat_len"`
}

type StateSnapshot struct {
	Step       int                            `json:"step"`
	CurrTime   string                         `json:"curr_time"`
	Personas   map[string]PersonaStateSummary `json:"personas"`
	ModelUsage ModelUsageSummary              `json:"model_usage"`
}
