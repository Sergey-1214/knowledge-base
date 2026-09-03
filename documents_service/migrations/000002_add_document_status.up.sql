ALTER TABLE documents
    ADD COLUMN status text;

UPDATE documents
SET status = 'ready';

ALTER TABLE documents
    ALTER COLUMN status SET NOT NULL,
    ADD CONSTRAINT documents_status_check
        CHECK (status IN ('uploading', 'ready', 'failed'));

CREATE INDEX documents_ready_created_at_idx
    ON documents (created_at DESC, id DESC)
    WHERE status = 'ready';
