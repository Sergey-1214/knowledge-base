ALTER TABLE documents
    ADD COLUMN owner_id text;

UPDATE documents
SET owner_id = 'legacy';

ALTER TABLE documents
    ALTER COLUMN owner_id SET NOT NULL;

DROP INDEX documents_ready_created_at_idx;

CREATE INDEX documents_owner_ready_created_at_idx
    ON documents (owner_id, created_at DESC, id DESC)
    WHERE status = 'ready';
