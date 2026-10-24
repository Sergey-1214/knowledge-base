package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/Sergey-1214/knowledge-base/ai-chat-service/internal/domain"
	"github.com/jackc/pgx/v5"
)

const messageEventChannel = "chat_message_events"

type MessageEventPublisher struct {
	db *DB
}

func NewMessageEventPublisher(db *DB) *MessageEventPublisher {
	return &MessageEventPublisher{db: db}
}

func (p *MessageEventPublisher) Publish(ctx context.Context, event domain.MessageEvent) error {
	payload, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("encode message event: %w", err)
	}
	var connection DBTx = p.db.Pool
	if tx := ctx.Value(txVal{}); tx != nil {
		connection = tx.(pgx.Tx)
	}
	if _, err := connection.Exec(ctx, "SELECT pg_notify($1, $2)", messageEventChannel, string(payload)); err != nil {
		return fmt.Errorf("publish message event: %w", err)
	}
	return nil
}

type MessageEventListener struct {
	db  *DB
	hub interface {
		Publish(domain.MessageEvent)
		DisconnectAll()
	}
}

func NewMessageEventListener(db *DB, hub interface {
	Publish(domain.MessageEvent)
	DisconnectAll()
}) *MessageEventListener {
	return &MessageEventListener{db: db, hub: hub}
}

func (l *MessageEventListener) Run(ctx context.Context) {
	for ctx.Err() == nil {
		if err := l.listen(ctx); err != nil && ctx.Err() == nil {
			l.hub.DisconnectAll()
			slog.Warn("message event listener disconnected", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}

func (l *MessageEventListener) listen(ctx context.Context) error {
	connection, err := l.db.Pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("acquire notification connection: %w", err)
	}
	defer connection.Release()
	if _, err := connection.Exec(ctx, "LISTEN "+messageEventChannel); err != nil {
		return fmt.Errorf("listen to message events: %w", err)
	}
	l.hub.DisconnectAll()
	for ctx.Err() == nil {
		notification, err := connection.Conn().WaitForNotification(ctx)
		if err != nil {
			return fmt.Errorf("wait for message event: %w", err)
		}
		var event domain.MessageEvent
		if err := json.Unmarshal([]byte(notification.Payload), &event); err != nil {
			slog.Warn("invalid message event", "error", err)
			continue
		}
		l.hub.Publish(event)
	}
	return nil
}
