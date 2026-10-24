package deepseek

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Sergey-1214/knowledge-base/ai-chat-service/internal/domain"
)

type DeepseekClient struct {
	apiKey  string
	client  *http.Client
	model   string
	baseURL string
}

type ChatRequest struct {
	Model    string              `json:"model"`
	Messages []domain.LLMMessage `json:"messages"`
	Stream   bool                `json:"stream"`
}

type ChatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
}

func NewDeepseekClient(apiKey, model, baseURL string) *DeepseekClient {
	return &DeepseekClient{
		apiKey:  apiKey,
		client:  &http.Client{Timeout: 2 * time.Minute},
		model:   model,
		baseURL: strings.TrimRight(baseURL, "/"),
	}
}

func (c *DeepseekClient) Chat(
	ctx context.Context,
	messages []domain.LLMMessage,
) (string, error) {
	chatReq := ChatRequest{
		Model:    c.model,
		Messages: messages,
		Stream:   false,
	}

	data, err := json.Marshal(chatReq)
	if err != nil {
		return "", fmt.Errorf("marshal chat request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/chat/completions", bytes.NewReader(data))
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

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf(
			"llm provider error: status=%d body=%s",
			resp.StatusCode,
			respBody,
		)
	}

	var result ChatResponse

	if err := json.Unmarshal(respBody, &result); err != nil {
		return "", fmt.Errorf("decode response: %w", err)
	}

	if len(result.Choices) == 0 {
		return "", fmt.Errorf("llm provider returned no choices")
	}
	if reason := result.Choices[0].FinishReason; reason != "" && reason != "stop" {
		return "", fmt.Errorf("llm provider stopped with reason %q", reason)
	}
	if strings.TrimSpace(result.Choices[0].Message.Content) == "" {
		return "", fmt.Errorf("llm provider returned an empty answer")
	}

	return result.Choices[0].Message.Content, nil
}
