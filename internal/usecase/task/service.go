package task

import (
	"context"
	"fmt"
	"strings"
	"time"

	taskdomain "example.com/taskservice/internal/domain/task"
)

type Service struct {
	repo                  Repository
	now                   func() time.Time
	generationHorizonDays int
}

func NewService(repo Repository) *Service {
	return &Service{
		repo:                  repo,
		now:                   func() time.Time { return time.Now().UTC() },
		generationHorizonDays: 30,
	}
}

func (s *Service) Create(ctx context.Context, input CreateInput) (*taskdomain.Task, error) {
	normalized, err := validateCreateInput(input, s.now())
	if err != nil {
		return nil, err
	}

	model := &taskdomain.Task{
		Title:       normalized.Title,
		Description: normalized.Description,
		Status:      normalized.Status,
		ScheduledAt: normalized.ScheduledAt,
		Recurrence:  normalized.Recurrence,
	}
	now := s.now()
	model.CreatedAt = now
	model.UpdatedAt = now

	created, err := s.repo.Create(ctx, model)
	if err != nil {
		return nil, err
	}

	if created.IsRecurringRoot() {
		if err := s.materializeSeries(ctx, created, s.generationHorizon()); err != nil {
			return nil, err
		}
	}

	return created, nil
}

func (s *Service) GetByID(ctx context.Context, id int64) (*taskdomain.Task, error) {
	if id <= 0 {
		return nil, fmt.Errorf("%w: id must be positive", ErrInvalidInput)
	}

	task, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	if task.IsRecurringRoot() {
		if err := s.materializeSeries(ctx, task, s.generationHorizon()); err != nil {
			return nil, err
		}
	}

	return task, nil
}

func (s *Service) Update(ctx context.Context, id int64, input UpdateInput) (*taskdomain.Task, error) {
	if id <= 0 {
		return nil, fmt.Errorf("%w: id must be positive", ErrInvalidInput)
	}

	existing, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	normalized, err := validateUpdateInput(existing, input)
	if err != nil {
		return nil, err
	}

	model := &taskdomain.Task{
		ID:                 id,
		Title:              normalized.Title,
		Description:        normalized.Description,
		Status:             normalized.Status,
		ScheduledAt:        normalized.ScheduledAt,
		Recurrence:         normalized.Recurrence,
		RecurrenceParentID: existing.RecurrenceParentID,
		UpdatedAt:          s.now(),
	}

	updated, err := s.repo.Update(ctx, model)
	if err != nil {
		return nil, err
	}

	if existing.IsRecurringRoot() || updated.IsRecurringRoot() {
		if err := s.repo.DeletePlannedGenerated(ctx, updated.ID, s.now()); err != nil {
			return nil, err
		}

		if updated.IsRecurringRoot() {
			if err := s.materializeSeries(ctx, updated, s.generationHorizon()); err != nil {
				return nil, err
			}
		}
	}

	return updated, nil
}

func (s *Service) Delete(ctx context.Context, id int64) error {
	if id <= 0 {
		return fmt.Errorf("%w: id must be positive", ErrInvalidInput)
	}

	return s.repo.Delete(ctx, id)
}

func (s *Service) List(ctx context.Context) ([]taskdomain.Task, error) {
	if err := s.materializeAllRecurring(ctx, s.generationHorizon()); err != nil {
		return nil, err
	}

	return s.repo.List(ctx)
}

type normalizedTaskInput struct {
	Title       string
	Description string
	Status      taskdomain.Status
	ScheduledAt time.Time
	Recurrence  *taskdomain.Recurrence
}

func validateCreateInput(input CreateInput, now time.Time) (normalizedTaskInput, error) {
	input.Title = strings.TrimSpace(input.Title)
	input.Description = strings.TrimSpace(input.Description)

	if input.Title == "" {
		return normalizedTaskInput{}, fmt.Errorf("%w: title is required", ErrInvalidInput)
	}

	if input.Status == "" {
		input.Status = taskdomain.StatusNew
	}

	if !input.Status.Valid() {
		return normalizedTaskInput{}, fmt.Errorf("%w: invalid status", ErrInvalidInput)
	}

	scheduledAt := now
	if input.ScheduledAt != nil && !input.ScheduledAt.IsZero() {
		scheduledAt = input.ScheduledAt.UTC()
	}

	recurrence, err := normalizeRecurrence(input.Recurrence, scheduledAt)
	if err != nil {
		return normalizedTaskInput{}, err
	}

	return normalizedTaskInput{
		Title:       input.Title,
		Description: input.Description,
		Status:      input.Status,
		ScheduledAt: scheduledAt,
		Recurrence:  recurrence,
	}, nil
}

func validateUpdateInput(existing *taskdomain.Task, input UpdateInput) (normalizedTaskInput, error) {
	input.Title = strings.TrimSpace(input.Title)
	input.Description = strings.TrimSpace(input.Description)

	if input.Title == "" {
		return normalizedTaskInput{}, fmt.Errorf("%w: title is required", ErrInvalidInput)
	}

	if !input.Status.Valid() {
		return normalizedTaskInput{}, fmt.Errorf("%w: invalid status", ErrInvalidInput)
	}

	if input.ClearRecurrence && input.Recurrence != nil {
		return normalizedTaskInput{}, fmt.Errorf("%w: recurrence and clear_recurrence cannot be used together", ErrInvalidInput)
	}

	if existing.IsGenerated() && (input.ClearRecurrence || input.Recurrence != nil) {
		return normalizedTaskInput{}, fmt.Errorf("%w: generated task cannot redefine recurrence", ErrInvalidInput)
	}

	scheduledAt := existing.ScheduledAt.UTC()
	if input.ScheduledAt != nil && !input.ScheduledAt.IsZero() {
		scheduledAt = input.ScheduledAt.UTC()
	}

	recurrence := cloneRecurrence(existing.Recurrence)
	switch {
	case input.ClearRecurrence:
		recurrence = nil
	case input.Recurrence != nil:
		recurrence = input.Recurrence
	}

	normalizedRecurrence, err := normalizeRecurrence(recurrence, scheduledAt)
	if err != nil {
		return normalizedTaskInput{}, err
	}

	return normalizedTaskInput{
		Title:       input.Title,
		Description: input.Description,
		Status:      input.Status,
		ScheduledAt: scheduledAt,
		Recurrence:  normalizedRecurrence,
	}, nil
}

func (s *Service) generationHorizon() time.Time {
	return s.now().AddDate(0, 0, s.generationHorizonDays)
}

func (s *Service) materializeAllRecurring(ctx context.Context, horizon time.Time) error {
	roots, err := s.repo.ListRecurringRoots(ctx)
	if err != nil {
		return err
	}

	for i := range roots {
		if err := s.materializeSeries(ctx, &roots[i], horizon); err != nil {
			return err
		}
	}

	return nil
}

func (s *Service) materializeSeries(ctx context.Context, root *taskdomain.Task, horizon time.Time) error {
	if !root.IsRecurringRoot() {
		return nil
	}

	occurrences, err := recurrenceOccurrences(root, horizon)
	if err != nil {
		return err
	}

	rootID := root.ID
	now := s.now()
	for _, scheduledAt := range occurrences {
		if err := s.repo.CreateGenerated(ctx, &taskdomain.Task{
			Title:              root.Title,
			Description:        root.Description,
			Status:             taskdomain.StatusNew,
			ScheduledAt:        scheduledAt,
			RecurrenceParentID: &rootID,
			CreatedAt:          now,
			UpdatedAt:          now,
		}); err != nil {
			return err
		}
	}

	return nil
}
