package domain

import "testing"

func TestMatchesTripDirection(t *testing.T) {
	stopTimes := []StopTimeWithStop{
		{StopTime: StopTime{StopID: "origin", StopSequence: 1}},
		{StopTime: StopTime{StopID: "14023", StopSequence: 2}},
		{StopTime: StopTime{StopID: "other", StopSequence: 3}},
	}
	if !MatchesTripDirection(stopTimes, "origin", TripDirectionToUniversity) {
		t.Fatal("expected to-university match")
	}
	if MatchesTripDirection(stopTimes, "origin", TripDirectionFromUniversity) {
		t.Fatal("did not expect from-university match")
	}

	reverse := []StopTimeWithStop{
		{StopTime: StopTime{StopID: "14023", StopSequence: 1}},
		{StopTime: StopTime{StopID: "origin", StopSequence: 2}},
	}
	if !MatchesTripDirection(reverse, "origin", TripDirectionFromUniversity) {
		t.Fatal("expected from-university match")
	}
}

func TestSegmentStopTimes(t *testing.T) {
	stopTimes := []StopTimeWithStop{
		{StopTime: StopTime{StopID: "a", StopSequence: 1}, Stop: Stop{StopID: "a"}},
		{StopTime: StopTime{StopID: "origin", StopSequence: 2}, Stop: Stop{StopID: "origin"}},
		{StopTime: StopTime{StopID: "14023", StopSequence: 3}, Stop: Stop{StopID: "14023"}},
		{StopTime: StopTime{StopID: "z", StopSequence: 4}, Stop: Stop{StopID: "z"}},
	}
	got := SegmentStopTimes(stopTimes, "origin", TripDirectionToUniversity)
	if len(got) != 2 || got[0].StopTime.StopID != "origin" || got[1].StopTime.StopID != "14023" {
		t.Fatalf("unexpected segment: %#v", got)
	}
}
