package main

import (
	"slices"
	"testing"
)

func TestRules(t *testing.T) {
	got := extractWishes("Dear Santa, I would like a Bicycle, a Chemistry Set and a puppy. Love, Ada")
	if want := []string{"BIK", "CHM", "PUP"}; !slices.Equal(got, want) {
		t.Fatalf("wishes = %v, want %v", got, want)
	}
	if g, _ := assignGift(GiftInput{LetterID: "L-0042", Scored: Scored{Wishes: got, NiceScore: 92}}); g != "GIFT-BIK-0042" {
		t.Fatalf("gift = %s", g)
	}
	if g, _ := assignGift(GiftInput{LetterID: "L-0042", Scored: Scored{NiceScore: 50}}); g != "COAL-0042" {
		t.Fatalf("coal = %s", g)
	}
}
