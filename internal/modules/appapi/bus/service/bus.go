package service

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/fun-dotto/server/internal/modules/appapi/bus/domain"
)

// TripRepository は Service が使う便データへのアクセス。
type TripRepository interface {
	ListCalendarsCovering(ctx context.Context, date time.Time) ([]domain.Calendar, error)
	ListCalendarDates(ctx context.Context, date time.Time) ([]domain.CalendarDate, error)
	ListTripsByServiceIDsPassingStopAndCampus(ctx context.Context, serviceIDs []string, stopID string, campusStopIDs []string) ([]domain.Trip, error)
	GetRoutesByIDs(ctx context.Context, routeIDs []string) (map[string]domain.Route, error)
	ListStopTimesByTripIDs(ctx context.Context, tripIDs []string) (map[string][]domain.StopTimeWithStop, error)
	ListStops(ctx context.Context) ([]domain.Stop, error)
}

// Service はバスの運行情報を組み立てる。
type Service struct {
	trips TripRepository
}

// New は Service を返す。
func New(trips TripRepository) *Service {
	return &Service{trips: trips}
}

// ListTripDetails は指定日・起点・方向の便詳細を返す。
func (s *Service) ListTripDetails(ctx context.Context, date time.Time, stopID string, direction domain.TripDirection) ([]domain.TripDetail, error) {
	calendars, err := s.trips.ListCalendarsCovering(ctx, date)
	if err != nil {
		return nil, err
	}
	exceptions, err := s.trips.ListCalendarDates(ctx, date)
	if err != nil {
		return nil, err
	}
	serviceIDs := domain.ActiveServiceIDs(date, calendars, exceptions)
	if len(serviceIDs) == 0 {
		return []domain.TripDetail{}, nil
	}

	trips, err := s.trips.ListTripsByServiceIDsPassingStopAndCampus(ctx, serviceIDs, stopID, domain.CampusStopIDs)
	if err != nil {
		return nil, err
	}
	if len(trips) == 0 {
		return []domain.TripDetail{}, nil
	}

	routeIDs := uniqueIDs(len(trips), func(i int) string { return trips[i].RouteID })
	routes, err := s.trips.GetRoutesByIDs(ctx, routeIDs)
	if err != nil {
		return nil, err
	}

	tripIDs := make([]string, len(trips))
	for i, trip := range trips {
		tripIDs[i] = trip.TripID
	}
	stopTimesByTrip, err := s.trips.ListStopTimesByTripIDs(ctx, tripIDs)
	if err != nil {
		return nil, err
	}

	details := make([]domain.TripDetail, 0, len(trips))
	for _, trip := range trips {
		route, ok := routes[trip.RouteID]
		if !ok {
			return nil, fmt.Errorf("route not found: %s", trip.RouteID)
		}
		sts := stopTimesByTrip[trip.TripID]
		segment := domain.SegmentStopTimes(sts, stopID, direction)
		if len(segment) == 0 {
			continue
		}
		details = append(details, domain.TripDetail{
			Trip:      trip,
			Route:     route,
			StopTimes: segment,
		})
	}

	sort.SliceStable(details, func(i, j int) bool {
		di, errI := departureTime(date, details[i].StopTimes)
		dj, errJ := departureTime(date, details[j].StopTimes)
		if errI != nil || errJ != nil {
			return details[i].Trip.TripID < details[j].Trip.TripID
		}
		if di.Equal(dj) {
			return details[i].Trip.TripID < details[j].Trip.TripID
		}
		return di.Before(dj)
	})
	return details, nil
}

// ListStops は起点候補となるバス停一覧を返す。
func (s *Service) ListStops(ctx context.Context) ([]domain.Stop, error) {
	return s.trips.ListStops(ctx)
}

// ListTimetableStops は指定便の停車情報を返す。
func (s *Service) ListTimetableStops(ctx context.Context, tripID string) ([]domain.StopTimeWithStop, error) {
	stopTimesByTrip, err := s.trips.ListStopTimesByTripIDs(ctx, []string{tripID})
	if err != nil {
		return nil, err
	}
	sts := stopTimesByTrip[tripID]
	if len(sts) == 0 {
		return nil, ErrTripNotFound
	}
	return sts, nil
}

func departureTime(date time.Time, stopTimes []domain.StopTimeWithStop) (time.Time, error) {
	if len(stopTimes) == 0 {
		return time.Time{}, fmt.Errorf("empty stop times")
	}
	return domain.GTFSTimeOnDate(date, stopTimes[0].StopTime.DepartureTime)
}

func uniqueIDs(n int, at func(i int) string) []string {
	seen := make(map[string]struct{}, n)
	out := make([]string, 0, n)
	for i := 0; i < n; i++ {
		id := at(i)
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}
