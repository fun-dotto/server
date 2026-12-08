package domain

import (
	"testing"
	"time"
)

func TestCalendarRunsOnWeekday(t *testing.T) {
	c := Calendar{Monday: true, Saturday: true}
	if !c.RunsOnWeekday(time.Monday) {
		t.Fatal("monday should run")
	}
	if c.RunsOnWeekday(time.Tuesday) {
		t.Fatal("tuesday should not run")
	}
	if !c.RunsOnWeekday(time.Saturday) {
		t.Fatal("saturday should run")
	}
}

func TestActiveServiceIDs(t *testing.T) {
	day := time.Date(2026, 4, 6, 0, 0, 0, 0, time.UTC) // Monday
	calendars := []Calendar{
		{ServiceID: "weekday", Monday: true},
		{ServiceID: "removed", Monday: true},
		{ServiceID: "added-only", Monday: false},
	}
	exceptions := []CalendarDate{
		{ServiceID: "removed", ExceptionType: CalendarDateRemoved},
		{ServiceID: "added-only", ExceptionType: CalendarDateAdded},
	}
	got := ActiveServiceIDs(day, calendars, exceptions)
	want := map[string]bool{"weekday": true, "added-only": true}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for _, id := range got {
		if !want[id] {
			t.Fatalf("unexpected service %q in %v", id, got)
		}
	}
}
