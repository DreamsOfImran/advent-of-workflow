// Challenge 05: plan delivery with one child workflow per district.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	"github.com/dapr/durabletask-go/workflow"
	dapr "github.com/dapr/go-sdk/client"
)

const householdsPerSleigh = 50

type District struct {
	District   string `json:"district"`
	Households int    `json:"households"`
}

type PlanRequest struct {
	PlanID    string     `json:"planId"`
	Districts []District `json:"districts"`
}

type DistrictPlan struct {
	District    string `json:"district"`
	Households  int    `json:"households"`
	SleighLoads int    `json:"sleighLoads"`
	ManifestID  string `json:"manifestId"`
}

type StationPlan struct {
	PlanID           string         `json:"planId"`
	Districts        []DistrictPlan `json:"districts"`
	TotalHouseholds  int            `json:"totalHouseholds"`
	TotalSleighLoads int            `json:"totalSleighLoads"`
}

// StationPlanWorkflow is the parent: one child workflow per district.
func StationPlanWorkflow(ctx *workflow.WorkflowContext) (any, error) {
	var req PlanRequest
	if err := ctx.GetInput(&req); err != nil {
		return nil, err
	}

	children := make([]workflow.Task, len(req.Districts))
	for i, d := range req.Districts {
		children[i] = ctx.CallChildWorkflow(DistrictPlanWorkflow, workflow.WithChildWorkflowInput(d))
	}

	plans := make([]DistrictPlan, len(children))
	for i, child := range children {
		if err := child.Await(&plans[i]); err != nil {
			return nil, fmt.Errorf("district %s: %w", req.Districts[i].District, err)
		}
	}
	return combine(req.PlanID, plans), nil
}

// DistrictPlanWorkflow is the child: three chained activities for one district.
func DistrictPlanWorkflow(ctx *workflow.WorkflowContext) (any, error) {
	var d District
	if err := ctx.GetInput(&d); err != nil {
		return nil, err
	}
	plan := DistrictPlan{District: d.District}

	if err := ctx.CallActivity(LoadRoster, workflow.WithActivityInput(d)).Await(&plan.Households); err != nil {
		return nil, err
	}
	if err := ctx.CallActivity(AllocateCapacity, workflow.WithActivityInput(plan.Households)).Await(&plan.SleighLoads); err != nil {
		return nil, err
	}
	if err := ctx.CallActivity(SealManifest, workflow.WithActivityInput(plan)).Await(&plan.ManifestID); err != nil {
		return nil, err
	}
	return plan, nil
}

// LoadRoster returns the district's household count.
func LoadRoster(ctx workflow.ActivityContext) (any, error) {
	var d District
	if err := ctx.GetInput(&d); err != nil {
		return nil, err
	}
	return d.Households, nil
}

// AllocateCapacity returns how many sleigh loads the households need.
func AllocateCapacity(ctx workflow.ActivityContext) (any, error) {
	var households int
	if err := ctx.GetInput(&households); err != nil {
		return nil, err
	}
	return sleighLoads(households), nil
}

// SealManifest returns the district's manifest ID.
func SealManifest(ctx workflow.ActivityContext) (any, error) {
	var plan DistrictPlan
	if err := ctx.GetInput(&plan); err != nil {
		return nil, err
	}
	return "MAN-" + plan.District, nil
}

// sleighLoads rounds up, so a part-filled sleigh still counts as a load.
func sleighLoads(households int) int {
	return (households + householdsPerSleigh - 1) / householdsPerSleigh
}

func combine(planID string, plans []DistrictPlan) StationPlan {
	station := StationPlan{PlanID: planID, Districts: plans}
	for _, p := range plans {
		station.TotalHouseholds += p.Households
		station.TotalSleighLoads += p.SleighLoads
	}
	return station
}

func main() {
	r := workflow.NewRegistry()
	for _, w := range []workflow.Workflow{StationPlanWorkflow, DistrictPlanWorkflow} {
		if err := r.AddWorkflow(w); err != nil {
			log.Fatal(err)
		}
	}
	for _, a := range []workflow.Activity{LoadRoster, AllocateCapacity, SealManifest} {
		if err := r.AddActivity(a); err != nil {
			log.Fatal(err)
		}
	}

	client, err := dapr.NewWorkflowClient()
	if err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()
	if err := client.StartWorker(ctx, r); err != nil {
		log.Fatal(err)
	}

	input := PlanRequest{PlanID: "PLAN-24", Districts: []District{
		{"north-ridge", 120}, {"glacier-bay", 75}, {"aurora-flats", 210},
	}}
	id, err := client.ScheduleWorkflow(ctx, "StationPlanWorkflow", workflow.WithInput(input))
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("started workflow instance %s", id)

	meta, err := client.WaitForWorkflowCompletion(ctx, id)
	if err != nil {
		log.Fatal(err)
	}
	var out StationPlan
	if err := json.Unmarshal([]byte(meta.Output.GetValue()), &out); err != nil {
		log.Fatalf("workflow %s ended %s: %v", id, meta.String(), err)
	}
	pretty, _ := json.MarshalIndent(out, "", "  ")
	fmt.Printf("instance %s %s\n%s\n", id, meta.String(), pretty)
}
