package repository

import (
	"context"
	"time"

	"gorm.io/gorm"

	"github.com/fun-dotto/server/internal/modules/appapi/bus/domain"
	"github.com/fun-dotto/server/internal/shared/model"
)

// TripRepository は GTFS の便・停車・カレンダーを読み取る。
type TripRepository struct {
	db *gorm.DB
}

// NewTripRepository は TripRepository を返す。
func NewTripRepository(db *gorm.DB) *TripRepository {
	return &TripRepository{db: db}
}

// ListCalendarsCovering は date を期間に含むカレンダーを返す。
func (r *TripRepository) ListCalendarsCovering(ctx context.Context, date time.Time) ([]domain.Calendar, error) {
	day := domain.TruncateDate(date)
	var records []model.Calendar
	if err := r.db.WithContext(ctx).
		Where("start_date <= ? AND end_date >= ?", day, day).
		Find(&records).Error; err != nil {
		return nil, err
	}
	out := make([]domain.Calendar, len(records))
	for i, rec := range records {
		out[i] = domain.Calendar{
			ServiceID: rec.ServiceID,
			Monday:    rec.Monday,
			Tuesday:   rec.Tuesday,
			Wednesday: rec.Wednesday,
			Thursday:  rec.Thursday,
			Friday:    rec.Friday,
			Saturday:  rec.Saturday,
			Sunday:    rec.Sunday,
			StartDate: rec.StartDate,
			EndDate:   rec.EndDate,
		}
	}
	return out, nil
}

// ListCalendarDates は指定日のカレンダー例外を返す。
func (r *TripRepository) ListCalendarDates(ctx context.Context, date time.Time) ([]domain.CalendarDate, error) {
	day := domain.TruncateDate(date)
	var records []model.CalendarDate
	if err := r.db.WithContext(ctx).Where("date = ?", day).Find(&records).Error; err != nil {
		return nil, err
	}
	out := make([]domain.CalendarDate, len(records))
	for i, rec := range records {
		out[i] = domain.CalendarDate{
			ServiceID:     rec.ServiceID,
			Date:          rec.Date,
			ExceptionType: rec.ExceptionType,
		}
	}
	return out, nil
}

// ListTripsByServiceIDsPassingStops は指定 service かつ指定停留所を通る便を返す。
func (r *TripRepository) ListTripsByServiceIDsPassingStops(ctx context.Context, serviceIDs, stopIDs []string) ([]domain.Trip, error) {
	if len(serviceIDs) == 0 || len(stopIDs) == 0 {
		return []domain.Trip{}, nil
	}
	var records []model.Trip
	if err := r.db.WithContext(ctx).
		Select("DISTINCT trips.*").
		Joins("JOIN stop_times ON stop_times.trip_id = trips.trip_id AND stop_times.stop_id IN ?", stopIDs).
		Where("trips.service_id IN ?", serviceIDs).
		Find(&records).Error; err != nil {
		return nil, err
	}
	return tripsToDomain(records), nil
}

// ListTripsByServiceIDsPassingStopAndCampus は起点停留所とキャンパス停留所の両方を通る便を返す。
func (r *TripRepository) ListTripsByServiceIDsPassingStopAndCampus(ctx context.Context, serviceIDs []string, stopID string, campusStopIDs []string) ([]domain.Trip, error) {
	if len(serviceIDs) == 0 || stopID == "" || len(campusStopIDs) == 0 {
		return []domain.Trip{}, nil
	}
	var records []model.Trip
	if err := r.db.WithContext(ctx).
		Select("DISTINCT trips.*").
		Joins("JOIN stop_times AS origin_stops ON origin_stops.trip_id = trips.trip_id AND origin_stops.stop_id = ?", stopID).
		Joins("JOIN stop_times AS campus_stops ON campus_stops.trip_id = trips.trip_id AND campus_stops.stop_id IN ?", campusStopIDs).
		Where("trips.service_id IN ?", serviceIDs).
		Find(&records).Error; err != nil {
		return nil, err
	}
	return tripsToDomain(records), nil
}

// ListStops はバス停一覧を stop_id 順で返す（キャンパス停留所は除外）。
func (r *TripRepository) ListStops(ctx context.Context) ([]domain.Stop, error) {
	var records []model.Stop
	if err := r.db.WithContext(ctx).Order("stop_id ASC").Find(&records).Error; err != nil {
		return nil, err
	}
	out := make([]domain.Stop, 0, len(records))
	for _, rec := range records {
		if _, isCampus := domain.CampusStopIDSet[rec.StopID]; isCampus {
			continue
		}
		out = append(out, domain.Stop{StopID: rec.StopID, StopName: rec.StopName})
	}
	return out, nil
}

func tripsToDomain(records []model.Trip) []domain.Trip {
	out := make([]domain.Trip, len(records))
	for i, rec := range records {
		out[i] = domain.Trip{
			TripID:    rec.TripID,
			RouteID:   rec.RouteID,
			ServiceID: rec.ServiceID,
		}
	}
	return out
}

// GetRoutesByIDs は路線 ID の map を返す。
func (r *TripRepository) GetRoutesByIDs(ctx context.Context, routeIDs []string) (map[string]domain.Route, error) {
	if len(routeIDs) == 0 {
		return map[string]domain.Route{}, nil
	}
	var records []model.Route
	if err := r.db.WithContext(ctx).Where("route_id IN ?", routeIDs).Find(&records).Error; err != nil {
		return nil, err
	}
	out := make(map[string]domain.Route, len(records))
	for _, rec := range records {
		out[rec.RouteID] = domain.Route{
			RouteID:        rec.RouteID,
			RouteShortName: rec.RouteShortName,
		}
	}
	return out, nil
}

// ListStopTimesByTripIDs は便ごとの停車時刻（停留所付き）を stop_sequence 順で返す。
func (r *TripRepository) ListStopTimesByTripIDs(ctx context.Context, tripIDs []string) (map[string][]domain.StopTimeWithStop, error) {
	if len(tripIDs) == 0 {
		return map[string][]domain.StopTimeWithStop{}, nil
	}
	var records []model.StopTime
	if err := r.db.WithContext(ctx).
		Preload("Stop").
		Where("trip_id IN ?", tripIDs).
		Order("trip_id ASC, stop_sequence ASC").
		Find(&records).Error; err != nil {
		return nil, err
	}
	out := make(map[string][]domain.StopTimeWithStop, len(tripIDs))
	for _, rec := range records {
		st := domain.StopTimeWithStop{
			StopTime: domain.StopTime{
				TripID:        rec.TripID,
				StopID:        rec.StopID,
				StopSequence:  rec.StopSequence,
				ArrivalTime:   rec.ArrivalTime,
				DepartureTime: rec.DepartureTime,
			},
		}
		if rec.Stop != nil {
			st.Stop = domain.Stop{StopID: rec.Stop.StopID, StopName: rec.Stop.StopName}
		}
		out[rec.TripID] = append(out[rec.TripID], st)
	}
	return out, nil
}
