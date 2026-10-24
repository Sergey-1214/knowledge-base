
CREATE TABLE generation_jobs (
    id UUID DEFAULT gen_random_uuid(),
    chat_id UUID NOT NULL,
    user_message_id UUID NOT NULL,
    assistant_message_id UUID NOT NULL,
    status TEXT NOT NULL,
    attempts INT NOT NULL DEFAULT 0,
    error TEXT ,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    started_at TIMESTAMP,
    completed_at TIMESTAMP
);