package handler

import (
	"cmp"
	"context"
	"log/slog"
	"math"
	"slices"
	"sync"

	"github.com/fun-dotto/server/internal/modules/appapi/auth"
	"github.com/fun-dotto/server/internal/shared/model"
)

// 科目区分と学年の順位表。値は convert.go の各 enumMap のキー（DB の文字列）。
var (
	classificationRanks = ranks("Specialized", "Cultural", "ResearchInstruction")
	gradeRanks          = ranks("B1", "B2", "B3", "B4", "M1", "M2", "D1", "D2", "D3")
)

func ranks(values ...string) map[string]int {
	m := make(map[string]int, len(values))
	for i, v := range values {
		m[v] = i
	}
	return m
}

// rankOf は順位表での順位を返す。順位表にない値は最後にする。
func rankOf(ranks map[string]int, value string) int {
	if r, ok := ranks[value]; ok {
		return r
	}
	return math.MaxInt
}

// subjectSortKey は科目の並べ替えに使うユーザーのコース・学年と、今の学期に開講される開講時期。
type subjectSortKey struct {
	course    *string
	grade     *string
	semesters []string
}

// compare は、コースか学年があればユーザー属性順（一致数 → 今の学期 → 自分のコースで必修 → 科目区分）、
// なければ一般向けの順（今の学期 → 対象学年の低い順 → どれかのコースで必修 → 科目区分）で比べる。
// 同順位は 0 を返し、安定ソートで授業コード順を保つ。呼び出し側で EligibleAttributes と Requirements を読み込んでおくこと。
func (k subjectSortKey) compare(a, b *model.Subject) int {
	if k.course != nil || k.grade != nil {
		return cmp.Or(
			cmp.Compare(k.matchCount(b), k.matchCount(a)),
			trueFirst(k.inSemester(a), k.inSemester(b)),
			trueFirst(k.requiredForUser(a), k.requiredForUser(b)),
			cmp.Compare(classificationRank(a), classificationRank(b)),
		)
	}
	return cmp.Or(
		trueFirst(k.inSemester(a), k.inSemester(b)),
		cmp.Compare(lowestGradeRank(a), lowestGradeRank(b)),
		trueFirst(isRequired(a, nil), isRequired(b, nil)),
		cmp.Compare(classificationRank(a), classificationRank(b)),
	)
}

func trueFirst(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return -1
	default:
		return 1
	}
}

// matchCount はユーザーのコース・学年と一致した数（0〜2）を返す。
func (k subjectSortKey) matchCount(s *model.Subject) int {
	n := 0
	if k.course != nil && slices.ContainsFunc(s.Requirements, func(r model.SubjectRequirement) bool { return r.Course == *k.course }) {
		n++
	}
	if k.grade != nil && slices.ContainsFunc(s.EligibleAttributes, func(a model.SubjectEligibleAttribute) bool { return a.Grade == *k.grade }) {
		n++
	}
	return n
}

func (k subjectSortKey) inSemester(s *model.Subject) bool {
	return slices.Contains(k.semesters, s.Semester)
}

// requiredForUser はユーザーのコースで必修かを返す。コースが未設定なら必修の科目はない。
func (k subjectSortKey) requiredForUser(s *model.Subject) bool {
	return k.course != nil && isRequired(s, k.course)
}

// isRequired は course のコースで必修かを返す。course が nil ならどれかのコースで必修かを返す。
func isRequired(s *model.Subject, course *string) bool {
	return slices.ContainsFunc(s.Requirements, func(r model.SubjectRequirement) bool {
		return r.RequirementType == "Required" && (course == nil || r.Course == *course)
	})
}

// lowestGradeRank は対象学年のうち最も低い学年の順位を返す。対象学年がなければ最後にする。
func lowestGradeRank(s *model.Subject) int {
	lowest := math.MaxInt
	for _, a := range s.EligibleAttributes {
		lowest = min(lowest, rankOf(gradeRanks, a.Grade))
	}
	return lowest
}

func classificationRank(s *model.Subject) int {
	return rankOf(classificationRanks, s.Classification)
}

// sortSubjects は科目を並べ替える。同順位の科目は元の順序（授業コード順）を保つ。
func sortSubjects(subjects []model.Subject, key subjectSortKey) {
	slices.SortStableFunc(subjects, func(a, b model.Subject) int { return key.compare(&a, &b) })
}

// sortTimetableItems は同じ枠（曜日・時限）が連続する範囲の中だけで科目を並べ替え、枠の順序は変えない。
func sortTimetableItems(items []model.TimetableItem, key subjectSortKey) {
	for start := 0; start < len(items); {
		end := start + 1
		for end < len(items) && sameTimetableSlot(items[start], items[end]) {
			end++
		}
		slices.SortStableFunc(items[start:end], func(a, b model.TimetableItem) int { return key.compare(a.Subject, b.Subject) })
		start = end
	}
}

func sameTimetableSlot(a, b model.TimetableItem) bool {
	return ptrOr(a.DayOfWeek) == ptrOr(b.DayOfWeek) && ptrOr(a.Period) == ptrOr(b.Period)
}

// logMissingSemesterOnce は、学事暦にない期間（来年度分の未登録など）で今の学期を判定できないことをプロセスで 1 回だけ記録する。
var logMissingSemesterOnce sync.Once

// sortKey は科目の並べ替えの条件を返す。
// 未ログイン、ユーザーがいない、users の取得に失敗した場合は、コース・学年なし（一般向けの順）にする。
func (h *Handler) sortKey(ctx context.Context) subjectSortKey {
	key := subjectSortKey{semesters: h.calendar.CurrentSemesters(h.now())}
	if key.semesters == nil {
		logMissingSemesterOnce.Do(func() {
			slog.WarnContext(ctx, "current semester not found in academic calendar; semester is ignored in subject sort")
		})
	}
	user, ok := auth.UserFromContext(ctx)
	if !ok {
		return key
	}
	var record model.User
	if err := h.db.WithContext(ctx).First(&record, "id = ?", user.ID).Error; err != nil {
		if !isNotFound(err) {
			slog.WarnContext(ctx, "failed to load user for subject sort; using default order", "error", err)
		}
		return key
	}
	key.course, key.grade = record.Course, record.Grade
	return key
}
