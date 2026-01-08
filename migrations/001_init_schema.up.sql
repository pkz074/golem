CREATE TABLE IF NOT EXISTS tasks (

    id UUID PRIMARY KEY,
    type VARCHAR(255) NOT NULL,
    payload BYTEA,
    status VARCHAR(255) NOT NULL,
    worker_id VARCHAR(255),
    created_at TIMESTAMP NOT NULL,
    updated_at TIMESTAMP NOT NULL
);

CREATE INDEX idx_tasks_status_created ON tasks(status, created_at);