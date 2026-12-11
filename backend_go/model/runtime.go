package model

import (
	"fmt"
	"strings"
)

const (
	RunModeStandard = "standard"
	RunModeResearch = "research"

	RunStatusReady            = "ready"
	RunStatusDegradedRejected = "degraded_rejected"
)

type ModelFallbackSummary struct {
	Component string `json:"component"`
	Reason    string `json:"reason"`
	Count     int    `json:"count"`
}

type ModelFallbackEvent struct {
	Step      int    `json:"step"`
	CurrTime  string `json:"curr_time,omitempty"`
	Persona   string `json:"persona,omitempty"`
	Component string `json:"component"`
	Reason    string `json:"reason"`
}

type ModelUsageSummary struct {
	Provider                        string                 `json:"provider"`
	ChatModel                       string                 `json:"chat_model"`
	EmbeddingModel                  string                 `json:"embedding_model"`
	EmbeddingMode                   string                 `json:"embedding_mode"`
	GenerateRequests                int                    `json:"generate_requests"`
	GenerateSuccesses               int                    `json:"generate_successes"`
	GenerateFailures                int                    `json:"generate_failures"`
	GenerateUnsupported             int                    `json:"generate_unsupported"`
	EmbeddingRequests               int                    `json:"embedding_requests"`
	EmbeddingProviderResponses      int                    `json:"embedding_provider_responses"`
	EmbeddingDeterministicResponses int                    `json:"embedding_deterministic_responses"`
	EmbeddingFailures               int                    `json:"embedding_failures"`
	Fallbacks                       []ModelFallbackSummary `json:"fallbacks,omitempty"`
	Degraded                        bool                   `json:"degraded"`
	DegradationReasons              []string               `json:"degradation_reasons,omitempty"`
}

type StepModelDiagnostics struct {
	Step            int                  `json:"step"`
	CurrTime        string               `json:"curr_time"`
	Events          []ModelFallbackEvent `json:"events,omitempty"`
	CumulativeUsage ModelUsageSummary    `json:"cumulative_usage"`
}

type RunPolicyViolation struct {
	Mode    string   `json:"mode"`
	Step    int      `json:"step"`
	Reasons []string `json:"reasons"`
}

func (e *RunPolicyViolation) Error() string {
	if e == nil {
		return ""
	}
	if len(e.Reasons) == 0 {
		return fmt.Sprintf("%s run rejected at step %d", NormalizeRunMode(e.Mode), e.Step)
	}
	return fmt.Sprintf("%s run rejected at step %d: %s", NormalizeRunMode(e.Mode), e.Step, strings.Join(e.Reasons, "; "))
}

func NormalizeRunMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "", RunModeStandard:
		return RunModeStandard
	case RunModeResearch:
		return RunModeResearch
	default:
		return RunModeStandard
	}
}

func IsPlannerCriticalComponent(component string) bool {
	switch strings.TrimSpace(component) {
	case "daily_requirements",
		"hourly_schedule",
		"task_decomposition",
		"action_sector",
		"action_arena",
		"action_object",
		"wait_decision",
		"talk_decision":
		return true
	default:
		return false
	}
}
