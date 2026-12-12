package handler

import (
	"strings"
	"testing"

	"github.com/fun-dotto/server/internal/shared/model"
)

func nilIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// 空文字は未入力（NULL）。
func testUser(grade, course, class string) *model.User {
	return &model.User{ID: "user1", Grade: nilIfEmpty(grade), Course: nilIfEmpty(course), Class: nilIfEmpty(class)}
}

// "B1-G" はクラス付きの行、"M1" はクラスなしの行。
func eligible(attrs ...string) []model.SubjectEligibleAttribute {
	result := make([]model.SubjectEligibleAttribute, 0, len(attrs))
	for _, a := range attrs {
		grade, class, _ := strings.Cut(a, "-")
		result = append(result, model.SubjectEligibleAttribute{Grade: grade, Class: nilIfEmpty(class)})
	}
	return result
}

func requirement(course, requirementType string) model.SubjectRequirement {
	return model.SubjectRequirement{Course: course, RequirementType: requirementType}
}

func sameForCourses(requirementType string, courses ...string) []model.SubjectRequirement {
	result := make([]model.SubjectRequirement, 0, len(courses))
	for _, c := range courses {
		result = append(result, requirement(c, requirementType))
	}
	return result
}

func TestRequirementTypeFor(t *testing.T) {
	const (
		required    = "Required"
		optional    = "Optional"
		unspecified = ""
	)

	commonRequiredB1 := &model.Subject{
		EligibleAttributes: eligible("B1-G", "B1-H"),
		Requirements:       sameForCourses(required, allCourses...),
	}
	complexSystemOnlyB2 := &model.Subject{
		EligibleAttributes: eligible("B2-G", "B2-H", "B2-I"),
		Requirements:       []model.SubjectRequirement{requirement("ComplexSystem", required)},
	}
	graduate := &model.Subject{
		EligibleAttributes: eligible("M1"),
		Requirements:       sameForCourses(optional, allCourses...),
	}

	tests := []struct {
		name    string
		user    *model.User
		subject *model.Subject
		want    string
	}{
		{"ユーザーが存在しない", nil, commonRequiredB1, unspecified},

		// 未入力。未入力でなければ区分が付く科目で確かめる
		{"学年が未入力", testUser("", "InformationSystem", "G"), commonRequiredB1, unspecified},
		{"2年生以降でコースが未入力", testUser("B2", "", "G"), &model.Subject{
			EligibleAttributes: eligible("B2-G"),
			Requirements:       sameForCourses(required, allCourses...),
		}, unspecified},
		{"学部生でクラスが未入力", testUser("B3", "InformationSystem", ""), &model.Subject{
			EligibleAttributes: eligible("B3"),
			Requirements:       []model.SubjectRequirement{requirement("InformationSystem", required)},
		}, unspecified},
		{"院生はクラスが未入力でも判定する", testUser("M1", "InformationSystem", ""), graduate, optional},
		{"院生はコースが未入力でも判定する", testUser("M1", "", ""), graduate, optional},

		// 対象学年・クラス
		{"学年が対象外", testUser("B2", "ComplexSystem", "I"), commonRequiredB1, unspecified},
		{"クラスが対象外", testUser("B1", "", "A"), commonRequiredB1, unspecified},
		{"対象が空の科目は対象外", testUser("M1", "InformationSystem", ""), &model.Subject{
			Requirements: sameForCourses(required, allCourses...),
		}, unspecified},

		// コースが設定されている
		{"コースの区分", testUser("B2", "ComplexSystem", "I"), complexSystemOnlyB2, required},
		{"コースの行がない", testUser("B2", "InformationDesign", "I"), complexSystemOnlyB2, unspecified},
		{"同じコースに異なる区分の行がある", testUser("B2", "ComplexSystem", "I"), &model.Subject{
			EligibleAttributes: eligible("B2-I"),
			Requirements:       []model.SubjectRequirement{requirement("ComplexSystem", required), requirement("ComplexSystem", optional)},
		}, unspecified},

		// コースが未設定の 1 年生
		{"全コースで同じ区分", testUser("B1", "", "G"), commonRequiredB1, required},
		{"コースによって区分が違う", testUser("B1", "", "G"), &model.Subject{
			EligibleAttributes: eligible("B1-G"),
			Requirements:       append(sameForCourses(required, allCourses[1:]...), requirement(allCourses[0], optional)),
		}, unspecified},
		{"行のないコースがある", testUser("B1", "", "G"), &model.Subject{
			EligibleAttributes: eligible("B1-G"),
			Requirements:       sameForCourses(required, allCourses[1:]...),
		}, unspecified},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := requirementTypeFor(tt.user, tt.subject); got != tt.want {
				t.Errorf("requirementTypeFor() = %q, want %q", got, tt.want)
			}
		})
	}
}
