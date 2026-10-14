package deepseek

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

const modelPath string = "https://api.deepseek.com/chat/completions"

type DeepseekClient struct {
	apiKey string
	client *http.Client
	model  string
}

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type ChatRequest struct {
	Model    string    `json:"model"`
	Messages []Message `json:"messages"`
	Stream   bool      `json:"stream"`
}

type ChatResponse struct {
	Choices []struct {
		Message Message `json:"message"`
	} `json:"choices"`
}

func NewDeepseekClient(apiKey string) *DeepseekClient {
	return &DeepseekClient{
		apiKey: apiKey,
		client: &http.Client{},
	}
}

func (c *DeepseekClient) Chat(
	ctx context.Context,
	messages []Message,
) (string, error) {
	chatReq := ChatRequest{
		Model:    c.model,
		Messages: messages,
		Stream:   false,
	}

	data, err := json.Marshal(chatReq)
	if err != nil {
		return "", fmt.Errorf("failed to marshal ans: %w", err)
	}

	req, err := http.NewRequest(http.MethodGet, modelPath, bytes.NewReader(data))
	if err != nil {
		return "", fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.apiKey)

	resp, err := c.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to send message to llm: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf(
			"deepseek error: status=%d body=%s",
			resp.StatusCode,
			respBody,
		)
	}

	var result ChatResponse

	if err := json.Unmarshal(respBody, &result); err != nil {
		return "", fmt.Errorf("decode response: %w", err)
	}

	if len(result.Choices) == 0 {
		return "", fmt.Errorf("deepseek returned no choices")
	}

	return result.Choices[0].Message.Content, nil
}
