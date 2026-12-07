package domain

// StopTime は便の停車時刻。
type StopTime struct {
	TripID        string
	StopID        string
	StopSequence  int
	ArrivalTime   string
	DepartureTime string
}

// StopTimeWithStop は停車時刻とその停留所。
type StopTimeWithStop struct {
	StopTime StopTime
	Stop     Stop
}
