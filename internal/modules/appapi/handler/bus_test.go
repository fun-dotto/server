package handler

import (
	"context"
	"testing"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/type/date"

	appv1 "github.com/fun-dotto/server/gen/app/v1"
	"github.com/fun-dotto/server/internal/shared/academiccalendar"
	"github.com/fun-dotto/server/internal/shared/model"
)

func TestListBusTripsValidation(t *testing.T) {
	h := New(nil, academiccalendar.Calendar{}, nil, "")
	_, err := h.ListBusTrips(context.Background(), connect.NewRequest(&appv1.ListBusTripsRequest{}))
	wantCode(t, err, connect.CodeInvalidArgument)

	_, err = h.ListBusTrips(context.Background(), connect.NewRequest(&appv1.ListBusTripsRequest{
		Date: &date.Date{Year: 2026, Month: 2, Day: 30},
	}))
	wantCode(t, err, connect.CodeInvalidArgument)
}

func TestListBusTimetableStopsValidation(t *testing.T) {
	h := New(nil, academiccalendar.Calendar{}, nil, "")
	_, err := h.ListBusTimetableStops(context.Background(), connect.NewRequest(&appv1.ListBusTimetableStopsRequest{}))
	wantCode(t, err, connect.CodeInvalidArgument)
}

func TestGtfsTimeOnDate(t *testing.T) {
	day := time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)
	got, err := gtfsTimeOnDate(day, "25:30:00")
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, 4, 2, 1, 30, 0, 0, busLocation)
	if !got.Equal(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestSelectBusTripStops(t *testing.T) {
	stops := []model.StopTime{
		{StopID: "a", Stop: &model.Stop{StopID: "a", StopName: "始発"}},
		{StopID: "14023", Stop: &model.Stop{StopID: "14023", StopName: "未来大"}},
		{StopID: "b", Stop: &model.Stop{StopID: "b", StopName: "経由"}},
		{StopID: "c", Stop: &model.Stop{StopID: "c", StopName: "終着"}},
	}
	got := selectBusTripStops(stops, campusStopIDSet)
	if len(got) != 3 {
		t.Fatalf("len = %d, want 3", len(got))
	}
	if got[0].GetId() != "a" || got[1].GetId() != "14023" || got[2].GetId() != "c" {
		t.Fatalf("unexpected stops: %#v", got)
	}
}

func TestCalendarRunsOnWeekday(t *testing.T) {
	c := model.Calendar{Monday: true, Saturday: true}
	if !calendarRunsOnWeekday(c, time.Monday) {
		t.Fatal("monday should run")
	}
	if calendarRunsOnWeekday(c, time.Tuesday) {
		t.Fatal("tuesday should not run")
	}
	if !calendarRunsOnWeekday(c, time.Saturday) {
		t.Fatal("saturday should run")
	}
}
