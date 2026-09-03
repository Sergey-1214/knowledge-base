DROP INDEX documents_ready_created_at_idx;

ALTER TABLE documents
    DROP COLUMN status;
