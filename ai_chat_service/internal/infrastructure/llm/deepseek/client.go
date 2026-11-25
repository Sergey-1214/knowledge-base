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
	Model     string              `json:"model"`
	Messages  []domain.LLMMessage `json:"messages"`
	Stream    bool                `json:"stream"`
	MaxTokens int64               `json:"max_tokens"`
}

type ChatResponse struct {
	Usage struct {
		TotalTokens int64 `json:"total_tokens"`
	} `json:"usage"`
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
	maxTokens int64,
) (string, int64, error) {
	chatReq := ChatRequest{
		Model:     c.model,
		Messages:  messages,
		Stream:    false,
		MaxTokens: maxTokens,
	}

	data, err := json.Marshal(chatReq)
	if err != nil {
		return "", 0, fmt.Errorf("marshal chat request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/chat/completions", bytes.NewReader(data))
	if err != nil {
		return "", 0, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.apiKey)

	resp, err := c.client.Do(req)
	if err != nil {
		return "", 0, fmt.Errorf("failed to send message to llm: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", 0, fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return "", 0, fmt.Errorf(
			"llm provider error: status=%d body=%s",
			resp.StatusCode,
			respBody,
		)
	}

	var result ChatResponse

	if err := json.Unmarshal(respBody, &result); err != nil {
		return "", 0, fmt.Errorf("decode response: %w", err)
	}

	used := result.Usage.TotalTokens
	if used <= 0 {
		return "", 0, fmt.Errorf("llm provider returned no token usage")
	}
	if len(result.Choices) == 0 {
		return "", used, fmt.Errorf("llm provider returned no choices")
	}
	if reason := result.Choices[0].FinishReason; reason != "" && reason != "stop" {
		return "", used, fmt.Errorf("llm provider stopped with reason %q", reason)
	}
	if strings.TrimSpace(result.Choices[0].Message.Content) == "" {
		return "", used, fmt.Errorf("llm provider returned an empty answer")
	}

	return result.Choices[0].Message.Content, used, nil
}
