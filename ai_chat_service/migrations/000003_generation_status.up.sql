ALTER TABLE messages
    ADD COLUMN status TEXT NOT NULL DEFAULT 'ready'
        CHECK (status IN ('pending', 'ready', 'failed'));

ALTER TABLE messages
    ADD COLUMN sequence BIGINT GENERATED ALWAYS AS IDENTITY;

ALTER TABLE generation_jobs
    ADD CONSTRAINT generation_jobs_pkey PRIMARY KEY (id);

DELETE FROM generation_jobs AS job
WHERE NOT EXISTS (SELECT 1 FROM chats AS chat WHERE chat.id = job.chat_id);

ALTER TABLE generation_jobs
    ADD CONSTRAINT generation_jobs_chat_fkey FOREIGN KEY (chat_id)
        REFERENCES chats(id) ON DELETE CASCADE;

ALTER TABLE generation_jobs
    ALTER COLUMN started_at TYPE TIMESTAMP WITH TIME ZONE,
    ALTER COLUMN completed_at TYPE TIMESTAMP WITH TIME ZONE;

ALTER TABLE generation_jobs
    ADD COLUMN available_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW();


UPDATE generation_jobs AS job
SET status='pending', attempts=0, error=NULL, started_at=NULL, completed_at=NULL
FROM messages AS assistant, messages AS question
WHERE assistant.id=job.assistant_message_id
  AND question.id=job.user_message_id
  AND (job.status='processed'
       OR (job.status='done' AND assistant.message=question.message));

UPDATE messages AS assistant
SET status='pending', message=''
FROM generation_jobs AS job
WHERE assistant.id=job.assistant_message_id AND job.status='pending';

UPDATE messages AS assistant
SET status='failed', message=''
FROM generation_jobs AS job
WHERE assistant.id=job.assistant_message_id AND job.status='failed';

CREATE INDEX generation_jobs_claim_idx
    ON generation_jobs (status, available_at, created_at);

CREATE INDEX generation_jobs_chat_status_idx
    ON generation_jobs (chat_id, status);

CREATE INDEX messages_history_idx
    ON messages (chat_id, sequence DESC);
