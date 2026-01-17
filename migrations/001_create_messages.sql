CREATE TABLE IF NOT EXISTS messages (
    id              BIGSERIAL PRIMARY KEY,
    message_id      VARCHAR(64) NOT NULL UNIQUE,
    biz_id          VARCHAR(128) NOT NULL,
    provider        VARCHAR(64) NOT NULL,
    payload         JSONB NOT NULL,
    status          VARCHAR(20) NOT NULL,
    retry_count     INT DEFAULT 0,
    next_retry_at   TIMESTAMP,
    last_error      TEXT,
    created_at      TIMESTAMP DEFAULT NOW(),
    updated_at      TIMESTAMP DEFAULT NOW(),
    CONSTRAINT uk_biz_provider UNIQUE (biz_id, provider)
);

CREATE INDEX IF NOT EXISTS idx_messages_status_next_retry
ON messages(status, next_retry_at)
WHERE status = 'retrying';
