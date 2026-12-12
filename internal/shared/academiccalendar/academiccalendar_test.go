package academiccalendar

import (
	"slices"
	"testing"
	"time"
)

func TestLoad(t *testing.T) {
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Terms) == 0 || len(c.Holidays) == 0 {
		t.Fatalf("calendar is empty: %+v", c)
	}
}

func TestCurrentAcademicYear(t *testing.T) {
	jst := time.FixedZone("JST", 9*3600)
	tests := []struct {
		now  time.Time
		want int
	}{
		{time.Date(2026, 4, 1, 0, 0, 0, 0, jst), 2026},
		{time.Date(2027, 3, 31, 23, 59, 0, 0, jst), 2026},
		{time.Date(2026, 3, 31, 15, 30, 0, 0, time.UTC), 2026}, // JST では 4 月 1 日
	}
	for _, tt := range tests {
		if got := CurrentAcademicYear(tt.now); got != tt.want {
			t.Errorf("CurrentAcademicYear(%v) = %d, want %d", tt.now, got, tt.want)
		}
	}
}

func TestCurrentSemesters(t *testing.T) {
	// terms.json と同じ形の 2026 年度の学事暦
	c := Calendar{Terms: []Term{
		{Year: 2026, Semester: "AllYear", Start: "2026-04-06", End: "2026-08-03"},
		{Year: 2026, Semester: "H1", Start: "2026-04-06", End: "2026-08-03"},
		{Year: 2026, Semester: "Q1", Start: "2026-04-06", End: "2026-06-04"},
		{Year: 2026, Semester: "Q2", Start: "2026-06-05", End: "2026-08-03"},
		{Year: 2026, Semester: "SummerIntensive", Start: "2026-08-17", End: "2026-08-28"},
		{Year: 2026, Semester: "AllYear", Start: "2026-09-24", End: "2027-01-29"},
		{Year: 2026, Semester: "H2", Start: "2026-09-24", End: "2027-01-29"},
		{Year: 2026, Semester: "Q3", Start: "2026-09-24", End: "2026-11-20"},
		{Year: 2026, Semester: "Q4", Start: "2026-11-24", End: "2027-01-29"},
		{Year: 2026, Semester: "WinterIntensive", Start: "2027-02-01", End: "2027-02-04"},
	}}
	tests := []struct {
		date string
		want []string
	}{
		{"2026-08-03", firstHalf},  // 前期の最終日
		{"2026-08-20", secondHalf}, // 夏休み（集中講義の期間）は次の後期
		{"2026-09-24", secondHalf}, // 後期の初日
		{"2026-11-22", secondHalf}, // Q3 と Q4 の間も H2 の期間内
		{"2026-03-20", firstHalf},  // 年度開始前は次の前期
		{"2027-02-02", nil},        // 学事暦にない
	}
	for _, tt := range tests {
		now, _ := time.ParseInLocation(time.DateOnly, tt.date, jst)
		if got := c.CurrentSemesters(now); !slices.Equal(got, tt.want) {
			t.Errorf("%s: got %v, want %v", tt.date, got, tt.want)
		}
	}
	// UTC では 8/3 だが、日本時間では 8/4（夏休み）なので後期
	if got := c.CurrentSemesters(time.Date(2026, 8, 3, 15, 30, 0, 0, time.UTC)); !slices.Equal(got, secondHalf) {
		t.Errorf("JST: got %v, want %v", got, secondHalf)
	}
}
