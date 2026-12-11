package model

type PersonaMovement struct {
	Movement     [2]int     `json:"movement"`
	Pronunciatio string     `json:"pronunciatio"`
	Description  string     `json:"description"`
	Chat         [][]string `json:"chat"`
}

type MetaInfo struct {
	CurrTime string `json:"curr_time"`
}

type MovementPayload struct {
	Persona map[string]PersonaMovement `json:"persona"`
	Meta    MetaInfo                   `json:"meta"`
}

func NewPersonaMovement(tile TileCoord, pronunciatio, description string, chat []ChatMessage) PersonaMovement {
	return PersonaMovement{
		Movement:     tile.ToArray(),
		Pronunciatio: pronunciatio,
		Description:  description,
		Chat:         ChatRows(chat),
	}
}
