package main

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/dapr/durabletask-go/workflow"
	dapr "github.com/dapr/go-sdk/client"
)

const stateStore = "statestore"

// state is the Dapr client CheckAirspace keeps its attempt count with. Set once in main.
var state dapr.Client

// RoutePlannerV2 plans each region in a child workflow, then checks the airspace.
func RoutePlannerV2(ctx *workflow.WorkflowContext) (any, error) {
	var route Route
	if err := ctx.GetInput(&route); err != nil {
		return nil, err
	}
	if err := ctx.WaitForExternalEvent("dispatch", -1).Await(nil); err != nil {
		return nil, err
	}
	plan := RoutePlan{RouteID: route.RouteID, Version: "v2"}
	for _, region := range route.Regions {
		var planned RegionPlan
		if err := ctx.CallChildWorkflow(RegionPlanner, workflow.WithChildWorkflowInput(region)).Await(&planned); err != nil {
			return nil, err
		}
		plan.add(planned)
	}

	// The Go activity context doesn't expose the instance ID, so it goes in the input.
	err := ctx.CallActivity(CheckAirspace,
		workflow.WithActivityInput(ctx.ID()),
		workflow.WithActivityRetryPolicy(&workflow.RetryPolicy{
			MaxAttempts:          3,
			InitialRetryInterval: time.Second,
			BackoffCoefficient:   2,
			MaxRetryInterval:     10 * time.Second,
		})).Await(&plan.Airspace)
	if err != nil {
		return nil, err
	}
	return plan, nil
}

// RegionPlanner is the child workflow that plans one region.
func RegionPlanner(ctx *workflow.WorkflowContext) (any, error) {
	var region string
	if err := ctx.GetInput(&region); err != nil {
		return nil, err
	}
	var planned RegionPlan
	if err := ctx.CallActivity(PlanRegion, workflow.WithActivityInput(region)).Await(&planned); err != nil {
		return nil, err
	}
	return planned, nil
}

// CheckAirspace fails on an instance's first attempt and passes after that.
func CheckAirspace(ctx workflow.ActivityContext) (any, error) {
	var instanceID string
	if err := ctx.GetInput(&instanceID); err != nil {
		return nil, err
	}
	attempts, err := countAttempt(ctx.Context(), instanceID+"-airspace")
	if err != nil {
		return nil, err
	}
	if attempts == 1 {
		return nil, errors.New("airspace radar is warming up")
	}
	return "clear", nil
}

// countAttempt adds one to the count stored under key and returns the new count.
func countAttempt(ctx context.Context, key string) (int, error) {
	item, err := state.GetState(ctx, stateStore, key, nil)
	if err != nil {
		return 0, err
	}
	n := 0
	if len(item.Value) > 0 {
		if n, err = strconv.Atoi(string(item.Value)); err != nil {
			return 0, err
		}
	}
	n++
	return n, state.SaveState(ctx, stateStore, key, []byte(strconv.Itoa(n)), nil)
}
