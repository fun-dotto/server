package service

import (
	"context"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/fun-dotto/server/internal/modules/academic/domain"
)

func coursePtr(c domain.CourseType) *domain.CourseType { return &c }

func gradePtr(g domain.Grade) *domain.Grade { return &g }

func TestClassificationRank(t *testing.T) {
	tests := []struct {
		name    string
		subject domain.Subject
		want    int
	}{
		{
			name:    "専門が最優先",
			subject: domain.Subject{Classification: domain.SubjectClassificationSpecialized},
			want:    0,
		},
		{
			name:    "研究指導は専門の次",
			subject: domain.Subject{Classification: domain.SubjectClassificationResearchInstruction},
			want:    1,
		},
		{
			name:    "教養は最後",
			subject: domain.Subject{Classification: domain.SubjectClassificationCultural},
			want:    2,
		},
		{
			name:    "未知の区分は最後尾",
			subject: domain.Subject{Classification: domain.SubjectClassification("Unknown")},
			want:    math.MaxInt,
		},
		{
			name:    "空文字も最後尾",
			subject: domain.Subject{},
			want:    math.MaxInt,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := classificationRank(tt.subject); got != tt.want {
				t.Errorf("classificationRank() = %v, want %v", got, tt.want)
			}
		})
	}
}

// testTerms は 2026 年度の学事暦（assets/terms.json と同じ期間）。
var testTerms = []domain.Term{
	{Year: 2026, Semester: domain.CourseSemesterAllYear, Start: "2026-04-06", End: "2026-08-03"},
	{Year: 2026, Semester: domain.CourseSemesterH1, Start: "2026-04-06", End: "2026-08-03"},
	{Year: 2026, Semester: domain.CourseSemesterQ1, Start: "2026-04-06", End: "2026-06-04"},
	{Year: 2026, Semester: domain.CourseSemesterQ2, Start: "2026-06-05", End: "2026-08-03"},
	{Year: 2026, Semester: domain.CourseSemesterSummerIntensive, Start: "2026-08-17", End: "2026-08-28"},
	{Year: 2026, Semester: domain.CourseSemesterAllYear, Start: "2026-09-24", End: "2027-01-29"},
	{Year: 2026, Semester: domain.CourseSemesterH2, Start: "2026-09-24", End: "2027-01-29"},
	{Year: 2026, Semester: domain.CourseSemesterQ3, Start: "2026-09-24", End: "2026-11-20"},
	{Year: 2026, Semester: domain.CourseSemesterQ4, Start: "2026-11-24", End: "2027-01-29"},
	{Year: 2026, Semester: domain.CourseSemesterWinterIntensive, Start: "2027-02-01", End: "2027-02-04"},
}

func jstDate(t *testing.T, date string) time.Time {
	t.Helper()
	d, err := time.ParseInLocation(time.DateOnly, date, domain.JapanStandardTime)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// testSubject は並び替え用の科目。course・grade が空ならその属性を持たない。
func testSubject(id string, course domain.CourseType, req domain.SubjectRequirementType, grade domain.Grade, sem domain.CourseSemester, cls domain.SubjectClassification) domain.Subject {
	s := domain.Subject{ID: id, SyllabusID: id, Semester: sem, Classification: cls}
	if course != "" {
		s.Requirements = []domain.SubjectRequirement{{Course: course, RequirementType: req}}
	}
	if grade != "" {
		s.EligibleAttributes = []domain.SubjectTargetClass{{Grade: grade}}
	}
	return s
}

func subjectIDs(subjects []domain.Subject) []string {
	ids := make([]string, len(subjects))
	for i, s := range subjects {
		ids[i] = s.ID
	}
	return ids
}

const (
	required = domain.SubjectRequirementTypeRequired
	optional = domain.SubjectRequirementTypeOptional
	spec     = domain.SubjectClassificationSpecialized
	research = domain.SubjectClassificationResearchInstruction
	cultural = domain.SubjectClassificationCultural
)

func TestSortSubjects(t *testing.T) {
	aict, design, intelligent := domain.CourseTypeAdvancedICT, domain.CourseTypeInformationDesign, domain.CourseTypeIntelligentSystem
	b1, b2, b3 := domain.GradeB1, domain.GradeB2, domain.GradeB3
	h1, h2 := domain.CourseSemesterH1, domain.CourseSemesterH2
	secondHalf := newSubjectSortKey(&domain.SubjectListSort{UserCourse: coursePtr(aict), UserGrade: gradePtr(b3)}, testTerms, jstDate(t, "2026-10-15"))

	tests := []struct {
		name     string
		key      subjectSortKey
		subjects []domain.Subject // リポジトリが返す syllabus_id 昇順
		want     []string
	}{
		{
			name: "検証用データ: 一致数 → 今の学期 → 必修 → 科目区分 → syllabus_id",
			key:  secondHalf,
			subjects: []domain.Subject{
				testSubject("12哲学入門", "", "", b1, h1, cultural),
				testSubject("11アルゴリズム特論", aict, optional, b2, domain.CourseSemesterQ1, spec),
				testSubject("10技術英語", "", "", b3, h2, cultural),
				testSubject("07データ可視化", design, required, b3, h2, spec),
				testSubject("08知能システム概論", intelligent, required, b3, domain.CourseSemesterQ3, spec),
				testSubject("09UXデザイン演習", design, optional, b3, h2, spec),
				testSubject("06クラウド基盤論", aict, required, b2, h2, spec),
				testSubject("05情報セキュリティ", aict, required, b3, h1, spec),
				testSubject("04高度ICT特別講義", aict, optional, b3, domain.CourseSemesterAllYear, research),
				testSubject("03Go言語演習", aict, optional, b3, domain.CourseSemesterQ4, spec),
				testSubject("02高度ICT演習", aict, required, b3, domain.CourseSemesterQ3, research),
				testSubject("01分散システム", aict, required, b3, h2, spec),
			},
			want: []string{
				"01分散システム", "02高度ICT演習", "03Go言語演習", "04高度ICT特別講義", "05情報セキュリティ", "06クラウド基盤論",
				"07データ可視化", "08知能システム概論", "09UXデザイン演習", "10技術英語", "11アルゴリズム特論", "12哲学入門",
			},
		},
		{
			name: "コース・学年が未設定のユーザーは今の学期以降のキーだけで並ぶ",
			key:  newSubjectSortKey(&domain.SubjectListSort{}, testTerms, jstDate(t, "2026-10-15")),
			subjects: []domain.Subject{
				testSubject("first-half", aict, required, b3, h1, spec),
				testSubject("cultural", aict, required, b3, h2, cultural),
				testSubject("specialized", "", "", "", h2, spec),
			},
			want: []string{"specialized", "cultural", "first-half"},
		},
		{
			name: "休み中は次の学期が今の学期になり、集中講義は含めない",
			key:  newSubjectSortKey(&domain.SubjectListSort{}, testTerms, jstDate(t, "2026-08-20")),
			subjects: []domain.Subject{
				testSubject("summer-intensive", "", "", "", domain.CourseSemesterSummerIntensive, spec),
				testSubject("first-half", "", "", "", h1, spec),
				testSubject("second-half", "", "", "", h2, spec),
			},
			want: []string{"second-half", "summer-intensive", "first-half"},
		},
		{
			name: "Requirements・EligibleAttributes が空の科目は一致数 0 として扱い、最後尾に回さない",
			key:  secondHalf,
			subjects: []domain.Subject{
				testSubject("empty", "", "", "", h2, spec),
				testSubject("unmatched", design, required, b1, h2, spec),
				testSubject("matched", aict, optional, b1, h2, cultural),
			},
			want: []string{"matched", "empty", "unmatched"},
		},
		{
			name: "同順位は元の順序（syllabus_id 昇順）を保つ",
			key:  secondHalf,
			subjects: []domain.Subject{
				testSubject("1", aict, required, b3, h2, spec),
				testSubject("2", aict, required, b3, h2, spec),
				testSubject("3", aict, required, b3, h2, spec),
			},
			want: []string{"1", "2", "3"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sortSubjects(tt.subjects, tt.key)
			if got := subjectIDs(tt.subjects); !slices.Equal(got, tt.want) {
				t.Errorf("sortSubjects() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestCurrentSemesters(t *testing.T) {
	first := []domain.CourseSemester{domain.CourseSemesterH1, domain.CourseSemesterQ1, domain.CourseSemesterQ2, domain.CourseSemesterAllYear}
	second := []domain.CourseSemester{domain.CourseSemesterH2, domain.CourseSemesterQ3, domain.CourseSemesterQ4, domain.CourseSemesterAllYear}
	tests := []struct {
		name string
		now  time.Time
		want []domain.CourseSemester
	}{
		{"前期の授業期間", jstDate(t, "2026-05-01"), first},
		{"後期の授業期間", jstDate(t, "2026-10-15"), second},
		{"Q3 と Q4 の間は H2 の期間内なので後期", jstDate(t, "2026-11-22"), second},
		{"夏休み（集中講義の期間）は次の後期", jstDate(t, "2026-08-20"), second},
		{"年度開始前は次の前期", jstDate(t, "2026-03-20"), first},
		{"日本時間で日付を判定する（UTC では 8/3 の前期最終日）", time.Date(2026, 8, 3, 15, 30, 0, 0, time.UTC), second},
		{"冬の集中講義以降は学事暦にないので nil", jstDate(t, "2027-02-02"), nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := currentSemesters(testTerms, tt.now); !slices.Equal(got, tt.want) {
				t.Errorf("currentSemesters() = %v, want %v", got, tt.want)
			}
		})
	}
}

type fakeSubjectRepository struct {
	subjects []domain.Subject
}

func (f fakeSubjectRepository) List(context.Context, domain.SubjectListFilter) ([]domain.Subject, error) {
	return slices.Clone(f.subjects), nil
}

func (f fakeSubjectRepository) GetByID(context.Context, string) (domain.Subject, error) {
	return domain.Subject{}, nil
}

func (f fakeSubjectRepository) Delete(context.Context, string) error { return nil }

func TestSubjectServiceList(t *testing.T) {
	repo := fakeSubjectRepository{subjects: []domain.Subject{
		testSubject("1", "", "", "", domain.CourseSemesterH1, cultural),
		testSubject("2", domain.CourseTypeAdvancedICT, required, domain.GradeB3, domain.CourseSemesterH2, spec),
	}}
	svc := NewSubjectService(repo, nil, testTerms)
	svc.now = func() time.Time { return jstDate(t, "2026-10-15") }

	tests := []struct {
		name string
		sort *domain.SubjectListSort
		want []string
	}{
		{"ソート条件がなければ syllabus_id 昇順のまま", nil, []string{"1", "2"}},
		{"ソート条件があれば並べ替える", &domain.SubjectListSort{UserCourse: coursePtr(domain.CourseTypeAdvancedICT)}, []string{"2", "1"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := svc.List(context.Background(), domain.SubjectListFilter{}, tt.sort)
			if err != nil {
				t.Fatal(err)
			}
			if ids := subjectIDs(got); !slices.Equal(ids, tt.want) {
				t.Errorf("List() = %v, want %v", ids, tt.want)
			}
		})
	}
}

func TestSortTimetableItems(t *testing.T) {
	slot := func(d domain.DayOfWeek, p domain.Period) *domain.TimetableSlot {
		return &domain.TimetableSlot{DayOfWeek: d, Period: p}
	}
	item := func(id string, s *domain.TimetableSlot, course domain.CourseType, cls domain.SubjectClassification) domain.TimetableItem {
		return domain.TimetableItem{ID: id, Slot: s, Subject: testSubject(id, course, optional, domain.GradeB2, domain.CourseSemesterH2, cls)}
	}
	mon1 := slot(domain.DayOfWeekMonday, domain.PeriodPeriod1)
	mon2 := slot(domain.DayOfWeekMonday, domain.PeriodPeriod2)
	mine, other := domain.CourseTypeComplexSystem, domain.CourseTypeInformationSystem

	// リポジトリは 曜日 → 時限 の順で返す前提
	items := []domain.TimetableItem{
		item("mon1-other", mon1, other, spec),
		item("mon1-mine-cultural", mon1, mine, cultural),
		item("mon1-mine", mon1, mine, spec),
		item("mon2-other", mon2, other, spec),
		item("mon2-mine", mon2, mine, spec),
		item("no-slot-other", nil, other, spec),
		item("no-slot-mine", nil, mine, spec),
	}
	key := newSubjectSortKey(&domain.SubjectListSort{UserCourse: coursePtr(mine), UserGrade: gradePtr(domain.GradeB2)}, testTerms, jstDate(t, "2026-10-15"))
	sortTimetableItems(items, key)

	got := make([]string, len(items))
	for i, it := range items {
		got[i] = it.ID
	}
	want := []string{"mon1-mine", "mon1-mine-cultural", "mon1-other", "mon2-mine", "mon2-other", "no-slot-mine", "no-slot-other"}
	if !slices.Equal(got, want) {
		t.Fatalf("sortTimetableItems() = %v, want %v", got, want)
	}
}
