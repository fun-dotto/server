package domain

import (
	"testing"
	"time"
)

func TestGTFSTimeOnDate(t *testing.T) {
	day := time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)
	got, err := GTFSTimeOnDate(day, "25:30:00")
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, 4, 2, 1, 30, 0, 0, Location)
	if !got.Equal(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
