ALTER TABLE tasks
	ADD COLUMN IF NOT EXISTS scheduled_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
	ADD COLUMN IF NOT EXISTS recurrence JSONB NULL,
	ADD COLUMN IF NOT EXISTS recurrence_parent_id BIGINT NULL REFERENCES tasks(id) ON DELETE CASCADE,
	ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ NULL;

CREATE INDEX IF NOT EXISTS idx_tasks_scheduled_at ON tasks (scheduled_at);
CREATE INDEX IF NOT EXISTS idx_tasks_recurrence_parent_id ON tasks (recurrence_parent_id);
CREATE INDEX IF NOT EXISTS idx_tasks_deleted_at ON tasks (deleted_at);

CREATE UNIQUE INDEX IF NOT EXISTS ux_tasks_generated_occurrence
	ON tasks (recurrence_parent_id, scheduled_at)
	WHERE recurrence_parent_id IS NOT NULL;
