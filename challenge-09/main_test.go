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

func TestCheckAirspaceFailsOncePerInstance(t *testing.T) {
	state = fakeState{data: map[string][]byte{}}
	for _, instance := range []string{"run-1", "run-2"} {
		if _, err := CheckAirspace(fakeActivity{input: instance}); err == nil {
			t.Errorf("%s: first attempt passed", instance)
		}
		if got, err := CheckAirspace(fakeActivity{input: instance}); err != nil || got != "clear" {
			t.Errorf("%s: second attempt = %v, %v", instance, got, err)
		}
	}
}

func TestPlanRegion(t *testing.T) {
	var plan RoutePlan
	for _, region := range []string{"north", "east", "south", "west"} {
		got, err := PlanRegion(fakeActivity{input: region})
		if err != nil {
			t.Fatal(err)
		}
		plan.add(got.(RegionPlan))
	}
	if plan.TotalLegs != 14 || len(plan.Regions) != 4 {
		t.Errorf("got %+v", plan)
	}
	if _, err := PlanRegion(fakeActivity{input: "moon"}); err == nil {
		t.Error("unknown region was planned")
	}
}
