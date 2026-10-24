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

func (r *GenerationJobsRepository) ClaimPending(ctx context.Context) (*domain.GenerationJob, error) {
	query := `WITH candidate AS (
		SELECT job.id FROM generation_jobs AS job
		JOIN messages AS current_message ON current_message.id=job.user_message_id
		WHERE ((job.status='pending' AND job.available_at <= NOW())
		   OR (job.status='processing' AND job.started_at < NOW() - INTERVAL '5 minutes'))
		  AND NOT EXISTS (
			SELECT 1 FROM generation_jobs AS earlier
			JOIN messages AS earlier_message ON earlier_message.id=earlier.user_message_id
			WHERE earlier.chat_id=job.chat_id
			  AND earlier_message.sequence < current_message.sequence
			  AND earlier.status IN ('pending', 'processing')
		  )
		ORDER BY current_message.sequence
		FOR UPDATE OF job SKIP LOCKED LIMIT 1
	)
	UPDATE generation_jobs AS job
	SET status='processing', attempts=job.attempts+1, started_at=NOW(), error=NULL
	FROM candidate WHERE job.id=candidate.id
	RETURNING job.id, job.chat_id, job.user_message_id, job.assistant_message_id,
		job.status, job.attempts, COALESCE(job.error, ''), job.created_at,
		job.started_at, job.completed_at`
	var job domain.GenerationJob
	err := r.db(ctx).QueryRow(ctx, query).Scan(
		&job.ID, &job.ChatID, &job.UserMessageID, &job.AssistantMessageID,
		&job.Status, &job.Attempts, &job.Error, &job.CreatedAt,
		&job.StartedAt, &job.CompletedAt,
	)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("claim generation job: %w", err)
	}
	return &job, nil
}

func (r *GenerationJobsRepository) MarkFailed(ctx context.Context, id uuid.UUID, attempts int64, jobErr string) error {
	query := `UPDATE generation_jobs SET status='failed', error=$3, completed_at=NOW()
		WHERE id=$1 AND status='processing' AND attempts=$2`
	return r.updateStatus(ctx, query, id, attempts, jobErr)
}

func (r *GenerationJobsRepository) MarkAsPending(ctx context.Context, id uuid.UUID, attempts int64, jobErr string) error {
	delaySeconds := int64(1) << min(attempts, 5)
	query := `UPDATE generation_jobs
		SET status='pending', error=$3, started_at=NULL,
		    available_at=NOW() + ($4 * INTERVAL '1 second')
		WHERE id=$1 AND status='processing' AND attempts=$2`
	return r.updateStatus(ctx, query, id, attempts, jobErr, delaySeconds)
}

func (r *GenerationJobsRepository) MarkAsDone(ctx context.Context, id uuid.UUID, attempts int64) error {
	query := `UPDATE generation_jobs SET status='done', error=NULL, completed_at=NOW()
		WHERE id=$1 AND status='processing' AND attempts=$2`
	return r.updateStatus(ctx, query, id, attempts)
}

func (r *GenerationJobsRepository) updateStatus(ctx context.Context, query string, args ...any) error {
	result, err := r.db(ctx).Exec(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("update generation job: %w", err)
	}
	if result.RowsAffected() != 1 {
		return domain.ErrJobLeaseLost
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
