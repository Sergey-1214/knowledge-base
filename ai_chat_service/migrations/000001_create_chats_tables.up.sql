
CREATE TABLE chats(
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL,
    name VARCHAR(256)NOT NULL DEFAULT 'Новый чат',
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

CREATE TABLE messages(
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    role VARCHAR(256) NOT NULL,
    chat_id UUID NOT NULL,
    message TEXT NOT NULL,
    author_id UUID,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    CONSTRAINT fk_chats
        FOREIGN KEY (chat_id) 
        REFERENCES chats(id)
        ON DELETE CASCADE
);
