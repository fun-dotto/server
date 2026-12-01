package service

import (
	"cmp"
	"context"
	"log"
	"math"
	"slices"
	"sync"
	"time"

	"github.com/fun-dotto/server/internal/modules/academic/domain"
)

type subjectRepository interface {
	List(ctx context.Context, filter domain.SubjectListFilter) ([]domain.Subject, error)
	GetByID(ctx context.Context, id string) (domain.Subject, error)
	Delete(ctx context.Context, id string) error
}

type syllabusRepository interface {
	GetByID(ctx context.Context, id string) (domain.Syllabus, error)
}

type SubjectService struct {
	repo         subjectRepository
	syllabusRepo syllabusRepository
	terms        []domain.Term
	now          func() time.Time
}

func NewSubjectService(repo subjectRepository, syllabusRepo syllabusRepository, terms []domain.Term) *SubjectService {
	return &SubjectService{repo: repo, syllabusRepo: syllabusRepo, terms: terms, now: time.Now}
}

func (s *SubjectService) List(ctx context.Context, filter domain.SubjectListFilter, sort *domain.SubjectListSort) ([]domain.Subject, error) {
	subjects, err := s.repo.List(ctx, filter)
	if err != nil {
		return nil, err
	}
	if sort != nil {
		sortSubjects(subjects, newSubjectSortKey(sort, s.terms, s.now()))
	}
	return subjects, nil
}

func (s *SubjectService) GetByID(ctx context.Context, id string) (domain.Subject, error) {
	return s.repo.GetByID(ctx, id)
}

func (s *SubjectService) Delete(ctx context.Context, id string) error {
	return s.repo.Delete(ctx, id)
}

func (s *SubjectService) GetSyllabus(ctx context.Context, subjectID string) (domain.Syllabus, error) {
	subject, err := s.repo.GetByID(ctx, subjectID)
	if err != nil {
		return domain.Syllabus{}, err
	}
	return s.syllabusRepo.GetByID(ctx, subject.SyllabusID)
}

var classificationOrder = map[domain.SubjectClassification]int{
	domain.SubjectClassificationSpecialized:         0,
	domain.SubjectClassificationResearchInstruction: 1,
	domain.SubjectClassificationCultural:            2,
}

// classificationRank は科目区分のソートキーを返す。
// 専門 → 研究指導 → 教養 の順。
func classificationRank(s domain.Subject) int {
	if rank, ok := classificationOrder[s.Classification]; ok {
		return rank
	}
	return math.MaxInt
}

// subjectSortKey は科目の並び替えに使うユーザーの属性と、今の学期の開講時期。
type subjectSortKey struct {
	userCourse       *domain.CourseType
	userGrade        *domain.Grade
	currentSemesters []domain.CourseSemester
}

// logMissingSemesterOnce は、学事暦にない期間（来年度分の未登録など）で今の学期を判定できないことをプロセスで 1 回だけ記録する。
var logMissingSemesterOnce sync.Once

func newSubjectSortKey(sort *domain.SubjectListSort, terms []domain.Term, now time.Time) subjectSortKey {
	current := currentSemesters(terms, now)
	if current == nil {
		logMissingSemesterOnce.Do(func() {
			log.Printf("subject sort: current semester not found in terms: now=%s", now.Format(time.RFC3339))
		})
	}
	return subjectSortKey{userCourse: sort.UserCourse, userGrade: sort.UserGrade, currentSemesters: current}
}

// matchCount はユーザーのコース・学年と一致した数（0〜2）を返す。
func (k subjectSortKey) matchCount(s domain.Subject) int {
	n := 0
	if k.userCourse != nil && slices.ContainsFunc(s.Requirements, func(r domain.SubjectRequirement) bool { return r.Course == *k.userCourse }) {
		n++
	}
	if k.userGrade != nil && slices.ContainsFunc(s.EligibleAttributes, func(a domain.SubjectTargetClass) bool { return a.Grade == *k.userGrade }) {
		n++
	}
	return n
}

func (k subjectSortKey) inCurrentSemester(s domain.Subject) bool {
	return slices.Contains(k.currentSemesters, s.Semester)
}

// isRequired はユーザーのコースで必修かを返す。他のコースだけで必修の科目は選択として扱う。
func (k subjectSortKey) isRequired(s domain.Subject) bool {
	return k.userCourse != nil && slices.ContainsFunc(s.Requirements, func(r domain.SubjectRequirement) bool {
		return r.Course == *k.userCourse && r.RequirementType == domain.SubjectRequirementTypeRequired
	})
}

// compareSubjects は コース・学年の一致数 → 今の学期 → 必修 → 科目区分 の順で比較する。
// 同順位の場合は 0 を返し、安定ソートで元の順序（syllabus_id 昇順）を保つ。
func compareSubjects(a, b domain.Subject, key subjectSortKey) int {
	return cmp.Or(
		cmp.Compare(key.matchCount(b), key.matchCount(a)),
		trueFirst(key.inCurrentSemester(a), key.inCurrentSemester(b)),
		trueFirst(key.isRequired(a), key.isRequired(b)),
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

func sortSubjects(subjects []domain.Subject, key subjectSortKey) {
	slices.SortStableFunc(subjects, func(a, b domain.Subject) int {
		return compareSubjects(a, b, key)
	})
}

// sortTimetableItems は同じコマ（曜日・時限）内の科目だけをユーザー属性順に並び替える。
// コマ同士の順序はリポジトリが返した順（曜日 → 時限）のまま維持する。
func sortTimetableItems(items []domain.TimetableItem, key subjectSortKey) {
	for start := 0; start < len(items); {
		end := start + 1
		for end < len(items) && sameSlot(items[start].Slot, items[end].Slot) {
			end++
		}
		slices.SortStableFunc(items[start:end], func(a, b domain.TimetableItem) int {
			return compareSubjects(a.Subject, b.Subject, key)
		})
		start = end
	}
}

func sameSlot(a, b *domain.TimetableSlot) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}
