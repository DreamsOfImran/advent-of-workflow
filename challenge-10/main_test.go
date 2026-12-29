package main

import (
	"context"
	"encoding/json"
	"testing"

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

func TestAssembleRobotFailsOncePerCrate(t *testing.T) {
	state = fakeState{data: map[string][]byte{}}
	for _, crate := range []string{"batch:0000", "batch:0002"} {
		robot := fakeActivity{input: AssembleRequest{crate, "ROBOT"}}
		if _, err := Assemble(robot); err == nil {
			t.Errorf("%s: first ROBOT attempt passed", crate)
		}
		if got, err := Assemble(robot); err != nil || got != (AssembledToy{"ROBOT", 2100}) {
			t.Errorf("%s: second ROBOT attempt = %v, %v", crate, got, err)
		}
		if got, err := Assemble(fakeActivity{input: AssembleRequest{crate, "KITE"}}); err != nil || got != (AssembledToy{"KITE", 300}) {
			t.Errorf("%s: KITE = %v, %v", crate, got, err)
		}
	}
	if _, err := Assemble(fakeActivity{input: AssembleRequest{"batch:0000", "YOYO"}}); err == nil {
		t.Error("unknown toy was assembled")
	}
}

func TestSumBatch(t *testing.T) {
	got := sumBatch("B", []CrateResult{{"C2", 2, 100}, {"C1", 3, 50}})
	if got.TotalItems != 5 || got.TotalWeightGrams != 150 || got.Crates[0].CrateID != "C2" {
		t.Errorf("got %+v", got)
	}
}
