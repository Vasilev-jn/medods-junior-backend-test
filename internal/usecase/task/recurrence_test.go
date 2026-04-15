package task

import (
	"testing"
	"time"

	taskdomain "example.com/taskservice/internal/domain/task"
)

func TestNormalizeRecurrenceMonthlyRequiresMatchingScheduledDate(t *testing.T) {
	scheduledAt := time.Date(2026, time.April, 15, 8, 0, 0, 0, time.UTC)

	_, err := normalizeRecurrence(&taskdomain.Recurrence{
		Type:       taskdomain.RecurrenceMonthly,
		DayOfMonth: 20,
	}, scheduledAt)
	if err == nil {
		t.Fatal("expected validation error")
	}
}

func TestNormalizeRecurrenceSpecificDatesRequiresScheduledDateInList(t *testing.T) {
	scheduledAt := time.Date(2026, time.April, 15, 8, 0, 0, 0, time.UTC)

	_, err := normalizeRecurrence(&taskdomain.Recurrence{
		Type:  taskdomain.RecurrenceSpecificDates,
		Dates: []string{"2026-04-20", "2026-04-25"},
	}, scheduledAt)
	if err == nil {
		t.Fatal("expected validation error")
	}
}

func TestRecurrenceOccurrencesDaily(t *testing.T) {
	root := &taskdomain.Task{
		ID:          1,
		Title:       "Daily calls",
		Status:      taskdomain.StatusNew,
		ScheduledAt: time.Date(2026, time.April, 15, 8, 0, 0, 0, time.UTC),
		Recurrence: &taskdomain.Recurrence{
			Type:      taskdomain.RecurrenceDaily,
			EveryDays: 2,
		},
	}

	occurrences, err := recurrenceOccurrences(root, time.Date(2026, time.April, 21, 8, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(occurrences) != 3 {
		t.Fatalf("expected 3 occurrences, got %d", len(occurrences))
	}

	expectedDates := []string{"2026-04-17", "2026-04-19", "2026-04-21"}
	for i, occurrence := range occurrences {
		if occurrence.Format(recurrenceDateLayout) != expectedDates[i] {
			t.Fatalf("expected %s at index %d, got %s", expectedDates[i], i, occurrence.Format(recurrenceDateLayout))
		}
	}
}

func TestRecurrenceOccurrencesMonthlySkipsMissingDayInFebruary(t *testing.T) {
	root := &taskdomain.Task{
		ID:          1,
		Title:       "Monthly report",
		Status:      taskdomain.StatusNew,
		ScheduledAt: time.Date(2026, time.January, 30, 8, 0, 0, 0, time.UTC),
		Recurrence: &taskdomain.Recurrence{
			Type:       taskdomain.RecurrenceMonthly,
			DayOfMonth: 30,
		},
	}

	occurrences, err := recurrenceOccurrences(root, time.Date(2026, time.March, 31, 8, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(occurrences) != 1 {
		t.Fatalf("expected 1 occurrence, got %d", len(occurrences))
	}

	if got := occurrences[0].Format(recurrenceDateLayout); got != "2026-03-30" {
		t.Fatalf("expected 2026-03-30, got %s", got)
	}
}
