package domain

// TripDirection は往路・復路。
type TripDirection int

const (
	// TripDirectionToUniversity は起点バス停から大学へ。
	TripDirectionToUniversity TripDirection = 1
	// TripDirectionFromUniversity は大学から起点バス停へ。
	TripDirectionFromUniversity TripDirection = 2
)

// MatchesTripDirection は停車列が指定の往復と一致するか返す。
func MatchesTripDirection(stopTimes []StopTimeWithStop, originStopID string, direction TripDirection) bool {
	originIdx, ok := indexOfStopID(stopTimes, originStopID)
	if !ok {
		return false
	}
	campusIdx, ok := indexOfCampusStop(stopTimes)
	if !ok {
		return false
	}
	switch direction {
	case TripDirectionToUniversity:
		return originIdx < campusIdx
	case TripDirectionFromUniversity:
		return campusIdx < originIdx
	default:
		return false
	}
}

// SegmentStopTimes は往復に応じた乗車〜降車の停車列を返す。
func SegmentStopTimes(stopTimes []StopTimeWithStop, originStopID string, direction TripDirection) []StopTimeWithStop {
	originIdx, ok := indexOfStopID(stopTimes, originStopID)
	if !ok {
		return nil
	}
	campusIdx, ok := indexOfCampusStop(stopTimes)
	if !ok {
		return nil
	}
	var start, end int
	switch direction {
	case TripDirectionToUniversity:
		if originIdx >= campusIdx {
			return nil
		}
		start, end = originIdx, campusIdx
	case TripDirectionFromUniversity:
		if campusIdx >= originIdx {
			return nil
		}
		start, end = campusIdx, originIdx
	default:
		return nil
	}
	return stopTimes[start : end+1]
}

func indexOfStopID(stopTimes []StopTimeWithStop, stopID string) (int, bool) {
	for i, st := range stopTimes {
		if st.StopTime.StopID == stopID {
			return i, true
		}
	}
	return 0, false
}

func indexOfCampusStop(stopTimes []StopTimeWithStop) (int, bool) {
	for i, st := range stopTimes {
		if _, ok := CampusStopIDSet[st.StopTime.StopID]; ok {
			return i, true
		}
	}
	return 0, false
}
