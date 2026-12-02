PREPARE claim(varchar, varchar) AS
UPDATE tasks
		SET status = $1, worker_id = $2, updated_at = NOW()
		WHERE id = (
			SELECT id
			FROM tasks
			WHERE status = 'QUEUED'
			ORDER BY created_at ASC
			FOR UPDATE SKIP LOCKED
			LIMIT 1
		)
		RETURNING id, type, payload, status, created_at, updated_at;
