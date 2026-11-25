package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"uuid"

	"github.com/Sergey-1214/knowledge-base/ai-chat-service/internal/domain"
	"github.com/Sergey-1214/knowledge-base/subscription-service/quota"
	googleuuid "github.com/google/uuid"
)

type MessageRepository interface {
	CreateMessage(
		ctx context.Context,
		chatID uuid.UUID,
		text string,
		userID uuid.UUID,
		role string,
		status string,
	) (*domain.Message, error)
	GetMessage(ctx context.Context, messageID uuid.UUID) (*domain.Message, error)
	UpdateAssistant(ctx context.Context, messageID uuid.UUID, text, status string) error
	GetReadyHistory(ctx context.Context, chatID uuid.UUID, beforeSequence int64, limit int) ([]domain.Message, error)
}

type TransactionManager interface {
	WithTransaction(ctx context.Context, f func(txCtx context.Context) error) error
}

type MessageService struct {
	messageRepository        MessageRepository
	chatRepository           ChatRepository
	generationJobsRepository GenerationJobsRepository
	txManager                TransactionManager
	quotas                   *quota.Client
}

func NewMessageService(
	messageRepository MessageRepository,
	chatRepository ChatRepository,
	generationJobsRepository GenerationJobsRepository,
	txManager TransactionManager,
	quotas *quota.Client,
) *MessageService {
	return &MessageService{
		messageRepository:        messageRepository,
		chatRepository:           chatRepository,
		generationJobsRepository: generationJobsRepository,
		txManager:                txManager,
		quotas:                   quotas,
	}
}

func (s *MessageService) CreateUserMessage(ctx context.Context, req domain.CreateMessageRequest) (*domain.CreateMessageResponse, error) {
	req.Text = strings.TrimSpace(req.Text)
	if req.ChatID == uuid.Nil() || req.Text == "" {
		return nil, domain.ErrInvalidMessage
	}
	if len([]rune(req.Text)) > 5000 {
		return nil, domain.ErrMessageTooLong
	}
	if _, err := s.chatRepository.GetChat(ctx, req.ChatID, req.AuthorID); err != nil {
		if errors.Is(err, domain.ChatNotFoundErr) {
			return nil, fmt.Errorf("user not participants of chat: %w", err)
		}

		return nil, fmt.Errorf("failed to get chat: %w", err)
	}

	userID := req.AuthorID.String()
	remaining, err := s.quotas.Remaining(ctx, userID, quota.AITokens)
	if err != nil {
		return nil, err
	}
	if remaining == 0 {
		return nil, quota.ErrExhausted
	}
	reservation, err := s.quotas.Reserve(ctx, userID, quota.AIRequests, googleuuid.NewString()+":message", 1)
	if err != nil {
		return nil, err
	}
	defer reservation.Release(ctx)

	var response domain.CreateMessageResponse
	err = s.txManager.WithTransaction(ctx, func(txCtx context.Context) error {
		userMessage, err := s.messageRepository.CreateMessage(txCtx, req.ChatID, req.Text, req.AuthorID, "user", "ready")
		if err != nil {
			return fmt.Errorf("failed to create message: %w", err)
		}
		response.UserMessage = userMessage

		assistantMessage, err := s.messageRepository.CreateMessage(txCtx, req.ChatID, "", req.AuthorID, "assistant", "pending")
		if err != nil {
			return fmt.Errorf("failed to create message: %w", err)
		}
		response.AssistantMessage = assistantMessage

		if err := s.generationJobsRepository.Create(txCtx, userMessage.ChatID, userMessage.ID, assistantMessage.ID); err != nil {
			return fmt.Errorf("failed to create generation job repository: %w", err)
		}

		return reservation.Commit(txCtx, 1)
	})

	if err != nil {
		return nil, err
	}

	return &response, nil
}

func (s *MessageService) GetMessage(ctx context.Context, messageID uuid.UUID, userID uuid.UUID) (*domain.Message, error) {
	message, err := s.messageRepository.GetMessage(ctx, messageID)
	if err != nil {
		return nil, fmt.Errorf("failed to get message: %w", err)
	}

	_, err = s.chatRepository.GetChat(ctx, message.ChatID, userID)
	if err != nil {
		if errors.Is(err, domain.ChatNotFoundErr) {
			return nil, fmt.Errorf("user not a participants of chat: %w", err)
		}
		return nil, fmt.Errorf("failed to get chat: %w", err)
	}

	return message, nil
}
