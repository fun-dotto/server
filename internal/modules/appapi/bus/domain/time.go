package domain

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Location はバス時刻のタイムゾーン（JST）。
var Location = time.FixedZone("JST", 9*3600)

// TruncateDate は日付部分だけを UTC 0 時として返す。
func TruncateDate(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// GTFSTimeOnDate は GTFS の HH:MM:SS（24 時超可）を date の暦日（JST）上の時刻にする。
func GTFSTimeOnDate(date time.Time, raw string) (time.Time, error) {
	parts := strings.Split(raw, ":")
	if len(parts) != 3 {
		return time.Time{}, fmt.Errorf("invalid GTFS time %q", raw)
	}
	hour, err := strconv.Atoi(parts[0])
	if err != nil || hour < 0 {
		return time.Time{}, fmt.Errorf("invalid GTFS time %q", raw)
	}
	minute, err := strconv.Atoi(parts[1])
	if err != nil || minute < 0 || minute > 59 {
		return time.Time{}, fmt.Errorf("invalid GTFS time %q", raw)
	}
	second, err := strconv.Atoi(parts[2])
	if err != nil || second < 0 || second > 59 {
		return time.Time{}, fmt.Errorf("invalid GTFS time %q", raw)
	}
	y, m, d := date.Date()
	return time.Date(y, m, d, hour, minute, second, 0, Location), nil
}
