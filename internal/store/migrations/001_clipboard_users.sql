CREATE TABLE IF NOT EXISTS clipboard_users (
    token_hash BYTEA PRIMARY KEY CHECK (octet_length(token_hash) = 32),
    content TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);
