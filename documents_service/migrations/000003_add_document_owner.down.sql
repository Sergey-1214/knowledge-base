DROP INDEX documents_owner_ready_created_at_idx;

CREATE INDEX documents_ready_created_at_idx
    ON documents (created_at DESC, id DESC)
    WHERE status = 'ready';

ALTER TABLE documents
    DROP COLUMN owner_id;
