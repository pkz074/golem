BEGIN;
ALTER TABLE tasks ADD COLUMN attempt integer NOT NULL DEFAULT 0;
ALTER TABLE tasks ADD COLUMN lease_token uuid;
ALTER TABLE tasks ADD COLUMN lease_expires_at timestamptz;

-- Legacy workers cannot acknowledge a fenced attempt. Stop old processes
-- before migrating and make their incomplete work eligible again.
UPDATE tasks SET status = 'QUEUED', worker_id = NULL, updated_at = now()
WHERE status = 'STARTED';

CREATE UNIQUE INDEX idx_tasks_worker_inflight ON tasks(worker_id)
WHERE status IN ('LEASED', 'STARTED') AND lease_token IS NOT NULL;
CREATE INDEX idx_tasks_expiring ON tasks(lease_expires_at)
WHERE status IN ('LEASED', 'STARTED');
COMMIT;
