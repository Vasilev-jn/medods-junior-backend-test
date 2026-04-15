package task

type RecurrenceType string

const (
	RecurrenceDaily         RecurrenceType = "daily"
	RecurrenceMonthly       RecurrenceType = "monthly"
	RecurrenceSpecificDates RecurrenceType = "specific_dates"
	RecurrenceOddDays       RecurrenceType = "odd_days"
	RecurrenceEvenDays      RecurrenceType = "even_days"
)

type Recurrence struct {
	Type       RecurrenceType `json:"type"`
	EveryDays  int            `json:"every_days,omitempty"`
	DayOfMonth int            `json:"day_of_month,omitempty"`
	Dates      []string       `json:"dates,omitempty"`
}

func (r RecurrenceType) Valid() bool {
	switch r {
	case RecurrenceDaily, RecurrenceMonthly, RecurrenceSpecificDates, RecurrenceOddDays, RecurrenceEvenDays:
		return true
	default:
		return false
	}
}

func (t Task) IsGenerated() bool {
	return t.RecurrenceParentID != nil
}

func (t Task) IsRecurringRoot() bool {
	return t.Recurrence != nil && t.RecurrenceParentID == nil
}
