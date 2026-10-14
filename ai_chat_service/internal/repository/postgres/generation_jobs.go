package postgres

import (
	"context"
	"fmt"
	"uuid"

	"github.com/Sergey-1214/knowledge-base/ai-chat-service/internal/domain"
	"github.com/jackc/pgx/v5"
)

type GenerationJobsRepository struct {
	pool *DB
}

func NewGenerationJobsRepository(db *DB) *GenerationJobsRepository {
	return &GenerationJobsRepository{pool: db}
}

func (r *GenerationJobsRepository) Create(
	ctx context.Context,
	chatID uuid.UUID,
	userMessageID uuid.UUID,
	assistantMessageID uuid.UUID,
) error {
	query := `INSERT INTO generation_jobs(chat_id, user_message_id, assistant_message_id, status) VALUES ($1, $2, $3, $4)`

	_, err := r.db(ctx).Exec(ctx, query, chatID, userMessageID, assistantMessageID, "pending")
	if err != nil {
		return fmt.Errorf("failed to create llm job: %w", err)
	}

	return nil
}

func (r *GenerationJobsRepository) GetUnprocessJobs(ctx context.Context) ([]*domain.GenerationJob, error) {
	var jobs []*domain.GenerationJob
	query := `SELECT id, chat_id, user_message_id, assistant_message_id,
					 status, attempts, error, created_at, started_at, completed_at 
				FROM generation_jobs
				WHERE status='pending'
				LIMIT 5
				FOR UPDATE SKIP LOCKED;
			 `
	rows, err := r.db(ctx).Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to get unproccess jobs: %w", err)
	}

	for rows.Next() {
		var job domain.GenerationJob
		err := rows.Scan(&job.ID, &job.ChatID, &job.UserMessageID, &job.AssistantMessageID, &job.Status,
			&job.Attempts, &job.Error, &job.CreatedAt, &job.StartedAt, &job.CompletedAt)
		if err != nil {
			return nil, fmt.Errorf("failed to get unprocessed jobs: %w", err)
		}
	}

	return jobs, nil
}

func (r *GenerationJobsRepository) MarkFailed(ctx context.Context, id uuid.UUID, jobErr string) error {
	query := `UPDATE generation_jobs SET status='failed', error=$1`
	if _, err := r.db(ctx).Exec(ctx, query, jobErr); err != nil {
		return fmt.Errorf("failed to mark job as failed: %w", err)
	}

	return nil
}

func (r *GenerationJobsRepository) MarkAsProcessed(ctx context.Context, id uuid.UUID) error {
	query := `UPDATE generation_jobs SET status='processed'`
	if _, err := r.db(ctx).Exec(ctx, query); err != nil {
		return fmt.Errorf("failed to mark job as processed: %w", err)
	}

	return nil
}

func (r *GenerationJobsRepository) MarkAsPending(ctx context.Context, id uuid.UUID, attempts int64) error {
	query := `UPDATE generation_jobs SET status='pending', attempts=$1`
	if _, err := r.db(ctx).Exec(ctx, query, attempts); err != nil {
		return fmt.Errorf("failed to mark pending")
	}

	return nil
}

func (r *GenerationJobsRepository) MarkAsDone(ctx context.Context, id uuid.UUID) error {
	query := `UPDATE generation_jobs SET status='done'`
	if _, err := r.db(ctx).Exec(ctx, query); err != nil {
		return fmt.Errorf("failed to mark job as done")
	}

	return nil
}

func (r *GenerationJobsRepository) db(ctx context.Context) DBTx {
	tx := ctx.Value(txVal{})
	if tx != nil {
		return tx.(pgx.Tx)
	}

	return r.pool.Pool
}
