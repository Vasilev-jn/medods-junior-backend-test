package handlers

import (
	"time"

	taskdomain "example.com/taskservice/internal/domain/task"
)

type taskMutationDTO struct {
	Title           string                 `json:"title"`
	Description     string                 `json:"description"`
	Status          taskdomain.Status      `json:"status"`
	ScheduledAt     *time.Time             `json:"scheduled_at,omitempty"`
	Recurrence      *taskdomain.Recurrence `json:"recurrence,omitempty"`
	ClearRecurrence bool                   `json:"clear_recurrence,omitempty"`
}

type taskDTO struct {
	ID                 int64                  `json:"id"`
	Title              string                 `json:"title"`
	Description        string                 `json:"description"`
	Status             taskdomain.Status      `json:"status"`
	ScheduledAt        time.Time              `json:"scheduled_at"`
	Recurrence         *taskdomain.Recurrence `json:"recurrence,omitempty"`
	IsGenerated        bool                   `json:"is_generated"`
	RecurrenceParentID *int64                 `json:"recurrence_parent_id,omitempty"`
	CreatedAt          time.Time              `json:"created_at"`
	UpdatedAt          time.Time              `json:"updated_at"`
}

func newTaskDTO(task *taskdomain.Task) taskDTO {
	return taskDTO{
		ID:                 task.ID,
		Title:              task.Title,
		Description:        task.Description,
		Status:             task.Status,
		ScheduledAt:        task.ScheduledAt,
		Recurrence:         task.Recurrence,
		IsGenerated:        task.IsGenerated(),
		RecurrenceParentID: task.RecurrenceParentID,
		CreatedAt:          task.CreatedAt,
		UpdatedAt:          task.UpdatedAt,
	}
}
