package handler

import (
	"github.com/fun-dotto/server/internal/shared/model"
)

const gradeB1 = "B1"

var undergraduateGrades = map[string]bool{"B1": true, "B2": true, "B3": true, "B4": true}

// courseMap と同じ 5 コース。コースを増減するときは両方を直す。
var allCourses = []string{"InformationSystem", "InformationDesign", "AdvancedICT", "ComplexSystem", "IntelligentSystem"}

// requirementTypeFor は必修区分を DB の値で返し、判定できない場合は空文字を返す。
// 欠けた情報は推測しない。再履修（対象学年でない科目の履修）は考慮しない。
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

// 「入力していない」と「なしを選んだ」は区別できないので、どちらも未入力とする。ただし次は未入力にしない。
//   - 1 年生のコース: コース配属は 2 年次のため
//   - 院生のコース: 院の科目の区分は科目区分で決まり、領域によって変わらないため
//   - 院生のクラス: 院生はクラスに振り分けられないため
func hasMissingProfile(u *model.User) bool {
	if u.Grade == nil {
		return true
	}
	if !undergraduateGrades[*u.Grade] {
		return false
	}
	return u.Class == nil || (u.Course == nil && *u.Grade != gradeB1)
}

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

// subject_requirements には (subject_id, course) の一意制約がないので、同じコースに異なる区分の行があれば判定しない。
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

// コースが未設定の 1 年生・院生には、どのコースでも同じ区分の科目にだけ区分を付ける。
func commonRequirementType(reqs []model.SubjectRequirement) string {
	result := requirementTypeOfCourse(reqs, allCourses[0])
	for _, course := range allCourses[1:] {
		if requirementTypeOfCourse(reqs, course) != result {
			return ""
		}
	}
	return result
}
