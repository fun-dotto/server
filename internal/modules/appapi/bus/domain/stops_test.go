package domain

import "testing"

func TestSelectKeyStops(t *testing.T) {
	stops := []StopTimeWithStop{
		{StopTime: StopTime{StopID: "a"}, Stop: Stop{StopID: "a", StopName: "始発"}},
		{StopTime: StopTime{StopID: "14023"}, Stop: Stop{StopID: "14023", StopName: "未来大"}},
		{StopTime: StopTime{StopID: "b"}, Stop: Stop{StopID: "b", StopName: "経由"}},
		{StopTime: StopTime{StopID: "c"}, Stop: Stop{StopID: "c", StopName: "終着"}},
	}
	got := SelectKeyStops(stops, CampusStopIDSet)
	if len(got) != 3 {
		t.Fatalf("len = %d, want 3", len(got))
	}
	if got[0].StopID != "a" || got[1].StopID != "14023" || got[2].StopID != "c" {
		t.Fatalf("unexpected stops: %#v", got)
	}
}
