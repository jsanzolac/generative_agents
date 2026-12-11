package simio

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"generative_agents/backend_go/model"
)

func TestWriteMovementUsesFrontendCompatibleShape(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "movement.json")

	payload := model.MovementPayload{
		Persona: map[string]model.PersonaMovement{
			"Maria Lopez": model.NewPersonaMovement(
				model.TileCoord{X: 58, Y: 9},
				"😴",
				"sleeping @ home",
				nil,
			),
			"Klaus Mueller": model.NewPersonaMovement(
				model.TileCoord{X: 38, Y: 12},
				"💬",
				"chatting @ cafe",
				[]model.ChatMessage{
					{Speaker: "Klaus Mueller", Text: "Hi Maria"},
					{Speaker: "Maria Lopez", Text: "Hi Klaus"},
				},
			),
		},
		Meta: model.MetaInfo{
			CurrTime: "February 13, 2023, 07:25:30",
		},
	}

	client := NewFrontendClient()
	if err := client.WriteMovement(path, payload); err != nil {
		t.Fatalf("write movement: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read movement file: %v", err)
	}

	var decoded map[string]any
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("decode movement payload: %v", err)
	}

	personaSection, ok := decoded["persona"].(map[string]any)
	if !ok {
		t.Fatalf("expected top-level persona key")
	}
	metaSection, ok := decoded["meta"].(map[string]any)
	if !ok {
		t.Fatalf("expected top-level meta key")
	}
	if metaSection["curr_time"] != "February 13, 2023, 07:25:30" {
		t.Fatalf("unexpected curr_time: %#v", metaSection["curr_time"])
	}

	maria, ok := personaSection["Maria Lopez"].(map[string]any)
	if !ok {
		t.Fatalf("expected Maria Lopez movement payload")
	}
	if _, ok := maria["movement"].([]any); !ok {
		t.Fatalf("expected movement to be an array")
	}
	if maria["chat"] != nil {
		t.Fatalf("expected nil chat to serialize as null")
	}

	klaus, ok := personaSection["Klaus Mueller"].(map[string]any)
	if !ok {
		t.Fatalf("expected Klaus Mueller movement payload")
	}
	chat, ok := klaus["chat"].([]any)
	if !ok || len(chat) != 2 {
		t.Fatalf("expected chat rows in frontend payload, got %#v", klaus["chat"])
	}
}
