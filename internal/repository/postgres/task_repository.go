package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	taskdomain "example.com/taskservice/internal/domain/task"
)

type Repository struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) Create(ctx context.Context, task *taskdomain.Task) (*taskdomain.Task, error) {
	const query = `
		INSERT INTO tasks (title, description, status, scheduled_at, recurrence, recurrence_parent_id, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, title, description, status, scheduled_at, recurrence, recurrence_parent_id, created_at, updated_at
	`

	recurrence, err := marshalRecurrence(task.Recurrence)
	if err != nil {
		return nil, err
	}

	row := r.pool.QueryRow(
		ctx,
		query,
		task.Title,
		task.Description,
		task.Status,
		task.ScheduledAt,
		recurrence,
		task.RecurrenceParentID,
		task.CreatedAt,
		task.UpdatedAt,
	)
	created, err := scanTask(row)
	if err != nil {
		return nil, err
	}

	return created, nil
}

func (r *Repository) CreateGenerated(ctx context.Context, task *taskdomain.Task) error {
	const query = `
		INSERT INTO tasks (title, description, status, scheduled_at, recurrence, recurrence_parent_id, created_at, updated_at)
		VALUES ($1, $2, $3, $4, NULL, $5, $6, $7)
		ON CONFLICT (recurrence_parent_id, scheduled_at) WHERE recurrence_parent_id IS NOT NULL DO NOTHING
	`

	_, err := r.pool.Exec(
		ctx,
		query,
		task.Title,
		task.Description,
		task.Status,
		task.ScheduledAt,
		task.RecurrenceParentID,
		task.CreatedAt,
		task.UpdatedAt,
	)

	return err
}

func (r *Repository) GetByID(ctx context.Context, id int64) (*taskdomain.Task, error) {
	const query = `
		SELECT id, title, description, status, scheduled_at, recurrence, recurrence_parent_id, created_at, updated_at
		FROM tasks
		WHERE id = $1 AND deleted_at IS NULL
	`

	row := r.pool.QueryRow(ctx, query, id)
	found, err := scanTask(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, taskdomain.ErrNotFound
		}

		return nil, err
	}

	return found, nil
}

func (r *Repository) Update(ctx context.Context, task *taskdomain.Task) (*taskdomain.Task, error) {
	const query = `
		UPDATE tasks
		SET title = $1,
			description = $2,
			status = $3,
			scheduled_at = $4,
			recurrence = $5,
			updated_at = $6
		WHERE id = $7 AND deleted_at IS NULL
		RETURNING id, title, description, status, scheduled_at, recurrence, recurrence_parent_id, created_at, updated_at
	`

	recurrence, err := marshalRecurrence(task.Recurrence)
	if err != nil {
		return nil, err
	}

	row := r.pool.QueryRow(
		ctx,
		query,
		task.Title,
		task.Description,
		task.Status,
		task.ScheduledAt,
		recurrence,
		task.UpdatedAt,
		task.ID,
	)
	updated, err := scanTask(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, taskdomain.ErrNotFound
		}

		return nil, err
	}

	return updated, nil
}

func (r *Repository) Delete(ctx context.Context, id int64) error {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	now := time.Now().UTC()

	const markDeletedQuery = `
		UPDATE tasks
		SET deleted_at = $2,
			updated_at = $2
		WHERE id = $1 AND deleted_at IS NULL
		RETURNING recurrence, recurrence_parent_id
	`

	var (
		recurrenceJSON    []byte
		recurrenceParent  *int64
	)

	if err := tx.QueryRow(ctx, markDeletedQuery, id, now).Scan(&recurrenceJSON, &recurrenceParent); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return taskdomain.ErrNotFound
		}

		return err
	}

	if recurrenceParent == nil && len(recurrenceJSON) != 0 {
		const cascadeDeleteQuery = `
			UPDATE tasks
			SET deleted_at = $2,
				updated_at = $2
			WHERE recurrence_parent_id = $1 AND deleted_at IS NULL
		`

		if _, err := tx.Exec(ctx, cascadeDeleteQuery, id, now); err != nil {
			return err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}

	return nil
}

func (r *Repository) List(ctx context.Context) ([]taskdomain.Task, error) {
	const query = `
		SELECT id, title, description, status, scheduled_at, recurrence, recurrence_parent_id, created_at, updated_at
		FROM tasks
		WHERE deleted_at IS NULL
		ORDER BY scheduled_at ASC, id ASC
	`

	rows, err := r.pool.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	tasks := make([]taskdomain.Task, 0)
	for rows.Next() {
		task, err := scanTask(rows)
		if err != nil {
			return nil, err
		}

		tasks = append(tasks, *task)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return tasks, nil
}

func (r *Repository) DeletePlannedGenerated(ctx context.Context, rootID int64, from time.Time) error {
	const query = `
		DELETE FROM tasks
		WHERE recurrence_parent_id = $1
			AND deleted_at IS NULL
			AND status = $2
			AND scheduled_at >= $3
	`

	_, err := r.pool.Exec(ctx, query, rootID, taskdomain.StatusNew, from)

	return err
}

func (r *Repository) ListRecurringRoots(ctx context.Context) ([]taskdomain.Task, error) {
	const query = `
		SELECT id, title, description, status, scheduled_at, recurrence, recurrence_parent_id, created_at, updated_at
		FROM tasks
		WHERE deleted_at IS NULL
			AND recurrence_parent_id IS NULL
			AND recurrence IS NOT NULL
		ORDER BY id ASC
	`

	rows, err := r.pool.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	roots := make([]taskdomain.Task, 0)
	for rows.Next() {
		task, err := scanTask(rows)
		if err != nil {
			return nil, err
		}

		roots = append(roots, *task)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return roots, nil
}

type taskScanner interface {
	Scan(dest ...any) error
}

func scanTask(scanner taskScanner) (*taskdomain.Task, error) {
	var (
		task            taskdomain.Task
		status          string
		recurrenceJSON  []byte
	)

	if err := scanner.Scan(
		&task.ID,
		&task.Title,
		&task.Description,
		&status,
		&task.ScheduledAt,
		&recurrenceJSON,
		&task.RecurrenceParentID,
		&task.CreatedAt,
		&task.UpdatedAt,
	); err != nil {
		return nil, err
	}

	task.Status = taskdomain.Status(status)
	if len(recurrenceJSON) != 0 {
		var recurrence taskdomain.Recurrence
		if err := json.Unmarshal(recurrenceJSON, &recurrence); err != nil {
			return nil, fmt.Errorf("unmarshal recurrence: %w", err)
		}
		task.Recurrence = &recurrence
	}

	return &task, nil
}

func marshalRecurrence(recurrence *taskdomain.Recurrence) ([]byte, error) {
	if recurrence == nil {
		return nil, nil
	}

	raw, err := json.Marshal(recurrence)
	if err != nil {
		return nil, fmt.Errorf("marshal recurrence: %w", err)
	}

	return raw, nil
}
