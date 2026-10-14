package service

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	"github.com/Sergey-1214/knowledge-base/ai-chat-service/internal/domain"
	"github.com/jackc/pgx/v5"
)

type MessageRepository interface {
	CreateMessage(
		ctx context.Context,
		chatID uuid.UUID,
		text string,
		userID uuid.UUID,
		role string,
	) (*domain.Message, error)
	GetMessage(ctx context.Context, messageID uuid.UUID) (*domain.Message, error)
}

type TransactionManager interface {
	WithTransaction(ctx context.Context, f func(txCtx context.Context) error) error
}

type MessageService struct {
	messageRepository        MessageRepository
	chatRepository           ChatRepository
	generationJobsRepository GenerationJobsRepository
	txManager                TransactionManager
}

func NewMessageService(
	messageRepository MessageRepository,
	chatRepository ChatRepository,
	generationJobsRepository GenerationJobsRepository,
	txManager TransactionManager,
) *MessageService {
	return &MessageService{
		messageRepository:        messageRepository,
		chatRepository:           chatRepository,
		generationJobsRepository: generationJobsRepository,
		txManager:                txManager,
	}
}

func (s *MessageService) CreateUserMessage(ctx context.Context, req domain.CreateMessageRequest) (*domain.Message, error) {
	if _, err := s.chatRepository.GetChat(ctx, req.ChatID, req.AuthorID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("user not participants of chat: %w", err)
		}

		return nil, fmt.Errorf("failed to get chat: %w", err)
	}

	var message *domain.Message
	err := s.txManager.WithTransaction(ctx, func(txCtx context.Context) error {
		userMessage, err := s.messageRepository.CreateMessage(ctx, req.ChatID, req.Text, req.AuthorID, "user")
		if err != nil {
			return fmt.Errorf("failed to create message: %w", err)
		}
		message = userMessage

		assistantMessage, err := s.messageRepository.CreateMessage(ctx, req.ChatID, req.Text, req.AuthorID, "assistant")
		if err != nil {
			return fmt.Errorf("failed to create message: %w", err)
		}

		if err := s.generationJobsRepository.Create(ctx, userMessage.ChatID, userMessage.ID, assistantMessage.ID); err != nil {
			return fmt.Errorf("failed to create generation job repository: %w", err)
		}

		return nil
	})

	if err != nil {
		return nil, err
	}

	return message, nil
}

func (s *MessageService) GetMessage(ctx context.Context, messageID uuid.UUID, userID uuid.UUID) (*domain.Message, error) {
	message, err := s.messageRepository.GetMessage(ctx, messageID)
	if err != nil {
		return nil, fmt.Errorf("failed to get message: %w", err)
	}

	_, err = s.chatRepository.GetChat(ctx, message.ChatID, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("user not a participants of chat: %w", err)
		}
		return nil, fmt.Errorf("failed to get chat: %w", err)
	}

	return message, nil
}
