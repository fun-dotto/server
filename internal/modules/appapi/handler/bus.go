package handler

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/durationpb"

	appv1 "github.com/fun-dotto/server/gen/app/v1"
	"github.com/fun-dotto/server/internal/shared/model"
	"github.com/fun-dotto/server/internal/shared/rpcerror"
)

// campusStopIDs は ListBusTrips で絞り込むバス停の GTFS stop_id（はこだて未来大学）。
// フィード側の stop_id が複数（例: 同一停留所の別コード）存在する場合はここだけ直す。
var campusStopIDs = []string{"14023", "14023_1"}

var campusStopIDSet = map[string]struct{}{
	"14023":   {},
	"14023_1": {},
}

var busLocation = time.FixedZone("JST", 9*3600)

const (
	calendarDateAdded   = 1
	calendarDateRemoved = 2
)

// ListBusTrips は指定日に campusStopID を通るバスの運行情報を返す。
func (h *Handler) ListBusTrips(ctx context.Context, req *connect.Request[appv1.ListBusTripsRequest]) (*connect.Response[appv1.ListBusTripsResponse], error) {
	var v rpcerror.Violations
	date, ok := fromProtoDate(req.Msg.GetDate())
	if !ok {
		v.Add("date", "must be a valid date")
	}
	if err := v.Err(errorDomain); err != nil {
		return nil, err
	}

	serviceIDs, err := h.activeServiceIDs(ctx, date)
	if err != nil {
		return nil, internalError(ctx, "ListBusTrips", err)
	}
	if len(serviceIDs) == 0 {
		return connect.NewResponse(&appv1.ListBusTripsResponse{BusTrips: []*appv1.BusTrip{}}), nil
	}

	var trips []model.Trip
	if err := h.db.WithContext(ctx).
		// stop_id が複数ある場合に trip が重複しうるため trips.* を DISTINCT する。
		Select("DISTINCT trips.*").
		Joins("JOIN stop_times ON stop_times.trip_id = trips.trip_id AND stop_times.stop_id IN ?", campusStopIDs).
		Where("trips.service_id IN ?", serviceIDs).
		Preload("Route").
		Find(&trips).Error; err != nil {
		return nil, internalError(ctx, "ListBusTrips", err)
	}
	if len(trips) == 0 {
		return connect.NewResponse(&appv1.ListBusTripsResponse{BusTrips: []*appv1.BusTrip{}}), nil
	}

	tripIDs := make([]string, len(trips))
	for i, trip := range trips {
		tripIDs[i] = trip.TripID
	}

	stopTimesByTrip, err := h.stopTimesByTripIDs(ctx, tripIDs)
	if err != nil {
		return nil, internalError(ctx, "ListBusTrips", err)
	}

	busTrips := make([]*appv1.BusTrip, 0, len(trips))
	for _, trip := range trips {
		sts := stopTimesByTrip[trip.TripID]
		if len(sts) == 0 {
			continue
		}
		busTrip, err := toProtoBusTrip(date, trip, sts)
		if err != nil {
			return nil, internalError(ctx, "ListBusTrips", err)
		}
		busTrips = append(busTrips, busTrip)
	}

	sort.Slice(busTrips, func(i, j int) bool {
		ti, tj := busTrips[i].GetDepartureTime(), busTrips[j].GetDepartureTime()
		if ti == nil || tj == nil {
			return busTrips[i].GetId() < busTrips[j].GetId()
		}
		if ti.AsTime().Equal(tj.AsTime()) {
			return busTrips[i].GetId() < busTrips[j].GetId()
		}
		return ti.AsTime().Before(tj.AsTime())
	})

	return connect.NewResponse(&appv1.ListBusTripsResponse{BusTrips: busTrips}), nil
}

// ListBusTimetableStops は運行ごとの停車情報を返す。
// Request に日付が無いため、基準日は today（JST）とする。
func (h *Handler) ListBusTimetableStops(ctx context.Context, req *connect.Request[appv1.ListBusTimetableStopsRequest]) (*connect.Response[appv1.ListBusTimetableStopsResponse], error) {
	tripID := strings.TrimSpace(req.Msg.GetTripId())
	if tripID == "" {
		return nil, invalidArgument("trip_id", "is required")
	}

	stopTimesByTrip, err := h.stopTimesByTripIDs(ctx, []string{tripID})
	if err != nil {
		return nil, internalError(ctx, "ListBusTimetableStops", err)
	}
	sts := stopTimesByTrip[tripID]
	if len(sts) == 0 {
		return nil, notFound("bus_trip", map[string]string{"trip_id": tripID})
	}

	date := truncateDate(h.now().In(busLocation))
	out := make([]*appv1.BusTimetableStop, 0, len(sts))
	for _, st := range sts {
		departure, err := gtfsTimeOnDate(date, st.DepartureTime)
		if err != nil {
			return nil, internalError(ctx, "ListBusTimetableStops", fmt.Errorf("trip %s sequence %d: %w", tripID, st.StopSequence, err))
		}
		out = append(out, &appv1.BusTimetableStop{
			TripId:        tripID,
			Stop:          toProtoBusStop(st.Stop),
			DepartureTime: toTimestamp(departure),
		})
	}
	return connect.NewResponse(&appv1.ListBusTimetableStopsResponse{BusTimetableStops: out}), nil
}

func (h *Handler) activeServiceIDs(ctx context.Context, date time.Time) ([]string, error) {
	day := truncateDate(date)

	var exceptions []model.CalendarDate
	if err := h.db.WithContext(ctx).Where("date = ?", day).Find(&exceptions).Error; err != nil {
		return nil, err
	}
	exceptionByService := make(map[string]int, len(exceptions))
	for _, e := range exceptions {
		exceptionByService[e.ServiceID] = e.ExceptionType
	}

	var calendars []model.Calendar
	if err := h.db.WithContext(ctx).
		Where("start_date <= ? AND end_date >= ?", day, day).
		Find(&calendars).Error; err != nil {
		return nil, err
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
		case calendarDateRemoved:
			continue
		case calendarDateAdded:
			add(c.ServiceID)
			continue
		}
		if calendarRunsOnWeekday(c, day.Weekday()) {
			add(c.ServiceID)
		}
	}
	// calendar.txt に無い service_id でも、exception_type=1 ならその日だけ運行する。
	for serviceID, exceptionType := range exceptionByService {
		if exceptionType == calendarDateAdded {
			add(serviceID)
		}
	}
	return active, nil
}

func (h *Handler) stopTimesByTripIDs(ctx context.Context, tripIDs []string) (map[string][]model.StopTime, error) {
	if len(tripIDs) == 0 {
		return map[string][]model.StopTime{}, nil
	}
	var records []model.StopTime
	if err := h.db.WithContext(ctx).
		Preload("Stop").
		Where("trip_id IN ?", tripIDs).
		Order("trip_id ASC, stop_sequence ASC").
		Find(&records).Error; err != nil {
		return nil, err
	}
	out := make(map[string][]model.StopTime, len(tripIDs))
	for _, r := range records {
		out[r.TripID] = append(out[r.TripID], r)
	}
	return out, nil
}

func toProtoBusTrip(date time.Time, trip model.Trip, stopTimes []model.StopTime) (*appv1.BusTrip, error) {
	first, last := stopTimes[0], stopTimes[len(stopTimes)-1]
	departure, err := gtfsTimeOnDate(date, first.DepartureTime)
	if err != nil {
		return nil, fmt.Errorf("trip %s departure: %w", trip.TripID, err)
	}
	arrival, err := gtfsTimeOnDate(date, last.ArrivalTime)
	if err != nil {
		return nil, fmt.Errorf("trip %s arrival: %w", trip.TripID, err)
	}

	routeName := ""
	routeID := trip.RouteID
	if trip.Route != nil {
		routeID = trip.Route.RouteID
		routeName = trip.Route.RouteShortName
	}

	return &appv1.BusTrip{
		Id:            trip.TripID,
		DepartureTime: toTimestamp(departure),
		ArrivalTime:   toTimestamp(arrival),
		Route: &appv1.BusRoute{
			Id:   routeID,
			Name: routeName,
		},
		Stops: selectBusTripStops(stopTimes, campusStopIDSet),
		Delay: durationpb.New(0),
		Alert: appv1.BusTripAlert_BUS_TRIP_ALERT_NONE,
	}, nil
}

// selectBusTripStops は乗車・経由（キャンパス）・降車のバス停を返す。
func selectBusTripStops(stopTimes []model.StopTime, viaStopIDs map[string]struct{}) []*appv1.BusStop {
	if len(stopTimes) == 0 {
		return nil
	}
	out := []*appv1.BusStop{toProtoBusStop(stopTimes[0].Stop)}
	appendUnique := func(st model.StopTime) {
		stop := toProtoBusStop(st.Stop)
		if stop == nil {
			return
		}
		if len(out) > 0 && out[len(out)-1].GetId() == stop.GetId() {
			return
		}
		out = append(out, stop)
	}
	for _, st := range stopTimes[1 : len(stopTimes)-1] {
		if _, ok := viaStopIDs[st.StopID]; ok {
			appendUnique(st)
			break
		}
	}
	if len(stopTimes) > 1 {
		appendUnique(stopTimes[len(stopTimes)-1])
	}
	return out
}

func toProtoBusStop(s *model.Stop) *appv1.BusStop {
	if s == nil {
		return nil
	}
	return &appv1.BusStop{Id: s.StopID, Name: s.StopName}
}

func calendarRunsOnWeekday(c model.Calendar, weekday time.Weekday) bool {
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

func truncateDate(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// gtfsTimeOnDate は GTFS の HH:MM:SS（24 時超可）を date の暦日（JST）上の Timestamp にする。
func gtfsTimeOnDate(date time.Time, raw string) (time.Time, error) {
	parts := strings.Split(raw, ":")
	if len(parts) != 3 {
		return time.Time{}, fmt.Errorf("invalid GTFS time %q", raw)
	}
	hour, err := strconv.Atoi(parts[0])
	if err != nil || hour < 0 {
		return time.Time{}, fmt.Errorf("invalid GTFS time %q", raw)
	}
	minute, err := strconv.Atoi(parts[1])
	if err != nil || minute < 0 || minute > 59 {
		return time.Time{}, fmt.Errorf("invalid GTFS time %q", raw)
	}
	second, err := strconv.Atoi(parts[2])
	if err != nil || second < 0 || second > 59 {
		return time.Time{}, fmt.Errorf("invalid GTFS time %q", raw)
	}
	y, m, d := date.Date()
	return time.Date(y, m, d, hour, minute, second, 0, busLocation), nil
}
