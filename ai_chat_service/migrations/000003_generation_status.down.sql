DROP INDEX messages_history_idx;
ALTER TABLE messages DROP COLUMN sequence;
DROP INDEX generation_jobs_claim_idx;
DROP INDEX generation_jobs_chat_status_idx;
ALTER TABLE generation_jobs DROP COLUMN available_at;
ALTER TABLE generation_jobs DROP CONSTRAINT generation_jobs_chat_fkey;
ALTER TABLE generation_jobs
    ALTER COLUMN started_at TYPE TIMESTAMP,
    ALTER COLUMN completed_at TYPE TIMESTAMP;
ALTER TABLE generation_jobs DROP CONSTRAINT generation_jobs_pkey;
ALTER TABLE messages DROP COLUMN status;
