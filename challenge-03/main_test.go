package main

import "testing"

func TestScoreAndBand(t *testing.T) {
	score := scoreConduct([]Deed{{"shared sledge", 20}, {"fed reindeer", 15}, {"snowball at elf", -10}, {"tidied workshop", 25}})
	if score != 50 || band(score) != "grey" {
		t.Fatalf("score %d band %s", score, band(score))
	}
	for s, want := range map[int]string{39: "naughty", 40: "grey", 60: "grey", 61: "nice"} {
		if band(s) != want {
			t.Errorf("band(%d) = %s, want %s", s, band(s), want)
		}
	}
}
