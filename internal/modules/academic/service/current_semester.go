package service

import (
	"slices"
	"time"

	"github.com/fun-dotto/server/internal/modules/academic/domain"
)

var (
	firstHalfSemesters = []domain.CourseSemester{
		domain.CourseSemesterH1, domain.CourseSemesterQ1, domain.CourseSemesterQ2, domain.CourseSemesterAllYear,
	}
	secondHalfSemesters = []domain.CourseSemester{
		domain.CourseSemesterH2, domain.CourseSemesterQ3, domain.CourseSemesterQ4, domain.CourseSemesterAllYear,
	}
)

// currentSemesters は now（日本時間）の学期に開講される開講時期を返す。
// 前期の間は H1・Q1・Q2・通年、後期の間は H2・Q3・Q4・通年。休み中は次の学期とし、集中講義は判定に使わない。
// 学事暦から判定できない場合は nil を返す。
func currentSemesters(terms []domain.Term, now time.Time) []domain.CourseSemester {
	today := now.In(domain.JapanStandardTime)
	if _, semesters := determineSemestersFromDates(terms, []time.Time{today}); len(semesters) > 0 {
		if half := halfSemesters(semesters...); half != nil {
			return half
		}
	}

	// 休み中は、今日より後に始まる最初の前期・後期の開講時期で決める。
	date := today.Format(time.DateOnly)
	var next *domain.Term
	for i, t := range terms {
		if t.Start > date && halfSemesters(t.Semester) != nil && (next == nil || t.Start < next.Start) {
			next = &terms[i]
		}
	}
	if next == nil {
		return nil
	}
	return halfSemesters(next.Semester)
}

// halfSemesters は開講時期が前期・後期のどちらに当たるかを判定し、その学期の開講時期を返す。
// 通年・集中講義だけでは判定できないため nil を返す。
func halfSemesters(semesters ...domain.CourseSemester) []domain.CourseSemester {
	switch {
	case slices.ContainsFunc(semesters, func(s domain.CourseSemester) bool {
		return s == domain.CourseSemesterH1 || s == domain.CourseSemesterQ1 || s == domain.CourseSemesterQ2
	}):
		return firstHalfSemesters
	case slices.ContainsFunc(semesters, func(s domain.CourseSemester) bool {
		return s == domain.CourseSemesterH2 || s == domain.CourseSemesterQ3 || s == domain.CourseSemesterQ4
	}):
		return secondHalfSemesters
	default:
		return nil
	}
}
