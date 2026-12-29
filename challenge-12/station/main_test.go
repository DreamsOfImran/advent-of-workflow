package main

import "testing"

func TestSleighLoadsRoundsUp(t *testing.T) {
	for households, want := range map[int]int{0: 0, 1: 1, 50: 1, 51: 2, 75: 2, 120: 3, 210: 5} {
		if got := sleighLoads(households); got != want {
			t.Errorf("sleighLoads(%d) = %d, want %d", households, got, want)
		}
	}
}
