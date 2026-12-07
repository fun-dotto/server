package domain

// SelectKeyStops は乗車・経由（viaStopIDs）・降車のバス停を返す。
func SelectKeyStops(stopTimes []StopTimeWithStop, viaStopIDs map[string]struct{}) []Stop {
	if len(stopTimes) == 0 {
		return nil
	}
	out := []Stop{stopTimes[0].Stop}
	appendUnique := func(st StopTimeWithStop) {
		if len(out) > 0 && out[len(out)-1].StopID == st.Stop.StopID {
			return
		}
		out = append(out, st.Stop)
	}
	for _, st := range stopTimes[1 : len(stopTimes)-1] {
		if _, ok := viaStopIDs[st.StopTime.StopID]; ok {
			appendUnique(st)
			break
		}
	}
	if len(stopTimes) > 1 {
		appendUnique(stopTimes[len(stopTimes)-1])
	}
	return out
}
