package postgres

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	"github.com/Sergey-1214/knowledge-base/ai-chat-service/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type MessageRepository struct {
	pool *DB
}

func NewMessageRepository(pool *DB) *MessageRepository {
	return &MessageRepository{pool: pool}
}

func (r *MessageRepository) CreateMessage(
	ctx context.Context,
	chatID uuid.UUID,
	text string,
	userID uuid.UUID,
	role string,
	status string,
) (*domain.Message, error) {
	var message domain.Message
	query := `INSERT INTO messages(chat_id, message, author_id, role, status) VALUES ($1, $2, $3, $4, $5)
				RETURNING id, chat_id, author_id, message, created_at, role, status, sequence`
	err := r.db(ctx).QueryRow(ctx, query, chatID, text, userID, role, status).
		Scan(&message.ID, &message.ChatID, &message.AuthorID, &message.Text, &message.CreatedAt, &message.Role, &message.Status, &message.Sequence)
	if err != nil {
		return nil, fmt.Errorf("failed to create message: %w", err)
	}

	return &message, nil
}

func (r *MessageRepository) GetMessage(ctx context.Context, messageID uuid.UUID) (*domain.Message, error) {
	var message domain.Message
	query := `SELECT id, chat_id, author_id, message, created_at, role, status, sequence FROM messages WHERE id=$1`
	err := r.db(ctx).QueryRow(ctx, query, messageID).
		Scan(&message.ID, &message.ChatID, &message.AuthorID, &message.Text, &message.CreatedAt, &message.Role, &message.Status, &message.Sequence)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.MessageNotFoundErr
		}
		return nil, fmt.Errorf("failed to get message: %w", err)
	}

	return &message, nil
}

func (r *MessageRepository) UpdateAssistant(ctx context.Context, messageID uuid.UUID, text, status string) error {
	query := `UPDATE messages SET message=$2, status=$3 WHERE id=$1 AND role='assistant' AND status='pending'`
	result, err := r.db(ctx).Exec(ctx, query, messageID, text, status)
	if err != nil {
		return fmt.Errorf("update assistant message: %w", err)
	}
	if result.RowsAffected() != 1 {
		return fmt.Errorf("update assistant message: %w", domain.MessageNotFoundErr)
	}
	return nil
}

func (r *MessageRepository) GetReadyHistory(
	ctx context.Context,
	chatID uuid.UUID,
	beforeSequence int64,
	limit int,
) ([]domain.Message, error) {
	query := `SELECT id, chat_id, author_id, message, created_at, role, status, sequence
		FROM messages
		WHERE chat_id=$1 AND sequence < $2 AND status='ready'
		ORDER BY sequence DESC LIMIT $3`
	rows, err := r.db(ctx).Query(ctx, query, chatID, beforeSequence, limit)
	if err != nil {
		return nil, fmt.Errorf("get chat history: %w", err)
	}
	defer rows.Close()

	var history []domain.Message
	for rows.Next() {
		var message domain.Message
		if err := rows.Scan(&message.ID, &message.ChatID, &message.AuthorID, &message.Text, &message.CreatedAt, &message.Role, &message.Status, &message.Sequence); err != nil {
			return nil, fmt.Errorf("scan chat history: %w", err)
		}
		history = append(history, message)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read chat history: %w", err)
	}
	for left, right := 0, len(history)-1; left < right; left, right = left+1, right-1 {
		history[left], history[right] = history[right], history[left]
	}
	return history, nil
}

type DBTx interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func (r *MessageRepository) db(ctx context.Context) DBTx {
	tx := ctx.Value(txVal{})
	if tx != nil {
		return tx.(pgx.Tx)
	}

	return r.pool.Pool
}
