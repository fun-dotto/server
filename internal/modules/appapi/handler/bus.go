package handler

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/durationpb"

	appv1 "github.com/fun-dotto/server/gen/app/v1"
	"github.com/fun-dotto/server/internal/modules/appapi/bus/domain"
	busservice "github.com/fun-dotto/server/internal/modules/appapi/bus/service"
	"github.com/fun-dotto/server/internal/shared/rpcerror"
)

// ListBusTrips は指定日・起点・方向のバス運行情報を返す。
func (h *Handler) ListBusTrips(ctx context.Context, req *connect.Request[appv1.ListBusTripsRequest]) (*connect.Response[appv1.ListBusTripsResponse], error) {
	var v rpcerror.Violations
	date, ok := fromProtoDate(req.Msg.GetDate())
	if !ok {
		v.Add("date", "must be a valid date")
	}
	stopID := strings.TrimSpace(req.Msg.GetStopId())
	if stopID == "" {
		v.Add("stop_id", "is required")
	}
	direction, ok := fromProtoBusTripDirection(req.Msg.GetDirection())
	if !ok {
		v.Add("direction", "must be TO_UNIVERSITY or FROM_UNIVERSITY")
	}
	if err := v.Err(errorDomain); err != nil {
		return nil, err
	}
	if h.bus == nil {
		return nil, internalError(ctx, "ListBusTrips", fmt.Errorf("bus service is not configured"))
	}

	details, err := h.bus.ListTripDetails(ctx, date, stopID, direction)
	if err != nil {
		return nil, internalError(ctx, "ListBusTrips", err)
	}

	busTrips := make([]*appv1.BusTrip, 0, len(details))
	for _, detail := range details {
		busTrip, err := toProtoBusTrip(date, detail)
		if err != nil {
			return nil, internalError(ctx, "ListBusTrips", err)
		}
		busTrips = append(busTrips, busTrip)
	}
	return connect.NewResponse(&appv1.ListBusTripsResponse{BusTrips: busTrips}), nil
}

// ListBusStops は起点候補のバス停一覧を返す。
func (h *Handler) ListBusStops(ctx context.Context, _ *connect.Request[appv1.ListBusStopsRequest]) (*connect.Response[appv1.ListBusStopsResponse], error) {
	if h.bus == nil {
		return nil, internalError(ctx, "ListBusStops", fmt.Errorf("bus service is not configured"))
	}
	stops, err := h.bus.ListStops(ctx)
	if err != nil {
		return nil, internalError(ctx, "ListBusStops", err)
	}
	return connect.NewResponse(&appv1.ListBusStopsResponse{
		BusStops: mapSlice(stops, toProtoBusStop),
	}), nil
}

// ListBusTimetableStops は運行ごとの停車情報を返す。
// Request に日付が無いため、基準日は today（JST）とする。
func (h *Handler) ListBusTimetableStops(ctx context.Context, req *connect.Request[appv1.ListBusTimetableStopsRequest]) (*connect.Response[appv1.ListBusTimetableStopsResponse], error) {
	tripID := strings.TrimSpace(req.Msg.GetTripId())
	if tripID == "" {
		return nil, invalidArgument("trip_id", "is required")
	}
	if h.bus == nil {
		return nil, internalError(ctx, "ListBusTimetableStops", fmt.Errorf("bus service is not configured"))
	}

	sts, err := h.bus.ListTimetableStops(ctx, tripID)
	if err != nil {
		if errors.Is(err, busservice.ErrTripNotFound) {
			return nil, notFound("bus_trip", map[string]string{"trip_id": tripID})
		}
		return nil, internalError(ctx, "ListBusTimetableStops", err)
	}

	date := domain.TruncateDate(h.now().In(domain.Location))
	out := make([]*appv1.BusTimetableStop, 0, len(sts))
	for _, st := range sts {
		departure, err := domain.GTFSTimeOnDate(date, st.StopTime.DepartureTime)
		if err != nil {
			return nil, internalError(ctx, "ListBusTimetableStops", fmt.Errorf("trip %s sequence %d: %w", tripID, st.StopTime.StopSequence, err))
		}
		out = append(out, &appv1.BusTimetableStop{
			TripId:        tripID,
			Stop:          toProtoBusStop(st.Stop),
			DepartureTime: toTimestamp(departure),
		})
	}
	return connect.NewResponse(&appv1.ListBusTimetableStopsResponse{BusTimetableStops: out}), nil
}

func toProtoBusTrip(date time.Time, detail domain.TripDetail) (*appv1.BusTrip, error) {
	if len(detail.StopTimes) == 0 {
		return nil, fmt.Errorf("trip %s has no stop times", detail.Trip.TripID)
	}
	first, last := detail.StopTimes[0], detail.StopTimes[len(detail.StopTimes)-1]
	departure, err := domain.GTFSTimeOnDate(date, first.StopTime.DepartureTime)
	if err != nil {
		return nil, fmt.Errorf("trip %s departure: %w", detail.Trip.TripID, err)
	}
	arrival, err := domain.GTFSTimeOnDate(date, last.StopTime.ArrivalTime)
	if err != nil {
		return nil, fmt.Errorf("trip %s arrival: %w", detail.Trip.TripID, err)
	}

	stops := domain.SelectKeyStops(detail.StopTimes, domain.CampusStopIDSet)
	return &appv1.BusTrip{
		Id:            detail.Trip.TripID,
		DepartureTime: toTimestamp(departure),
		ArrivalTime:   toTimestamp(arrival),
		Route: &appv1.BusRoute{
			Id:   detail.Route.RouteID,
			Name: detail.Route.RouteShortName,
		},
		Stops: mapSlice(stops, toProtoBusStop),
		Delay: durationpb.New(0),
		Alert: appv1.BusTripAlert_BUS_TRIP_ALERT_NONE,
	}, nil
}

func toProtoBusStop(s domain.Stop) *appv1.BusStop {
	return &appv1.BusStop{Id: s.StopID, Name: s.StopName}
}

func fromProtoBusTripDirection(d appv1.BusTripDirection) (domain.TripDirection, bool) {
	switch d {
	case appv1.BusTripDirection_BUS_TRIP_DIRECTION_TO_UNIVERSITY:
		return domain.TripDirectionToUniversity, true
	case appv1.BusTripDirection_BUS_TRIP_DIRECTION_FROM_UNIVERSITY:
		return domain.TripDirectionFromUniversity, true
	default:
		return 0, false
	}
}
