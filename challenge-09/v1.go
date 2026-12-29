package main

import (
	"fmt"

	"github.com/dapr/durabletask-go/workflow"
)

type Route struct {
	RouteID string   `json:"routeId"`
	Regions []string `json:"regions"`
}

type RegionPlan struct {
	Region string `json:"region"`
	Legs   int    `json:"legs"`
}

type RoutePlan struct {
	RouteID   string       `json:"routeId"`
	Version   string       `json:"version"`
	Regions   []RegionPlan `json:"regions"`
	Airspace  string       `json:"airspace,omitempty"`
	TotalLegs int          `json:"totalLegs"`
}

func (p *RoutePlan) add(r RegionPlan) {
	p.Regions = append(p.Regions, r)
	p.TotalLegs += r.Legs
}

// RoutePlannerV1 waits for dispatch, then plans each region in order. Its steps are frozen:
// changing them would break every instance in flight.
func RoutePlannerV1(ctx *workflow.WorkflowContext) (any, error) {
	var route Route
	if err := ctx.GetInput(&route); err != nil {
		return nil, err
	}
	if err := ctx.WaitForExternalEvent("dispatch", -1).Await(nil); err != nil {
		return nil, err
	}
	plan := RoutePlan{RouteID: route.RouteID, Version: "v1"}
	for _, region := range route.Regions {
		var planned RegionPlan
		if err := ctx.CallActivity(PlanRegion, workflow.WithActivityInput(region)).Await(&planned); err != nil {
			return nil, err
		}
		plan.add(planned)
	}
	return plan, nil
}

var legsByRegion = map[string]int{"north": 4, "east": 3, "south": 5, "west": 2}

// PlanRegion looks up how many legs a region takes.
func PlanRegion(ctx workflow.ActivityContext) (any, error) {
	var region string
	if err := ctx.GetInput(&region); err != nil {
		return nil, err
	}
	legs, ok := legsByRegion[region]
	if !ok {
		return nil, fmt.Errorf("unknown region %q", region)
	}
	return RegionPlan{Region: region, Legs: legs}, nil
}
