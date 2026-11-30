package handler

import (
	"net/http"
	"strings"
)

// flagsHeader は AB テスト用のフラグをアプリから受け取るヘッダー。
// 値は key=value のカンマ区切り（例: subject_sort_by_user_attributes=true,foo=false）。
const flagsHeader = "X-Flags"

const flagSubjectSortByUserAttributes = "subject_sort_by_user_attributes"

// parseFlags は X-Flags ヘッダーをフラグ名と真偽値の組にする。
// 値は大文字小文字を区別せず "true" のときだけ true とし、同じキーが重複したら後の値を採用する。
// 形式が不正な要素はアプリの不具合でリクエスト全体を失敗させないよう、エラーにせず無視する。
func parseFlags(h http.Header) map[string]bool {
	flags := map[string]bool{}
	for _, line := range h.Values(flagsHeader) {
		for elem := range strings.SplitSeq(line, ",") {
			key, value, ok := strings.Cut(elem, "=")
			key, value = strings.TrimSpace(key), strings.TrimSpace(value)
			if !ok || key == "" || strings.Contains(value, "=") {
				continue
			}
			flags[key] = strings.EqualFold(value, "true")
		}
	}
	return flags
}
