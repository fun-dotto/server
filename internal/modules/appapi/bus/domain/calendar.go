package domain

import "time"

const (
	// CalendarDateAdded は GTFS exception_type=1（運行追加）。
	CalendarDateAdded = 1
	// CalendarDateRemoved は GTFS exception_type=2（運休）。
	CalendarDateRemoved = 2
)

// Calendar は運行日カレンダー。
type Calendar struct {
	ServiceID string
	Monday    bool
	Tuesday   bool
	Wednesday bool
	Thursday  bool
	Friday    bool
	Saturday  bool
	Sunday    bool
	StartDate time.Time
	EndDate   time.Time
}

// CalendarDate はカレンダー例外日。
type CalendarDate struct {
	ServiceID     string
	Date          time.Time
	ExceptionType int
}

// RunsOnWeekday は指定曜日に運行するかを返す。
func (c Calendar) RunsOnWeekday(weekday time.Weekday) bool {
	switch weekday {
	case time.Monday:
		return c.Monday
	case time.Tuesday:
		return c.Tuesday
	case time.Wednesday:
		return c.Wednesday
	case time.Thursday:
		return c.Thursday
	case time.Friday:
		return c.Friday
	case time.Saturday:
		return c.Saturday
	case time.Sunday:
		return c.Sunday
	default:
		return false
	}
}

// ActiveServiceIDs は calendars と例外日から、指定日に有効な service_id を返す。
func ActiveServiceIDs(day time.Time, calendars []Calendar, exceptions []CalendarDate) []string {
	day = TruncateDate(day)
	exceptionByService := make(map[string]int, len(exceptions))
	for _, e := range exceptions {
		exceptionByService[e.ServiceID] = e.ExceptionType
	}

	active := make([]string, 0, len(calendars)+len(exceptions))
	seen := make(map[string]struct{}, len(calendars)+len(exceptions))
	add := func(id string) {
		if _, ok := seen[id]; ok {
			return
		}
		seen[id] = struct{}{}
		active = append(active, id)
	}

	for _, c := range calendars {
		switch exceptionByService[c.ServiceID] {
		case CalendarDateRemoved:
			continue
		case CalendarDateAdded:
			add(c.ServiceID)
			continue
		}
		if c.RunsOnWeekday(day.Weekday()) {
			add(c.ServiceID)
		}
	}
	for serviceID, exceptionType := range exceptionByService {
		if exceptionType == CalendarDateAdded {
			add(serviceID)
		}
	}
	return active
}
