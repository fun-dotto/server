package handler

import (
	"context"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/type/date"

	appv1 "github.com/fun-dotto/server/gen/app/v1"
	"github.com/fun-dotto/server/internal/shared/academiccalendar"
)

func TestListBusTripsValidation(t *testing.T) {
	h := New(nil, academiccalendar.Calendar{}, nil, "")
	_, err := h.ListBusTrips(context.Background(), connect.NewRequest(&appv1.ListBusTripsRequest{}))
	wantCode(t, err, connect.CodeInvalidArgument)

	_, err = h.ListBusTrips(context.Background(), connect.NewRequest(&appv1.ListBusTripsRequest{
		Date:      &date.Date{Year: 2026, Month: 2, Day: 30},
		StopId:    "stop-1",
		Direction: appv1.BusTripDirection_BUS_TRIP_DIRECTION_TO_UNIVERSITY,
	}))
	wantCode(t, err, connect.CodeInvalidArgument)

	_, err = h.ListBusTrips(context.Background(), connect.NewRequest(&appv1.ListBusTripsRequest{
		Date:   &date.Date{Year: 2026, Month: 4, Day: 1},
		StopId: "stop-1",
	}))
	wantCode(t, err, connect.CodeInvalidArgument)

	_, err = h.ListBusTrips(context.Background(), connect.NewRequest(&appv1.ListBusTripsRequest{
		Date:      &date.Date{Year: 2026, Month: 4, Day: 1},
		Direction: appv1.BusTripDirection_BUS_TRIP_DIRECTION_TO_UNIVERSITY,
	}))
	wantCode(t, err, connect.CodeInvalidArgument)
}

func TestListBusTimetableStopsValidation(t *testing.T) {
	h := New(nil, academiccalendar.Calendar{}, nil, "")
	_, err := h.ListBusTimetableStops(context.Background(), connect.NewRequest(&appv1.ListBusTimetableStopsRequest{}))
	wantCode(t, err, connect.CodeInvalidArgument)
}
