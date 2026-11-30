package handler

import (
	"cmp"
	"context"
	"log/slog"
	"math"
	"net/http"
	"slices"

	"github.com/fun-dotto/server/internal/modules/appapi/auth"
	"github.com/fun-dotto/server/internal/shared/model"
)

// ユーザー属性順で使う順位表。値は convert.go の各 enumMap のキー（DB の文字列）。
// 文字列の辞書順では学年（D1 < M1 など）が意図どおりに並ばないため、必ず順位表で比べる。
var (
	classificationRanks = newRanks("Specialized", "ResearchInstruction", "Cultural")
	courseRanks         = newRanks("InformationSystem", "InformationDesign", "AdvancedICT", "ComplexSystem", "IntelligentSystem")
	gradeRanks          = newRanks("B1", "B2", "B3", "B4", "M1", "M2", "D1", "D2", "D3")
)

const (
	// rankMatched はユーザーの属性と一致した場合の順位で、順位表のどの値よりも前に来る。
	rankMatched = -1
	// rankUnranked は値がない、または順位表にない場合の順位で、最後に来る。
	rankUnranked = math.MaxInt
)

func newRanks(values ...string) map[string]int {
	ranks := make(map[string]int, len(values))
	for i, v := range values {
		ranks[v] = i
	}
	return ranks
}

func rankOf(ranks map[string]int, value string) int {
	if r, ok := ranks[value]; ok {
		return r
	}
	return rankUnranked
}

// subjectSortKey はユーザー属性順の並べ替えに使うユーザーの属性。絞り込み条件とは無関係。
// nil は未設定を表し、その属性では一致判定をしない。
type subjectSortKey struct {
	course *string
	grade  *string
}

// compare は科目区分・コース・学年の順で比べる。
// 呼び出し側で EligibleAttributes と Requirements を読み込んでおくこと。
func (k subjectSortKey) compare(a, b *model.Subject) int {
	return cmp.Or(
		cmp.Compare(classificationRank(a), classificationRank(b)),
		cmp.Compare(k.courseRank(a), k.courseRank(b)),
		cmp.Compare(k.gradeRank(a), k.gradeRank(b)),
	)
}

func classificationRank(s *model.Subject) int {
	if s == nil {
		return rankUnranked
	}
	return rankOf(classificationRanks, s.Classification)
}

func (k subjectSortKey) courseRank(s *model.Subject) int {
	if s == nil {
		return rankUnranked
	}
	return attributeRank(courseRanks, k.course, s.Requirements, func(r model.SubjectRequirement) string { return r.Course })
}

func (k subjectSortKey) gradeRank(s *model.Subject) int {
	if s == nil {
		return rankUnranked
	}
	return attributeRank(gradeRanks, k.grade, s.EligibleAttributes, func(a model.SubjectEligibleAttribute) string { return a.Grade })
}

// attributeRank は科目の属性のうちユーザーの属性と一致するものがあれば rankMatched、
// なければ属性の最小順位を返す。
func attributeRank[T any](ranks map[string]int, user *string, attrs []T, value func(T) string) int {
	best := rankUnranked
	for _, a := range attrs {
		v := value(a)
		if user != nil && v == *user {
			return rankMatched
		}
		best = min(best, rankOf(ranks, v))
	}
	return best
}

// sortSubjects は科目をユーザー属性順に並べる。同順位の科目は元の順序（DB の並び）を保つ。
func sortSubjects(subjects []model.Subject, key subjectSortKey) {
	slices.SortStableFunc(subjects, func(a, b model.Subject) int { return key.compare(&a, &b) })
}

// sortTimetableItems は同じ枠（曜日・時限）が連続する範囲の中だけで科目をユーザー属性順に並べ、枠の順序は変えない。
// 曜日または時限がない項目（集中講義など）同士は 1 つの枠として扱う。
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
	aSlotless := a.DayOfWeek == nil || a.Period == nil
	bSlotless := b.DayOfWeek == nil || b.Period == nil
	if aSlotless || bSlotless {
		return aSlotless && bSlotless
	}
	return *a.DayOfWeek == *b.DayOfWeek && *a.Period == *b.Period
}

// userSubjectSortKey はユーザー属性順で並べる場合にソート用の属性を返す。
// フラグが無効、未ログイン、users にユーザーがいない場合は false を返し、従来の並び順のままにする。
// 並び順が変わるだけの機能なので、users の取得に失敗しても検索は失敗させず、ログを出して従来の並び順にする。
func (h *Handler) userSubjectSortKey(ctx context.Context, header http.Header) (subjectSortKey, bool) {
	if !parseFlags(header)[flagSubjectSortByUserAttributes] {
		return subjectSortKey{}, false
	}
	user, ok := auth.UserFromContext(ctx)
	if !ok {
		return subjectSortKey{}, false
	}
	var record model.User
	if err := h.db.WithContext(ctx).First(&record, "id = ?", user.ID).Error; err != nil {
		if !isNotFound(err) {
			slog.WarnContext(ctx, "failed to load user for subject sort; using default order", "error", err)
		}
		return subjectSortKey{}, false
	}
	return subjectSortKey{course: record.Course, grade: record.Grade}, true
}
