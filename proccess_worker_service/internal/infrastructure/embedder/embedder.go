package embedder

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type OllamaEmbedding struct {
	client    *http.Client
	baseUrl   string
	model     string
	batchSize int
}

func NewOllamaEmbedding(baseURL, model string, timeout time.Duration, batchSize int) *OllamaEmbedding {
	client := &http.Client{
		Timeout: timeout,
	}

	return &OllamaEmbedding{
		client:    client,
		baseUrl:   strings.TrimRight(baseURL, "/"),
		model:     model,
		batchSize: batchSize,
	}
}

type embedRequest struct {
	Model string   `json:"model"`
	Input []string `json:"input"`
}

type embedResponse struct {
	Embeddings [][]float32 `json:"embeddings"`
}

func (s *OllamaEmbedding) Embed(ctx context.Context, text string) ([]float32, error) {
	vectors, err := s.EmbedBatch(ctx, []string{text})
	if err != nil {
		return nil, err
	}
	if len(vectors) != 1 {
		return nil, fmt.Errorf("no one vector for one string")
	}

	return vectors[0], nil
}

func (s *OllamaEmbedding) EmbedBatch(ctx context.Context, texts []string) ([][]float32, error) {
	if len(texts) == 0 {
		return [][]float32{}, nil
	}

	vectors := make([][]float32, 0, len(texts))
	for start := 0; start < len(texts); start += s.batchSize {
		end := min(start+s.batchSize, len(texts))
		batchVectors, err := s.embedBatch(ctx, texts[start:end])
		if err != nil {
			return nil, fmt.Errorf("embed items %d-%d: %w", start, end-1, err)
		}
		vectors = append(vectors, batchVectors...)
	}

	return vectors, nil
}

func (s *OllamaEmbedding) embedBatch(ctx context.Context, texts []string) ([][]float32, error) {
	reqBody := embedRequest{Model: s.model, Input: texts}

	body, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to convert body to json: %w", err)
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		s.baseUrl+"/api/embed",
		bytes.NewReader(body),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("error while send embed request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))

		return nil, fmt.Errorf(
			"ollama embed failed: status=%d body=%s",
			resp.StatusCode,
			string(data),
		)
	}

	var result embedResponse

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	if len(result.Embeddings) != len(texts) {
		return nil, fmt.Errorf(
			"embedding count mismatch: got %d, want %d",
			len(result.Embeddings),
			len(texts),
		)
	}

	return result.Embeddings, nil
}
