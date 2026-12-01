package service

import (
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
	// halfSemesters は前期・後期を判定できる開講時期と、その学期に開講される開講時期。通年・集中講義では判定しない。
	halfSemesters = map[domain.CourseSemester][]domain.CourseSemester{
		domain.CourseSemesterH1: firstHalfSemesters,
		domain.CourseSemesterQ1: firstHalfSemesters,
		domain.CourseSemesterQ2: firstHalfSemesters,
		domain.CourseSemesterH2: secondHalfSemesters,
		domain.CourseSemesterQ3: secondHalfSemesters,
		domain.CourseSemesterQ4: secondHalfSemesters,
	}
)

// currentSemesters は now（日本時間）の学期に開講される開講時期を返す。休み中は次の学期とする。
// 学事暦から判定できない場合は nil を返す。
func currentSemesters(terms []domain.Term, now time.Time) []domain.CourseSemester {
	today := now.In(domain.JapanStandardTime)
	_, semesters := determineSemestersFromDates(terms, []time.Time{today})
	for _, s := range semesters {
		if half, ok := halfSemesters[s]; ok {
			return half
		}
	}

	// 休み中は、今日より後に始まる最初の前期・後期の開講時期で決める。
	date := today.Format(time.DateOnly)
	var next *domain.Term
	for i, t := range terms {
		if _, ok := halfSemesters[t.Semester]; ok && t.Start > date && (next == nil || t.Start < next.Start) {
			next = &terms[i]
		}
	}
	if next == nil {
		return nil
	}
	return halfSemesters[next.Semester]
}
