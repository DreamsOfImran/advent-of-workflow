package main

import (
	"slices"
	"testing"
)

func TestManifest(t *testing.T) {
	var toys []Toy
	for _, c := range []string{"TRAIN", "DOLL", "KITE", "ROBOT", "YOYO", "DRUM"} {
		toys = append(toys, catalogue[c])
	}
	m := buildManifest("CR-7", toys)
	if m.ToyCount != 6 || m.BuiltCount != 5 || m.TotalWeightGrams != 5000 || !slices.Equal(m.Defective, []string{"YOYO"}) {
		t.Fatalf("manifest = %+v", m)
	}
}
