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
) (*domain.Message, error) {
	var message domain.Message
	query := `INSERT INTO messages(chat_id, message, author_id, role) VALUES ($1, $2, $3, $4) 
				RETURNING id, chat_id, author_id, message, created_at, role`
	err := r.db(ctx).QueryRow(ctx, query, chatID, text, userID, role).
		Scan(&message.ID, &message.ChatID, &message.AuthorID, &message.Text, &message.CreatedAt, &message.Role)
	if err != nil {
		return nil, fmt.Errorf("failed to create message: %w", err)
	}

	return &message, nil
}

func (r *MessageRepository) GetMessage(ctx context.Context, messageID uuid.UUID) (*domain.Message, error) {
	var message domain.Message
	query := `SELECT id, chat_id, author_id, message, created_at, role FROM messages WHERE id=$1`
	err := r.db(ctx).QueryRow(ctx, query, messageID).
		Scan(&message.ID, &message.ChatID, &message.AuthorID, &message.Text, &message.CreatedAt, &message.Role)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.MessageNotFoundErr
		}
		return nil, fmt.Errorf("failed to get message: %w", err)
	}

	return &message, nil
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
