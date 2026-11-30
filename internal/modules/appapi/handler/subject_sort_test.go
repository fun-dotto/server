package handler

import (
	"context"
	"reflect"
	"testing"
	"uuid"

	"github.com/fun-dotto/server/internal/shared/academiccalendar"
	"github.com/fun-dotto/server/internal/shared/model"
)

// sortSubject はテスト用の科目。name で並びを確認する。
func sortSubject(name, classification string, courses, grades []string) model.Subject {
	s := model.Subject{Name: name, Classification: classification}
	for _, c := range courses {
		s.Requirements = append(s.Requirements, model.SubjectRequirement{Course: c})
	}
	for _, g := range grades {
		s.EligibleAttributes = append(s.EligibleAttributes, model.SubjectEligibleAttribute{Grade: g})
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
	cs := []string{"ComplexSystem"}
	b1 := []string{"B1"}
	tests := []struct {
		name     string
		key      subjectSortKey
		subjects []model.Subject
		want     []string
	}{
		{
			name: "科目区分は専門・研究指導・教養の順で、順位表にない値は最後",
			subjects: []model.Subject{
				sortSubject("不明", "Unknown", cs, b1),
				sortSubject("教養", "Cultural", cs, b1),
				sortSubject("研究指導", "ResearchInstruction", cs, b1),
				sortSubject("専門", "Specialized", cs, b1),
			},
			want: []string{"専門", "研究指導", "教養", "不明"},
		},
		{
			name: "ユーザーのコースと一致する科目は順位表の先頭のコースより前",
			key:  subjectSortKey{course: strp("IntelligentSystem")},
			subjects: []model.Subject{
				sortSubject("情報システム", "Specialized", []string{"InformationSystem"}, b1),
				sortSubject("一致", "Specialized", []string{"AdvancedICT", "IntelligentSystem"}, b1),
			},
			want: []string{"一致", "情報システム"},
		},
		{
			name: "コースが一致しない場合は最小順位で比べ、空や順位表にない値だけなら最後",
			key:  subjectSortKey{course: strp("InformationSystem")},
			subjects: []model.Subject{
				sortSubject("空", "Specialized", nil, b1),
				sortSubject("不明", "Specialized", []string{"Unknown"}, b1),
				sortSubject("高度ICTと知能", "Specialized", []string{"IntelligentSystem", "AdvancedICT"}, b1),
				sortSubject("情報デザイン", "Specialized", []string{"InformationDesign"}, b1),
			},
			want: []string{"情報デザイン", "高度ICTと知能", "空", "不明"},
		},
		{
			name: "ユーザーのコースが未設定なら最小順位のみで比べる",
			subjects: []model.Subject{
				sortSubject("知能", "Specialized", []string{"IntelligentSystem"}, b1),
				sortSubject("情報システム", "Specialized", []string{"InformationSystem"}, b1),
			},
			want: []string{"情報システム", "知能"},
		},
		{
			name: "ユーザーの学年と一致する科目が先で、ほかは順位表で比べる（文字列順なら D1 が M1 より前になる）",
			key:  subjectSortKey{grade: strp("B3")},
			subjects: []model.Subject{
				sortSubject("空", "Specialized", cs, nil),
				sortSubject("D1", "Specialized", cs, []string{"D1"}),
				sortSubject("M1", "Specialized", cs, []string{"M1"}),
				sortSubject("B2とB3", "Specialized", cs, []string{"B2", "B3"}),
				sortSubject("B1", "Specialized", cs, []string{"B1"}),
			},
			want: []string{"B2とB3", "B1", "M1", "D1", "空"},
		},
		{
			name: "科目区分・コース・学年の順で優先する",
			key:  subjectSortKey{course: strp("ComplexSystem"), grade: strp("B1")},
			subjects: []model.Subject{
				sortSubject("教養で全一致", "Cultural", cs, b1),
				sortSubject("専門で学年のみ一致", "Specialized", []string{"InformationSystem"}, b1),
				sortSubject("専門でコースのみ一致", "Specialized", cs, []string{"B4"}),
			},
			want: []string{"専門でコースのみ一致", "専門で学年のみ一致", "教養で全一致"},
		},
		{
			name: "同順位の科目は元の順序を保つ",
			key:  subjectSortKey{course: strp("ComplexSystem"), grade: strp("B1")},
			subjects: []model.Subject{
				sortSubject("1", "Specialized", cs, b1),
				sortSubject("2", "Cultural", cs, b1),
				sortSubject("3", "Specialized", cs, b1),
				sortSubject("4", "Specialized", cs, b1),
			},
			want: []string{"1", "3", "4", "2"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sortSubjects(tt.subjects, tt.key)
			if got := subjectNames(tt.subjects); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSortTimetableItems(t *testing.T) {
	item := func(name, classification string, dow, period *string) model.TimetableItem {
		s := sortSubject(name, classification, nil, nil)
		return model.TimetableItem{Subject: &s, DayOfWeek: dow, Period: period}
	}
	mon, tue := strp("Monday"), strp("Tuesday")
	p1, p2 := strp("Period1"), strp("Period2")
	items := []model.TimetableItem{
		item("月1教養", "Cultural", mon, p1),
		item("月1専門", "Specialized", mon, p1),
		// 枠が変わるので、前の枠の専門より前には出ない
		item("月2専門", "Specialized", mon, p2),
		item("月2教養", "Cultural", mon, p2),
		item("火1教養", "Cultural", tue, p1),
		// 曜日・時限のどちらかがない項目同士は同じ枠
		item("曜日なし教養", "Cultural", nil, p1),
		item("時限なし研究指導", "ResearchInstruction", tue, nil),
		item("枠なし専門", "Specialized", nil, nil),
	}
	sortTimetableItems(items, subjectSortKey{})

	got := make([]string, len(items))
	for i, it := range items {
		got[i] = it.Subject.Name
	}
	want := []string{"月1専門", "月1教養", "月2専門", "月2教養", "火1教養", "枠なし専門", "時限なし研究指導", "曜日なし教養"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestAttachSubjectSortAttributes(t *testing.T) {
	id := uuid.New()
	// 週 2 コマの科目で、項目ごとに別の *Subject を持つ場合も両方に設定されること
	items := []model.TimetableItem{
		{Subject: &model.Subject{Common: model.Common{ID: id}}},
		{Subject: &model.Subject{Common: model.Common{ID: id}}},
		{Subject: &model.Subject{Common: model.Common{ID: uuid.New()}}},
		{},
	}
	attachSubjectSortAttributes(items,
		[]model.SubjectEligibleAttribute{{SubjectID: id, Grade: "B1"}},
		[]model.SubjectRequirement{{SubjectID: id, Course: "AdvancedICT"}},
	)
	for i, it := range items[:2] {
		if len(it.Subject.EligibleAttributes) != 1 || len(it.Subject.Requirements) != 1 {
			t.Fatalf("[%d] attrs = %v, reqs = %v", i, it.Subject.EligibleAttributes, it.Subject.Requirements)
		}
	}
	if s := items[2].Subject; len(s.EligibleAttributes) != 0 || len(s.Requirements) != 0 {
		t.Fatalf("属性のない科目に設定された: %+v", s)
	}
}

// 未ログインの場合は DB を参照せずに従来の並び順にする（db は nil）。
func TestUserSubjectSortKeyWithoutLogin(t *testing.T) {
	h := New(nil, academiccalendar.Calendar{}, nil, "")
	if _, ok := h.userSubjectSortKey(context.Background()); ok {
		t.Fatal("ok = true, want false")
	}
}
