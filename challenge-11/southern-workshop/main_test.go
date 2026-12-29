package main

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/DreamsOfImran/advent-of-workflow/challenge-11/contract"
	"github.com/dapr/durabletask-go/workflow"
	dapr "github.com/dapr/go-sdk/client"
)

type fakeState struct {
	dapr.Client
	data map[string][]byte
}

func (f fakeState) GetState(_ context.Context, _, key string, _ map[string]string) (*dapr.StateItem, error) {
	return &dapr.StateItem{Value: f.data[key]}, nil
}

func (f fakeState) SaveState(_ context.Context, _, key string, data []byte, _ map[string]string, _ ...dapr.StateOption) error {
	f.data[key] = data
	return nil
}

type fakeActivity struct {
	workflow.ActivityContext
	input any
}

func (f fakeActivity) Context() context.Context { return context.Background() }

func (f fakeActivity) GetInput(out any) error {
	b, err := json.Marshal(f.input)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, out)
}

func TestPaintKiteFailsOncePerInstance(t *testing.T) {
	state, appID = fakeState{data: map[string][]byte{}}, "app-b"
	for _, id := range []string{"run-1", "run-2"} {
		kite := fakeActivity{input: contract.PaintRequest{InstanceID: id, Toy: "KITE", Colour: "red"}}
		if _, err := Paint(kite); err == nil {
			t.Errorf("%s: first KITE attempt passed", id)
		}
		if got, err := Paint(kite); err != nil || got != (contract.PaintedToy{Toy: "KITE", Colour: "red", PaintedBy: "app-b", Attempts: 2}) {
			t.Errorf("%s: second KITE attempt = %v, %v", id, got, err)
		}
		doll := fakeActivity{input: contract.PaintRequest{InstanceID: id, Toy: "DOLL", Colour: "red"}}
		if got, err := Paint(doll); err != nil || got.(contract.PaintedToy).Attempts != 1 {
			t.Errorf("%s: DOLL = %v, %v", id, got, err)
		}
	}
}

func TestQualityCheckWantsEveryToyInColour(t *testing.T) {
	appID = "app-b"
	for colour, want := range map[string]bool{"red": true, "blue": false} {
		got, err := QualityCheck(fakeActivity{input: contract.CheckRequest{Colour: "red",
			Toys: []contract.PaintedToy{{Toy: "DOLL", Colour: "red"}, {Toy: "KITE", Colour: colour}}}})
		if err != nil || got != (contract.CheckResult{Passed: want, CheckedBy: "app-b"}) {
			t.Errorf("KITE in %s: got %v, %v", colour, got, err)
		}
	}
}
