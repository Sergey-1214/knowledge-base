package domain

type LLMMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}
