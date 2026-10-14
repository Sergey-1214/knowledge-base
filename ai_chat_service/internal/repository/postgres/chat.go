package postgres

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	"github.com/Sergey-1214/knowledge-base/ai-chat-service/internal/domain"
	"github.com/jackc/pgx/v5"
)

type ChatRepository struct {
	db *DB
}

func NewChatRepository(db *DB) *ChatRepository {
	return &ChatRepository{db: db}
}

func (r *ChatRepository) CreateChat(ctx context.Context, userID uuid.UUID, name *string) (*domain.Chat, error) {
	var chat domain.Chat
	query := `INSERT INTO chats(user_id, name) VALUES ($1, $2) RETURNING id, user_id, name, created_at`
	err := r.db.Pool.QueryRow(ctx, query, userID, name).Scan(&chat.ID, &chat.UserID, &chat.Name, &chat.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("failed to create chat: %w", err)
	}

	return &chat, nil
}

func (r *ChatRepository) GetChat(ctx context.Context, chatID uuid.UUID, userID uuid.UUID) (*domain.Chat, error) {
	var chat domain.Chat
	query := `SELECT id, user_id, name, created_at FROM chats WHERE id=$1 AND user_id=$2`
	err := r.db.Pool.QueryRow(ctx, query, chatID, userID).Scan(&chat.ID, &chat.UserID, &chat.Name, &chat.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ChatNotFoundErr
		}
		return nil, fmt.Errorf("failed to create chat: %w", err)
	}

	return &chat, err
}

func (r *ChatRepository) DeleteChat(ctx context.Context, chatID uuid.UUID, userID uuid.UUID) error {
	query := `DELETE FROM chats WHERE id=$1 AND user_id=$2`

	result, err := r.db.Pool.Exec(ctx, query, chatID, userID)
	if err != nil {
		return fmt.Errorf("failed to delete user: %w", err)
	}

	if result.RowsAffected() == 0 {
		return errors.New("chat not found")
	}

	return nil
}

func (r *ChatRepository) GetChatMessage(
	ctx context.Context,
	chatID uuid.UUID,
	limit int64,
	offset int64,
) ([]*domain.Message, error) {
	messages := []*domain.Message{}
	query := `SELECT m.id, m.chat_id, m.author_id, m.message, m.created_at 
				FROM messages m
				WHERE chat_id=$1
				LIMIT $2
				OFFSET $3
			`

	rows, err := r.db.Pool.Query(ctx, query, chatID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("failed to get chat messages: %w", err)
	}

	for rows.Next() {
		var message domain.Message
		if err := rows.Scan(&message.ID, &message.ChatID, &message.AuthorID, &message.Text, &message.CreatedAt); err != nil {
			return nil, fmt.Errorf("failed to get chat message: %w", err)
		}

		messages = append(messages, &message)
	}

	return messages, nil
}
