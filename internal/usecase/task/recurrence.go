package task

import (
	"fmt"
	"sort"
	"strings"
	"time"

	taskdomain "example.com/taskservice/internal/domain/task"
)

const recurrenceDateLayout = "2006-01-02"

func cloneRecurrence(recurrence *taskdomain.Recurrence) *taskdomain.Recurrence {
	if recurrence == nil {
		return nil
	}

	cloned := *recurrence
	cloned.Dates = append([]string(nil), recurrence.Dates...)

	return &cloned
}

func normalizeRecurrence(recurrence *taskdomain.Recurrence, scheduledAt time.Time) (*taskdomain.Recurrence, error) {
	if recurrence == nil {
		return nil, nil
	}

	normalized := cloneRecurrence(recurrence)
	normalized.Type = taskdomain.RecurrenceType(strings.ToLower(strings.TrimSpace(string(normalized.Type))))

	if !normalized.Type.Valid() {
		return nil, fmt.Errorf("%w: invalid recurrence type", ErrInvalidInput)
	}

	switch normalized.Type {
	case taskdomain.RecurrenceDaily:
		if normalized.EveryDays < 1 {
			return nil, fmt.Errorf("%w: every_days must be greater than zero", ErrInvalidInput)
		}
		if normalized.DayOfMonth != 0 || len(normalized.Dates) != 0 {
			return nil, fmt.Errorf("%w: daily recurrence supports only every_days", ErrInvalidInput)
		}
	case taskdomain.RecurrenceMonthly:
		if normalized.EveryDays != 0 || len(normalized.Dates) != 0 {
			return nil, fmt.Errorf("%w: monthly recurrence supports only day_of_month", ErrInvalidInput)
		}
		if normalized.DayOfMonth == 0 {
			normalized.DayOfMonth = scheduledAt.Day()
		}
		if normalized.DayOfMonth < 1 || normalized.DayOfMonth > 30 {
			return nil, fmt.Errorf("%w: day_of_month must be between 1 and 30", ErrInvalidInput)
		}
		if scheduledAt.Day() != normalized.DayOfMonth {
			return nil, fmt.Errorf("%w: scheduled_at must match day_of_month", ErrInvalidInput)
		}
	case taskdomain.RecurrenceSpecificDates:
		if normalized.EveryDays != 0 || normalized.DayOfMonth != 0 {
			return nil, fmt.Errorf("%w: specific_dates recurrence supports only dates", ErrInvalidInput)
		}
		dates, err := normalizeSpecificDates(normalized.Dates)
		if err != nil {
			return nil, err
		}
		scheduledDate := scheduledAt.UTC().Format(recurrenceDateLayout)
		if !containsString(dates, scheduledDate) {
			return nil, fmt.Errorf("%w: scheduled_at date must be included in recurrence.dates", ErrInvalidInput)
		}
		normalized.Dates = dates
	case taskdomain.RecurrenceOddDays, taskdomain.RecurrenceEvenDays:
		if normalized.EveryDays != 0 || normalized.DayOfMonth != 0 || len(normalized.Dates) != 0 {
			return nil, fmt.Errorf("%w: odd/even recurrence does not accept extra parameters", ErrInvalidInput)
		}
		isEvenDay := scheduledAt.Day()%2 == 0
		if normalized.Type == taskdomain.RecurrenceOddDays && isEvenDay {
			return nil, fmt.Errorf("%w: scheduled_at must fall on an odd day", ErrInvalidInput)
		}
		if normalized.Type == taskdomain.RecurrenceEvenDays && !isEvenDay {
			return nil, fmt.Errorf("%w: scheduled_at must fall on an even day", ErrInvalidInput)
		}
	}

	return normalized, nil
}

func normalizeSpecificDates(rawDates []string) ([]string, error) {
	if len(rawDates) == 0 {
		return nil, fmt.Errorf("%w: dates are required for specific_dates recurrence", ErrInvalidInput)
	}

	unique := make(map[string]struct{}, len(rawDates))
	normalized := make([]string, 0, len(rawDates))
	for _, rawDate := range rawDates {
		date := strings.TrimSpace(rawDate)
		if date == "" {
			return nil, fmt.Errorf("%w: recurrence date cannot be empty", ErrInvalidInput)
		}

		parsed, err := time.Parse(recurrenceDateLayout, date)
		if err != nil {
			return nil, fmt.Errorf("%w: recurrence date %q must use YYYY-MM-DD format", ErrInvalidInput, date)
		}

		formatted := parsed.UTC().Format(recurrenceDateLayout)
		if _, exists := unique[formatted]; exists {
			continue
		}

		unique[formatted] = struct{}{}
		normalized = append(normalized, formatted)
	}

	sort.Strings(normalized)

	return normalized, nil
}

func containsString(items []string, target string) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}

	return false
}

func recurrenceOccurrences(root *taskdomain.Task, horizon time.Time) ([]time.Time, error) {
	if !root.IsRecurringRoot() {
		return nil, nil
	}

	if !horizon.After(root.ScheduledAt) {
		return nil, nil
	}

	switch root.Recurrence.Type {
	case taskdomain.RecurrenceDaily:
		return dailyOccurrences(root.ScheduledAt, root.Recurrence.EveryDays, horizon), nil
	case taskdomain.RecurrenceMonthly:
		return monthlyOccurrences(root.ScheduledAt, root.Recurrence.DayOfMonth, horizon), nil
	case taskdomain.RecurrenceSpecificDates:
		return specificDateOccurrences(root.ScheduledAt, root.Recurrence.Dates, horizon)
	case taskdomain.RecurrenceOddDays:
		return parityOccurrences(root.ScheduledAt, horizon, false), nil
	case taskdomain.RecurrenceEvenDays:
		return parityOccurrences(root.ScheduledAt, horizon, true), nil
	default:
		return nil, fmt.Errorf("%w: invalid recurrence type", ErrInvalidInput)
	}
}

func dailyOccurrences(start time.Time, everyDays int, horizon time.Time) []time.Time {
	occurrences := make([]time.Time, 0)
	for candidate := start.AddDate(0, 0, everyDays); !candidate.After(horizon); candidate = candidate.AddDate(0, 0, everyDays) {
		occurrences = append(occurrences, candidate)
	}

	return occurrences
}

func monthlyOccurrences(start time.Time, dayOfMonth int, horizon time.Time) []time.Time {
	occurrences := make([]time.Time, 0)
	monthCursor := time.Date(start.Year(), start.Month(), 1, start.Hour(), start.Minute(), start.Second(), start.Nanosecond(), time.UTC)
	for {
		candidate, ok := monthOccurrence(monthCursor.Year(), monthCursor.Month(), dayOfMonth, start)
		if ok && candidate.After(start) {
			if candidate.After(horizon) {
				return occurrences
			}

			occurrences = append(occurrences, candidate)
		}

		monthCursor = monthCursor.AddDate(0, 1, 0)
		if monthCursor.After(horizon) {
			return occurrences
		}
	}
}

func monthOccurrence(year int, month time.Month, dayOfMonth int, clockSource time.Time) (time.Time, bool) {
	candidate := time.Date(year, month, dayOfMonth, clockSource.Hour(), clockSource.Minute(), clockSource.Second(), clockSource.Nanosecond(), time.UTC)
	if candidate.Month() != month {
		return time.Time{}, false
	}

	return candidate, true
}

func specificDateOccurrences(start time.Time, dates []string, horizon time.Time) ([]time.Time, error) {
	occurrences := make([]time.Time, 0, len(dates))
	for _, rawDate := range dates {
		parsed, err := time.Parse(recurrenceDateLayout, rawDate)
		if err != nil {
			return nil, fmt.Errorf("%w: recurrence date %q must use YYYY-MM-DD format", ErrInvalidInput, rawDate)
		}

		candidate := time.Date(parsed.Year(), parsed.Month(), parsed.Day(), start.Hour(), start.Minute(), start.Second(), start.Nanosecond(), time.UTC)
		if !candidate.After(start) || candidate.After(horizon) {
			continue
		}

		occurrences = append(occurrences, candidate)
	}

	return occurrences, nil
}

func parityOccurrences(start time.Time, horizon time.Time, even bool) []time.Time {
	occurrences := make([]time.Time, 0)
	for candidate := start.AddDate(0, 0, 1); !candidate.After(horizon); candidate = candidate.AddDate(0, 0, 1) {
		if even && candidate.Day()%2 != 0 {
			continue
		}
		if !even && candidate.Day()%2 == 0 {
			continue
		}

		occurrences = append(occurrences, candidate)
	}

	return occurrences
}
