package main

import (
	"errors"
	"slices"
	"testing"
)

func TestBook(t *testing.T) {
	tests := []struct {
		name       string
		fails      []string
		wantStatus string
		wantCalls  []string
		wantRun    int
		wantErr    bool
	}{
		{"all succeed", nil, "booked",
			[]string{"ReserveStock", "ReserveWrappingLine", "ReserveSleighBay", "AssignPilot"}, 0, false},
		{"pilot fails", []string{"AssignPilot"}, "compensated",
			[]string{"ReserveStock", "ReserveWrappingLine", "ReserveSleighBay", "AssignPilot",
				"ReleaseSleighBay", "ReleaseWrappingLine", "ReleaseStock"}, 3, false},
		{"middle step fails", []string{"ReserveWrappingLine"}, "compensated",
			[]string{"ReserveStock", "ReserveWrappingLine", "ReleaseStock"}, 1, false},
		{"first step fails", []string{"ReserveStock"}, "compensated", []string{"ReserveStock"}, 0, false},
		{"a failed release doesn't stop the rest", []string{"AssignPilot", "ReleaseSleighBay"}, "compensated",
			[]string{"ReserveStock", "ReserveWrappingLine", "ReserveSleighBay", "AssignPilot",
				"ReleaseSleighBay", "ReleaseWrappingLine", "ReleaseStock"}, 2, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var calls []string
			got, err := book("B", func(activity string) error {
				calls = append(calls, activity)
				if slices.Contains(tt.fails, activity) {
					return errors.New("no")
				}
				return nil
			})
			if (err != nil) != tt.wantErr || got.Status != tt.wantStatus || got.CompensationsRun != tt.wantRun {
				t.Errorf("got %+v, err %v", got, err)
			}
			if !slices.Equal(calls, tt.wantCalls) {
				t.Errorf("calls = %v, want %v", calls, tt.wantCalls)
			}
		})
	}
}
