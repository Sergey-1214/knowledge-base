package service

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	"github.com/Sergey-1214/knowledge-base/ai-chat-service/internal/domain"
	"github.com/jackc/pgx/v5"
)

type ChatRepository interface {
	CreateChat(ctx context.Context, userID uuid.UUID, name *string) (*domain.Chat, error)
	ListChats(ctx context.Context, userID uuid.UUID, limit, offset int64) ([]*domain.Chat, error)
	GetChat(ctx context.Context, chatID uuid.UUID, userID uuid.UUID) (*domain.Chat, error)
	DeleteChat(ctx context.Context, chatID uuid.UUID, userID uuid.UUID) error
	GetChatMessage(
		ctx context.Context,
		chatID uuid.UUID,
		limit int64,
		offset int64,
	) ([]*domain.Message, error)
}

type ChatService struct {
	chatRepository ChatRepository
}

func NewChatService(chatRepository ChatRepository) *ChatService {
	return &ChatService{chatRepository: chatRepository}
}

func (s *ChatService) CreateChat(ctx context.Context, req domain.CreateChatRequest, userID uuid.UUID) (*domain.Chat, error) {
	chat, err := s.chatRepository.CreateChat(ctx, userID, req.Name)
	if err != nil {
		return nil, fmt.Errorf("failed to create chat: %w", err)
	}

	return chat, nil
}

func (s *ChatService) ListChats(ctx context.Context, userID uuid.UUID, limit, offset int64) ([]*domain.Chat, error) {
	chats, err := s.chatRepository.ListChats(ctx, userID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("failed to list chats: %w", err)
	}
	return chats, nil
}

func (s *ChatService) GetChat(ctx context.Context, chatID uuid.UUID, userID uuid.UUID) (*domain.Chat, error) {
	chat, err := s.chatRepository.GetChat(ctx, chatID, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get chat: %w", err)
	}

	return chat, nil
}

func (s *ChatService) DeleteChat(ctx context.Context, chatID uuid.UUID, userID uuid.UUID) error {
	if err := s.chatRepository.DeleteChat(ctx, chatID, userID); err != nil {
		return fmt.Errorf("failed to delete chat: %w", err)
	}

	return nil
}

func (s *ChatService) GetChatMessages(
	ctx context.Context,
	req domain.GetChatMessagesRequest,
	userID uuid.UUID,
) ([]*domain.Message, error) {
	_, err := s.chatRepository.GetChat(ctx, req.ID, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("user is not partisipant of chat: %w", err)
		}
		return nil, fmt.Errorf("faield to get chat: %w", err)
	}

	messages, err := s.chatRepository.GetChatMessage(ctx, req.ID, req.Limit, req.Offset)
	if err != nil {
		return nil, fmt.Errorf("failed to get chat messages: %w", err)
	}

	return messages, nil
}
