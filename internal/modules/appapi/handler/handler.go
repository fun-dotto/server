// Package handler は App API（app.v1）の Connect ハンドラーを実装する。
// 原則として DB（internal/shared/model）を直接操作する。
// バス運行は appapi/bus、記事は microCMS を使う。
package handler

import (
	"context"
	"time"

	"gorm.io/gorm"

	appv1 "github.com/fun-dotto/server/gen/app/v1"
	"github.com/fun-dotto/server/gen/app/v1/appv1connect"
	"github.com/fun-dotto/server/internal/modules/appapi/auth"
	"github.com/fun-dotto/server/internal/modules/appapi/bus/domain"
	busrepository "github.com/fun-dotto/server/internal/modules/appapi/bus/repository"
	busservice "github.com/fun-dotto/server/internal/modules/appapi/bus/service"
	"github.com/fun-dotto/server/internal/shared/academiccalendar"
	"github.com/fun-dotto/server/internal/shared/microcms"
	"github.com/fun-dotto/server/internal/shared/model"
)

// Handler は app.v1 の各サービスを実装する。
type Handler struct {
	db             *gorm.DB
	calendar       academiccalendar.Calendar
	articles       ArticleLister
	articleBaseURL string
	bus            BusQuerier
	now            func() time.Time
}

// ArticleLister は公開中の記事を取得する。
type ArticleLister interface {
	ListArticles(ctx context.Context, order microcms.SortOrder) ([]microcms.Article, error)
}

// BusQuerier はバスの運行情報を取得する。
type BusQuerier interface {
	ListTripDetails(ctx context.Context, date time.Time, stopID string, direction domain.TripDirection) ([]domain.TripDetail, error)
	ListStops(ctx context.Context) ([]domain.Stop, error)
	ListTimetableStops(ctx context.Context, tripID string) ([]domain.StopTimeWithStop, error)
}

var (
	_ appv1connect.ArticleServiceHandler              = (*Handler)(nil)
	_ appv1connect.BusStopServiceHandler              = (*Handler)(nil)
	_ appv1connect.BusTimetableStopServiceHandler     = (*Handler)(nil)
	_ appv1connect.BusTripServiceHandler              = (*Handler)(nil)
	_ appv1connect.CancelledClassServiceHandler       = (*Handler)(nil)
	_ appv1connect.CourseRegistrationServiceHandler   = (*Handler)(nil)
	_ appv1connect.FcmTokenServiceHandler             = (*Handler)(nil)
	_ appv1connect.MakeupClassServiceHandler          = (*Handler)(nil)
	_ appv1connect.PersonalCalendarItemServiceHandler = (*Handler)(nil)
	_ appv1connect.ReservationServiceHandler          = (*Handler)(nil)
	_ appv1connect.RoomChangeServiceHandler           = (*Handler)(nil)
	_ appv1connect.SubjectServiceHandler              = (*Handler)(nil)
	_ appv1connect.TimetableItemServiceHandler        = (*Handler)(nil)
	_ appv1connect.UserServiceHandler                 = (*Handler)(nil)
)

// New は Handler を返す。articleBaseURL は記事ページの URL のベース（https://fun-dotto.com など）。
func New(db *gorm.DB, calendar academiccalendar.Calendar, articles ArticleLister, articleBaseURL string) *Handler {
	h := &Handler{db: db, calendar: calendar, articles: articles, articleBaseURL: articleBaseURL, now: time.Now}
	if db != nil {
		h.bus = busservice.New(busrepository.NewTripRepository(db))
	}
	return h
}

// currentUserID は認証済みのユーザー ID を返す。
func currentUserID(ctx context.Context) (string, error) {
	user, ok := auth.UserFromContext(ctx)
	if !ok {
		return "", unauthenticated()
	}
	return user.ID, nil
}

// defaultYear は年度の指定がない場合に今年度を返す。
func (h *Handler) defaultYear(y *int32) int {
	if y != nil {
		return int(*y)
	}
	return academiccalendar.CurrentAcademicYear(h.now())
}

// attachRoomFaculties は今年度の教員室の教員を Room に設定する。
func (h *Handler) attachRoomFaculties(ctx context.Context, rooms ...*appv1.Room) error {
	ids := make([]string, 0, len(rooms))
	for _, r := range rooms {
		if r != nil {
			ids = append(ids, r.GetId())
		}
	}
	if len(ids) == 0 {
		return nil
	}
	var records []model.FacultyRoom
	if err := h.db.WithContext(ctx).
		Preload("Faculty").
		Where("room_id IN ? AND year = ?", ids, academiccalendar.CurrentAcademicYear(h.now())).
		Order("faculty_id ASC").
		Find(&records).Error; err != nil {
		return err
	}
	faculties := make(map[string]*appv1.Faculty, len(records))
	for _, rec := range records {
		key := rec.RoomID.String()
		if _, ok := faculties[key]; !ok && rec.Faculty != nil {
			faculties[key] = toProtoFaculty(rec.Faculty)
		}
	}
	for _, r := range rooms {
		if r == nil {
			continue
		}
		if f, ok := faculties[r.GetId()]; ok {
			r.Faculty = f
		}
	}
	return nil
}

func preload(db *gorm.DB, names ...string) *gorm.DB {
	for _, n := range names {
		db = db.Preload(n)
	}
	return db
}
