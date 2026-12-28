package main

import (
	"slices"
	"testing"
)

func TestCheckReading(t *testing.T) {
	if got := checkReading(1, Reading{HeartRate: 85, HarnessTension: 400}); len(got) != 0 {
		t.Errorf("readings at the threshold raised %v", got)
	}
	want := []Alert{{2, "heartRate", 86}, {2, "harnessTension", 401}}
	if got := checkReading(2, Reading{HeartRate: 86, HarnessTension: 401}); !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestStopStatus(t *testing.T) {
	for _, c := range []struct {
		cycle int
		ready bool
		want  string
	}{
		{5, false, ""},
		{6, false, "budget-exhausted"},
		{6, true, "flight-ready"}, // flight-ready is checked first
	} {
		if got := stopStatus(MonitorState{Cycle: c.cycle, CycleBudget: 6}, Reading{FlightReady: c.ready}); got != c.want {
			t.Errorf("cycle %d ready %v: got %q, want %q", c.cycle, c.ready, got, c.want)
		}
	}
}
