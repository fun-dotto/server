package domain

// CampusStopIDs はアプリで対象とするバス停（はこだて未来大学）の GTFS stop_id。
// フィード側の ID が変わったらここだけ直す。
var CampusStopIDs = []string{"14023", "14023_1"}

// CampusStopIDSet は CampusStopIDs の集合。
var CampusStopIDSet = map[string]struct{}{
	"14023":   {},
	"14023_1": {},
}
