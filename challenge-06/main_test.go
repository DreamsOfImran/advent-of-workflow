package main

import (
	"context"
	"encoding/json"
	"reflect"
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

func TestTubeFailsFirstAttemptsPerInstance(t *testing.T) {
	state = fakeState{data: map[string][]byte{}}
	for _, instance := range []string{"run-1", "run-2"} { // a new instance starts from zero
		in := fakeActivity{input: TubeTest{instance, Tube{"T1", 2}}}
		for attempt := 1; attempt <= 2; attempt++ {
			if _, err := TestTube(in); err == nil {
				t.Fatalf("%s attempt %d passed, want failure", instance, attempt)
			}
		}
		got, err := TestTube(in)
		if err != nil || got != (TubeResult{"T1", 3}) {
			t.Fatalf("%s attempt 3 = %v, %v", instance, got, err)
		}
	}
}

func TestBuildReportListsWornInInputOrder(t *testing.T) {
	got := buildReport("B", []TubeResult{{"T9", 2}, {"T1", 1}, {"T3", 4}})
	if got.TotalAttempts != 7 || got.WornCount != 2 || !reflect.DeepEqual(got.Worn, []string{"T9", "T3"}) {
		t.Errorf("got %+v", got)
	}
}
