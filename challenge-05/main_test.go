package main

import "testing"

func TestSleighLoads(t *testing.T) {
	for households, want := range map[int]int{0: 0, 1: 1, 50: 1, 51: 2, 75: 2, 120: 3, 210: 5} {
		if got := sleighLoads(households); got != want {
			t.Errorf("sleighLoads(%d) = %d, want %d", households, got, want)
		}
	}
}

func TestCombineSumsChildResults(t *testing.T) {
	got := combine("P", []DistrictPlan{{"b", 60, 2, "MAN-b"}, {"a", 10, 1, "MAN-a"}})
	if got.TotalHouseholds != 70 || got.TotalSleighLoads != 3 || got.Districts[0].District != "b" {
		t.Errorf("got %+v", got)
	}
}
