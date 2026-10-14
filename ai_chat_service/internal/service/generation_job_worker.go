package service

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"
	"uuid"

	"github.com/Sergey-1214/knowledge-base/ai-chat-service/internal/domain"
)

var maxGenerationJobAttempt int64 = 3

type GenerationJobsRepository interface {
	Create(
		ctx context.Context,
		chatID uuid.UUID,
		userMessageID uuid.UUID,
		assistantMessageID uuid.UUID,
	) error
	GetUnprocessJobs(ctx context.Context) ([]*domain.GenerationJob, error)
	MarkFailed(ctx context.Context, id uuid.UUID, jobErr string) error
	MarkAsProcessed(ctx context.Context, id uuid.UUID) error
	MarkAsPending(ctx context.Context, id uuid.UUID, attempts int64) error
	MarkAsDone(ctx context.Context, id uuid.UUID) error
}

type HandlerJobResponse struct {
	response string
	err      error
}

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type LLMClient interface {
	Chat(ctx context.Context, messages []Message) (string, error)
}

type WorkerProcessServiceClient interface {
	GetSimilarity(
		ctx context.Context,
		prompt string,
		accessToken string,
	) (*domain.GetSimularityVectorsResponse, error)
}

type GenerationJobsWorker struct {
	generationJobsRepository   GenerationJobsRepository
	messageRepository          MessageRepository
	workerProcessServiceClient WorkerProcessServiceClient
	llmClient                  LLMClient
}

func NewGenerationJobs(
	generationJobsRepository GenerationJobsRepository,
	messageRepository MessageRepository,
	workerProcessServiceClient WorkerProcessServiceClient,
	llmClient LLMClient,
) *GenerationJobsWorker {
	return &GenerationJobsWorker{
		generationJobsRepository:   generationJobsRepository,
		messageRepository:          messageRepository,
		workerProcessServiceClient: workerProcessServiceClient,
		llmClient:                  llmClient,
	}
}

func (w *GenerationJobsWorker) Run(ctx context.Context, workerCount int) (chan string, error) {
	var wg sync.WaitGroup

	results := make(chan string)
	for range workerCount {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				ticker := time.NewTicker(time.Second)
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					resp, err := w.handleUnprocessJobs(ctx)
					if err != nil {
						slog.Warn("failed to handle job", "err", err)
					}

					for _, promt := range resp {
						if promt.err == nil {
							results <- promt.response
						} else {
							slog.Warn("failed to process job", "err", err)
						}
					}
				}
			}
		}()
	}

	go func() {
		wg.Wait()
		close(results)
	}()

	return results, nil
}

func (w *GenerationJobsWorker) markJobIfError(ctx context.Context, job *domain.GenerationJob, jobErr error) error {
	if job.Attempts+1 > 3 {
		if err := w.generationJobsRepository.MarkFailed(ctx, job.ID, jobErr.Error()); err != nil {
			return fmt.Errorf("failed to mark job as failed: %w", err)
		}
	} else {
		if err := w.generationJobsRepository.MarkAsPending(ctx, job.ID, job.Attempts+1); err != nil {
			return fmt.Errorf("failed to mark job as pending: %w", err)
		}
	}

	return nil
}

func (w *GenerationJobsWorker) handleUnprocessJobs(ctx context.Context) ([]*HandlerJobResponse, error) {
	var results []*HandlerJobResponse
	jobs, err := w.generationJobsRepository.GetUnprocessJobs(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get jobs generation jobs: %w", err)
	}

	for _, job := range jobs {
		resp, err := w.handleJob(ctx, job)
		results = append(results, &HandlerJobResponse{response: resp, err: err})
	}

	return results, nil
}

func (w *GenerationJobsWorker) handleJob(ctx context.Context, job *domain.GenerationJob) (string, error) {
	if err := w.generationJobsRepository.MarkAsProcessed(ctx, job.ID); err != nil {
		return "", fmt.Errorf("failed to mark job as processed: %w", err)
	}

	resp, err := w.sendLLM(ctx, job)
	if err != nil {
		if err := w.markJobIfError(ctx, job, err); err != nil {
			return "", fmt.Errorf("failed to change job status: %w", err)
		}
	}

	if err := w.generationJobsRepository.MarkAsDone(ctx, job.ID); err != nil {
		return "", fmt.Errorf("failed to mark job as done: %w", err)
	}

	return resp, nil
}

func (w *GenerationJobsWorker) sendLLM(ctx context.Context, job *domain.GenerationJob) (string, error) {
	message, err := w.messageRepository.GetMessage(ctx, job.UserMessageID)
	if err != nil {
		return "", fmt.Errorf("failed to get message: %w", err)
	}

	accessToken, ok := ctx.Value("access_token").(string)
	if !ok {
		return "", fmt.Errorf("failed to get access token from context")
	}

	simularityVectors, err := w.workerProcessServiceClient.GetSimilarity(ctx, message.Text, accessToken)
	if err != nil {
		return "", fmt.Errorf("failed to get simularity vectors: %w", err)
	}

	prompt := buildPromptWithContext(message.Text, simularityVectors)

	llmPrompt := Message{Role: message.Role, Content: prompt}
	resp, err := w.llmClient.Chat(ctx, []Message{llmPrompt})
	if err != nil {
		return "", fmt.Errorf("failed to get response from llm")
	}

	return resp, nil
}

func buildPromptWithContext(text string, vectors *domain.GetSimularityVectorsResponse) string {
	var prompt strings.Builder
	for _, vector := range vectors.Fragments {
		prompt.WriteString(vector.Text)
	}

	prompt.WriteString("Ответь на следующий вопрос, используя контекст представленный выше: \n")
	prompt.WriteString(text)

	return prompt.String()
}

// pipeline: получаю job -> получаю сообщение -> получаю контекст -> отправлю всё llm -> сохраняю ответ llm -> помечаю, как обработанное
// -> эндпоинт
