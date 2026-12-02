package handler

import (
	"slices"
	"testing"

	"github.com/fun-dotto/server/internal/shared/model"
)

var secondHalf = []string{"H2", "Q3", "Q4", "AllYear"}

// sortSubject はテスト用の科目。course・grade が空ならその属性を持たない。
func sortSubject(name, course, requirementType, grade, semester, classification string) model.Subject {
	s := model.Subject{Name: name, Semester: semester, Classification: classification}
	if course != "" {
		s.Requirements = []model.SubjectRequirement{{Course: course, RequirementType: requirementType}}
	}
	if grade != "" {
		s.EligibleAttributes = []model.SubjectEligibleAttribute{{Grade: grade}}
	}
	return s
}

func subjectNames(subjects []model.Subject) []string {
	names := make([]string, len(subjects))
	for i, s := range subjects {
		names[i] = s.Name
	}
	return names
}

func TestSortSubjects(t *testing.T) {
	tests := []struct {
		name     string
		key      subjectSortKey
		subjects []model.Subject // DB が返す授業コード順
		want     []string
	}{
		{
			// ユーザー: 高度ICT・3年、今は後期。07〜09 は全キーが同じなので授業コード順で決まる。
			name: "ユーザー属性順: 一致数 → 今の学期 → 自分のコースで必修 → 科目区分",
			key:  subjectSortKey{course: strp("AdvancedICT"), grade: strp("B3"), semesters: secondHalf},
			subjects: []model.Subject{
				sortSubject("07データ可視化", "InformationDesign", "Required", "B3", "H2", "Specialized"),
				sortSubject("08知能システム概論", "IntelligentSystem", "Required", "B3", "Q3", "Specialized"),
				sortSubject("09UXデザイン演習", "InformationDesign", "Optional", "B3", "H2", "Specialized"),
				sortSubject("12哲学入門", "", "", "B1", "H1", "Cultural"),
				sortSubject("11アルゴリズム特論", "AdvancedICT", "Optional", "B2", "Q1", "Specialized"),
				sortSubject("10技術英語", "", "", "B3", "H2", "Cultural"),
				sortSubject("06クラウド基盤論", "AdvancedICT", "Required", "B2", "H2", "Specialized"),
				sortSubject("05情報セキュリティ", "AdvancedICT", "Required", "B3", "H1", "Specialized"),
				sortSubject("04高度ICT特別講義", "AdvancedICT", "Optional", "B3", "AllYear", "ResearchInstruction"),
				sortSubject("03Go言語演習", "AdvancedICT", "Optional", "B3", "Q4", "Specialized"),
				sortSubject("02高度ICT演習", "AdvancedICT", "Required", "B3", "Q3", "ResearchInstruction"),
				sortSubject("01分散システム", "AdvancedICT", "Required", "B3", "H2", "Specialized"),
			},
			want: []string{
				"01分散システム", "02高度ICT演習", "03Go言語演習", "04高度ICT特別講義", "05情報セキュリティ", "06クラウド基盤論",
				"07データ可視化", "08知能システム概論", "09UXデザイン演習", "10技術英語", "11アルゴリズム特論", "12哲学入門",
			},
		},
		{
			name: "一般向けの順: 今の学期 → 対象学年の低い順（なしは最後）→ どれかのコースで必修 → 専門・教養・研究指導",
			key:  subjectSortKey{semesters: secondHalf},
			subjects: []model.Subject{
				sortSubject("前期B1", "", "", "B1", "H1", "Specialized"),
				sortSubject("学年なし", "", "", "", "H2", "Specialized"),
				sortSubject("D1", "", "", "D1", "H2", "Specialized"),
				sortSubject("M1", "", "", "M1", "H2", "Specialized"),
				sortSubject("B2研究指導", "", "", "B2", "H2", "ResearchInstruction"),
				sortSubject("B2教養", "", "", "B2", "H2", "Cultural"),
				sortSubject("B2専門", "", "", "B2", "H2", "Specialized"),
				sortSubject("B2選択必修", "AdvancedICT", "OptionalRequired", "B2", "H2", "Cultural"),
				sortSubject("B2必修教養", "AdvancedICT", "Required", "B2", "H2", "Cultural"),
				sortSubject("B2必修専門", "InformationSystem", "Required", "B2", "H2", "Specialized"),
			},
			// 選択必修は選択として扱う
			want: []string{"B2必修専門", "B2必修教養", "B2専門", "B2教養", "B2選択必修", "B2研究指導", "M1", "D1", "学年なし", "前期B1"},
		},
		{
			name: "学年だけ設定したユーザーは、他コースの必修・選択必修を選択として扱う",
			key:  subjectSortKey{grade: strp("B2"), semesters: secondHalf},
			subjects: []model.Subject{
				sortSubject("教養", "", "", "B2", "H2", "Cultural"),
				sortSubject("選択必修", "AdvancedICT", "OptionalRequired", "B2", "H2", "Cultural"),
				sortSubject("必修教養", "AdvancedICT", "Required", "B2", "H2", "Cultural"),
				sortSubject("専門", "", "", "B2", "H2", "Specialized"),
			},
			want: []string{"専門", "教養", "選択必修", "必修教養"},
		},
		{
			name: "対象学年が複数ある科目は最も低い学年で比べる",
			key:  subjectSortKey{},
			subjects: []model.Subject{
				sortSubject("B3", "", "", "B3", "H2", "Specialized"),
				{Name: "B4とB2", EligibleAttributes: []model.SubjectEligibleAttribute{{Grade: "B4"}, {Grade: "B2"}}},
			},
			want: []string{"B4とB2", "B3"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sortSubjects(tt.subjects, tt.key)
			if got := subjectNames(tt.subjects); !slices.Equal(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSortTimetableItems(t *testing.T) {
	item := func(name, course string, dow, period *string) model.TimetableItem {
		s := sortSubject(name, course, "Optional", "", "H2", "Specialized")
		return model.TimetableItem{Subject: &s, DayOfWeek: dow, Period: period}
	}
	mon := strp("Monday")
	p1, p2 := strp("Period1"), strp("Period2")
	items := []model.TimetableItem{
		item("月1他コース", "InformationSystem", mon, p1),
		item("月1自コース", "ComplexSystem", mon, p1),
		// 枠が変わるので、前の枠の科目より前には出ない
		item("月2他コース", "InformationSystem", mon, p2),
		item("月2自コース", "ComplexSystem", mon, p2),
	}
	sortTimetableItems(items, subjectSortKey{course: strp("ComplexSystem"), semesters: secondHalf})

	got := make([]string, len(items))
	for i, it := range items {
		got[i] = it.Subject.Name
	}
	want := []string{"月1自コース", "月1他コース", "月2自コース", "月2他コース"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
