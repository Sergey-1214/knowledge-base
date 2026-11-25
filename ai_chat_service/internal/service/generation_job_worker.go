package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"
	"uuid"

	"github.com/Sergey-1214/knowledge-base/ai-chat-service/internal/domain"
	"github.com/Sergey-1214/knowledge-base/subscription-service/quota"
)

const maxGenerationJobAttempts int64 = 3

type GenerationJobsRepository interface {
	Create(ctx context.Context, chatID, userMessageID, assistantMessageID uuid.UUID) error
	ClaimPending(ctx context.Context) (*domain.GenerationJob, error)
	MarkFailed(ctx context.Context, id uuid.UUID, attempts int64, jobErr string) error
	MarkAsPending(ctx context.Context, id uuid.UUID, attempts int64, jobErr string) error
	MarkAsDone(ctx context.Context, id uuid.UUID, attempts int64) error
}

type LLMClient interface {
	Chat(ctx context.Context, messages []domain.LLMMessage, maxTokens int64) (string, int64, error)
}

type WorkerProcessServiceClient interface {
	GetSimilarity(ctx context.Context, prompt string, userID uuid.UUID) (*domain.GetSimilarityResponse, error)
}

type MessageEventPublisher interface {
	Publish(ctx context.Context, event domain.MessageEvent) error
}

type GenerationJobsWorker struct {
	generationJobsRepository   GenerationJobsRepository
	messageRepository          MessageRepository
	workerProcessServiceClient WorkerProcessServiceClient
	llmClient                  LLMClient
	txManager                  TransactionManager
	events                     MessageEventPublisher
	quotas                     *quota.Client
}

func NewGenerationJobs(
	generationJobsRepository GenerationJobsRepository,
	messageRepository MessageRepository,
	workerProcessServiceClient WorkerProcessServiceClient,
	llmClient LLMClient,
	txManager TransactionManager,
	events MessageEventPublisher,
	quotas *quota.Client,
) *GenerationJobsWorker {
	return &GenerationJobsWorker{
		generationJobsRepository:   generationJobsRepository,
		messageRepository:          messageRepository,
		workerProcessServiceClient: workerProcessServiceClient,
		llmClient:                  llmClient,
		txManager:                  txManager,
		events:                     events,
		quotas:                     quotas,
	}
}

func (w *GenerationJobsWorker) Run(ctx context.Context, workerCount int) {
	var wg sync.WaitGroup
	for range workerCount {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ticker := time.NewTicker(time.Second)
			defer ticker.Stop()
			for {
				if err := w.processNext(ctx); err != nil && !errors.Is(err, context.Canceled) {
					slog.Warn("generation job failed", "error", err)
				}
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
				}
			}
		}()
	}
	wg.Wait()
}

func (w *GenerationJobsWorker) processNext(ctx context.Context) error {
	job, err := w.generationJobsRepository.ClaimPending(ctx)
	if err != nil || job == nil {
		return err
	}

	jobCtx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	var response string
	if job.Attempts > maxGenerationJobAttempts {
		err = fmt.Errorf("generation job exceeded %d attempts after a worker interruption", maxGenerationJobAttempts)
	} else {
		response, err = w.generate(jobCtx, job)
	}
	if err == nil {
		err = w.txManager.WithTransaction(jobCtx, func(txCtx context.Context) error {
			if err := w.generationJobsRepository.MarkAsDone(txCtx, job.ID, job.Attempts); err != nil {
				return err
			}
			if err := w.messageRepository.UpdateAssistant(txCtx, job.AssistantMessageID, response, "ready"); err != nil {
				return err
			}
			return w.events.Publish(txCtx, domain.MessageEvent{
				ChatID: job.ChatID, MessageID: job.AssistantMessageID, Status: "ready",
			})
		})
		if err == nil || errors.Is(err, domain.ErrJobLeaseLost) {
			return err
		}
	}

	statusCtx, statusCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer statusCancel()
	if job.Attempts < maxGenerationJobAttempts {
		if statusErr := w.generationJobsRepository.MarkAsPending(statusCtx, job.ID, job.Attempts, err.Error()); statusErr != nil {
			return fmt.Errorf("generation: %v; schedule retry: %w", err, statusErr)
		}
		return fmt.Errorf("generation will retry: %w", err)
	}
	statusErr := w.txManager.WithTransaction(statusCtx, func(txCtx context.Context) error {
		if err := w.generationJobsRepository.MarkFailed(txCtx, job.ID, job.Attempts, err.Error()); err != nil {
			return err
		}
		if err := w.messageRepository.UpdateAssistant(txCtx, job.AssistantMessageID, "", "failed"); err != nil {
			return err
		}
		return w.events.Publish(txCtx, domain.MessageEvent{
			ChatID: job.ChatID, MessageID: job.AssistantMessageID, Status: "failed",
		})
	})
	if statusErr != nil {
		return fmt.Errorf("generation: %v; mark failed: %w", err, statusErr)
	}
	return fmt.Errorf("generation failed permanently: %w", err)
}

func (w *GenerationJobsWorker) generate(ctx context.Context, job *domain.GenerationJob) (string, error) {
	message, err := w.messageRepository.GetMessage(ctx, job.UserMessageID)
	if err != nil {
		return "", fmt.Errorf("get user message: %w", err)
	}
	if message.Role != "user" || message.ChatID != job.ChatID {
		return "", fmt.Errorf("generation job refers to an invalid user message")
	}

	vectors, err := w.workerProcessServiceClient.GetSimilarity(ctx, message.Text, message.AuthorID)
	if err != nil {
		return "", fmt.Errorf("get similar document fragments: %w", err)
	}
	history, err := w.messageRepository.GetReadyHistory(ctx, message.ChatID, message.Sequence, 12)
	if err != nil {
		return "", fmt.Errorf("get chat history: %w", err)
	}

	messages := buildLLMMessages(message.Text, history, vectors)
	// Use a conservative byte budget with room for the provider's chat framing.
	promptBudget := int64(64)
	for _, item := range messages {
		promptBudget += int64(len(item.Content) + len(item.Role) + 16)
	}
	userID := message.AuthorID.String()
	remaining, err := w.quotas.Remaining(ctx, userID, quota.AITokens)
	if err != nil {
		return "", err
	}
	maxTokens := min(int64(2048), remaining-promptBudget)
	if maxTokens <= 0 {
		return "", quota.ErrExhausted
	}
	budget := promptBudget + maxTokens
	requestID := fmt.Sprintf("%s:tokens:%d", job.ID, job.Attempts)
	reservation, err := w.quotas.Reserve(ctx, userID, quota.AITokens, requestID, budget)
	if err != nil {
		return "", err
	}
	defer reservation.Release(ctx)

	response, used, generationErr := w.llmClient.Chat(ctx, messages, maxTokens)
	if used > 0 {
		if err := reservation.Commit(ctx, min(used, budget)); err != nil {
			return "", err
		}
		if used > budget {
			return "", fmt.Errorf("LLM reported %d tokens for a reservation of %d", used, budget)
		}
	}
	if generationErr != nil {
		return "", fmt.Errorf("generate assistant response: %w", generationErr)
	}
	return response, nil
}
