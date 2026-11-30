package handler

import (
	"github.com/fun-dotto/server/internal/shared/model"
)

// gradeB1 は学部 1 年の学年の DB 値。
const gradeB1 = "B1"

// undergraduateGrades は学部生の学年の DB 値。
var undergraduateGrades = map[string]bool{"B1": true, "B2": true, "B3": true, "B4": true}

// allCourses は全コースの DB 値。
var allCourses = []string{"InformationSystem", "InformationDesign", "AdvancedICT", "ComplexSystem", "IntelligentSystem"}

// requirementTypeFor は、ユーザーにとっての科目の必修区分を DB の値で返す。判定できない場合は空文字を返す。
// 欠けた情報は推測しない。上から順に判定する。
//
//  1. ユーザーが存在しない（user が nil）: 空文字
//  2. 登録情報に未入力がある（hasMissingProfile）: 空文字
//  3. 科目の対象学年・クラスにユーザーが含まれない（isEligible）: 空文字
//  4. コースが設定されている: そのコースの区分
//  5. コースが未設定（ここに来るのは 1 年生だけ）: 全コースで同じ区分ならその区分
//
// 再履修（対象学年でない科目の履修）は考慮しない。
func requirementTypeFor(user *model.User, subject *model.Subject) string {
	if user == nil || subject == nil || hasMissingProfile(user) {
		return ""
	}
	if !isEligible(user, subject.EligibleAttributes) {
		return ""
	}
	if user.Course != nil {
		return requirementTypeOfCourse(subject.Requirements, *user.Course)
	}
	return commonRequirementType(subject.Requirements)
}

// hasMissingProfile は、ユーザーの登録情報（学年・コース・クラス）に未入力の項目があるかを返す。
// 「入力していない」と「なしを選んだ」は区別できないので、どちらも未入力とする。ただし次は未入力にしない。
//   - 1 年生のコース: コース配属は 2 年次なので、未設定が通常の状態
//   - 院生のクラス: 院生向けの科目は、学年だけで対象を決めている
func hasMissingProfile(u *model.User) bool {
	if u.Grade == nil {
		return true
	}
	if u.Course == nil && *u.Grade != gradeB1 {
		return true
	}
	return u.Class == nil && undergraduateGrades[*u.Grade]
}

// isEligible は、ユーザーが科目の対象学年・クラスに含まれるかを返す。
// 対象学年・クラスが空の科目は対象外とする。取り込みで対象が抜けた科目に、誤って区分を付けないため。
func isEligible(u *model.User, attrs []model.SubjectEligibleAttribute) bool {
	if u.Grade == nil {
		return false
	}
	for _, a := range attrs {
		if a.Grade != *u.Grade {
			continue
		}
		if a.Class == nil || (u.Class != nil && *a.Class == *u.Class) {
			return true
		}
	}
	return false
}

// requirementTypeOfCourse は、科目のそのコースの区分を返す。
// 行がない場合と、同じコースに異なる区分の行がある場合は空文字。
func requirementTypeOfCourse(reqs []model.SubjectRequirement, course string) string {
	result := ""
	for _, r := range reqs {
		if r.Course != course {
			continue
		}
		if result != "" && r.RequirementType != result {
			return ""
		}
		result = r.RequirementType
	}
	return result
}

// commonRequirementType は、全コースで区分が同じ場合にその区分を返す。
// 行のないコースがある場合と、コースによって区分が異なる場合は空文字。
func commonRequirementType(reqs []model.SubjectRequirement) string {
	result := requirementTypeOfCourse(reqs, allCourses[0])
	for _, course := range allCourses[1:] {
		if requirementTypeOfCourse(reqs, course) != result {
			return ""
		}
	}
	return result
}
