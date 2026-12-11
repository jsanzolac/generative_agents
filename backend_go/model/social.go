package model

import (
	"encoding/json"
	"fmt"
	"time"
)

type ChatMessage struct {
	Speaker string
	Text    string
}

func (c ChatMessage) MarshalJSON() ([]byte, error) {
	return json.Marshal([2]string{c.Speaker, c.Text})
}

func (c *ChatMessage) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		*c = ChatMessage{}
		return nil
	}

	var pair [2]string
	if err := json.Unmarshal(data, &pair); err == nil {
		c.Speaker = pair[0]
		c.Text = pair[1]
		return nil
	}

	var obj struct {
		Speaker string `json:"speaker"`
		Text    string `json:"text"`
	}
	if err := json.Unmarshal(data, &obj); err != nil {
		return fmt.Errorf("chat message: %w", err)
	}
	c.Speaker = obj.Speaker
	c.Text = obj.Text
	return nil
}

func ChatRows(chat []ChatMessage) [][]string {
	if chat == nil {
		return nil
	}

	rows := make([][]string, 0, len(chat))
	for _, msg := range chat {
		rows = append(rows, []string{msg.Speaker, msg.Text})
	}
	return rows
}

type ScheduleEntry struct {
	Task     string `json:"task"`
	Duration int    `json:"duration"`
}

func (s ScheduleEntry) MarshalJSON() ([]byte, error) {
	return json.Marshal([2]any{s.Task, s.Duration})
}

func (s *ScheduleEntry) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		*s = ScheduleEntry{}
		return nil
	}

	var pair []any
	if err := json.Unmarshal(data, &pair); err == nil && len(pair) == 2 {
		task, ok := pair[0].(string)
		if !ok {
			return fmt.Errorf("schedule entry task is not a string")
		}
		durationFloat, ok := pair[1].(float64)
		if !ok {
			return fmt.Errorf("schedule entry duration is not numeric")
		}
		s.Task = task
		s.Duration = int(durationFloat)
		return nil
	}

	var obj struct {
		Task     string `json:"task"`
		Duration int    `json:"duration"`
	}
	if err := json.Unmarshal(data, &obj); err != nil {
		return fmt.Errorf("schedule entry: %w", err)
	}
	s.Task = obj.Task
	s.Duration = obj.Duration
	return nil
}

type TalkIntent struct {
	TargetName   string      `json:"target_name"`
	Priority     float64     `json:"priority"`
	Context      string      `json:"context"`
	FocusedEvent *ConceptRef `json:"focused_event"`
}

type ActionFields struct {
	Address         string        `json:"address"`
	Duration        int           `json:"duration"`
	Description     string        `json:"description"`
	Pronunciatio    string        `json:"pronunciatio"`
	Event           EventTriple   `json:"event"`
	ObjDescription  string        `json:"obj_description"`
	ObjPronunciatio string        `json:"obj_pronunciatio"`
	ObjEvent        EventTriple   `json:"obj_event"`
	StartTime       time.Time     `json:"start_time"`
	ChattingWith    string        `json:"chatting_with"`
	Chat            []ChatMessage `json:"chat"`
	ChatEndTime     time.Time     `json:"chat_end_time"`
}

type SchedulePatch struct {
	StartIndex int             `json:"start_index"`
	EndIndex   int             `json:"end_index"`
	NewEntries []ScheduleEntry `json:"new_entries"`
}

type TentativeAction struct {
	PersonaName   string         `json:"persona_name"`
	Action        ActionFields   `json:"action"`
	SchedulePatch *SchedulePatch `json:"schedule_patch"`
	TalkIntent    *TalkIntent    `json:"talk_intent"`
}

type FinalAction struct {
	PersonaName       string         `json:"persona_name"`
	Action            ActionFields   `json:"action"`
	SchedulePatch     *SchedulePatch `json:"schedule_patch"`
	ChatBufferUpdates map[string]int `json:"chat_buffer_updates"`
}

type ConversationPair struct {
	Initiator string `json:"initiator"`
	Target    string `json:"target"`
	Context   string `json:"context"`
}

type ConceptRef struct {
	NodeID string `json:"node_id"`
}
