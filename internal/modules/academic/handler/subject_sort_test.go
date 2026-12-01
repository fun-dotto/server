package handler

import (
	"context"
	"errors"
	"testing"

	"github.com/fun-dotto/server/internal/modules/academic/domain"
)

type fakeUserService struct {
	user  domain.User
	found bool
	err   error
}

func (f fakeUserService) FindByID(context.Context, string) (domain.User, bool, error) {
	return f.user, f.found, f.err
}

func TestBuildSubjectListSort(t *testing.T) {
	str := func(s string) *string { return &s }
	course := domain.CourseTypeAdvancedICT
	grade := domain.GradeB3
	user := domain.User{ID: "user1", Course: &course, Grade: &grade}
	flagOn := str("subject_sort_by_user_attributes=true")

	tests := []struct {
		name     string
		userSvc  fakeUserService
		userID   *string
		xFlags   *string
		wantSort bool
		wantErr  bool
	}{
		{name: "X-Flags がなければソートしない", userSvc: fakeUserService{user: user, found: true}, userID: str("user1")},
		{name: "フラグが false ならソートしない", userSvc: fakeUserService{user: user, found: true}, userID: str("user1"), xFlags: str("subject_sort_by_user_attributes=false")},
		{name: "userId がなければソートしない", userSvc: fakeUserService{user: user, found: true}, xFlags: flagOn},
		{name: "ユーザーが存在しなければソートしない", userSvc: fakeUserService{}, userID: str("user1"), xFlags: flagOn},
		{name: "ユーザーの取得に失敗したらエラー", userSvc: fakeUserService{err: errors.New("db error")}, userID: str("user1"), xFlags: flagOn, wantErr: true},
		{name: "条件がそろえばユーザーのコース・学年でソートする", userSvc: fakeUserService{user: user, found: true}, userID: str("user1"), xFlags: flagOn, wantSort: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := &Handler{userSvc: tt.userSvc}
			got, err := h.buildSubjectListSort(context.Background(), tt.userID, tt.xFlags)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if (got != nil) != tt.wantSort {
				t.Fatalf("sort = %+v, wantSort %v", got, tt.wantSort)
			}
			if got != nil && (got.UserCourse != user.Course || got.UserGrade != user.Grade) {
				t.Errorf("sort = %+v, want course/grade of user", got)
			}
		})
	}
}
