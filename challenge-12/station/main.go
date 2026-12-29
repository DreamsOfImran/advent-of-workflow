// Challenge 12, app A (station): the Christmas Eve launch. This process only hosts the workflows.
// The launch is started, watched and controlled from outside, through Dapr's workflow management API.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/DreamsOfImran/advent-of-workflow/challenge-12/contract"
	"github.com/dapr/durabletask-go/workflow"
	dapr "github.com/dapr/go-sdk/client"
)

const (
	goNoGoEvent       = "go-no-go"
	goNoGoTimeout     = 10 * time.Minute
	householdsPerLoad = 50
)

type Launch struct {
	LaunchID  string     `json:"launchId"`
	Districts []District `json:"districts"`
}

type District struct {
	District   string `json:"district"`
	Households int    `json:"households"`
}

type DistrictPlan struct {
	District    string `json:"district"`
	SleighLoads int    `json:"sleighLoads"`
	ManifestID  string `json:"manifestId"`
}

type Decision struct {
	Decision string `json:"decision"`
}

type LaunchResult struct {
	LaunchID         string              `json:"launchId"`
	Status           string              `json:"status"` // launched or scrubbed
	Districts        []DistrictPlan      `json:"districts"`
	TotalSleighLoads int                 `json:"totalSleighLoads"`
	Fuel             contract.FuelResult `json:"fuel"`
}

// LaunchWorkflow plans every district in parallel, has hangar fuel the sleigh, then holds for the
// flight director. Without a decision before the timeout, the launch is scrubbed.
func LaunchWorkflow(ctx *workflow.WorkflowContext) (any, error) {
	var in Launch
	if err := ctx.GetInput(&in); err != nil {
		return nil, err
	}
	res := LaunchResult{LaunchID: in.LaunchID, Status: "scrubbed", Districts: make([]DistrictPlan, len(in.Districts))}

	// Fan out: schedule every district first, then wait for them together.
	children := make([]workflow.Task, len(in.Districts))
	for i, d := range in.Districts {
		children[i] = ctx.CallChildWorkflow(DistrictWorkflow, workflow.WithChildWorkflowInput(d))
	}
	for i, child := range children {
		if err := child.Await(&res.Districts[i]); err != nil {
			return nil, fmt.Errorf("district %s: %w", in.Districts[i].District, err)
		}
		res.TotalSleighLoads += res.Districts[i].SleighLoads
	}

	if err := ctx.CallActivity(contract.FuelSleigh,
		workflow.WithActivityAppID(contract.Hangar),
		workflow.WithActivityInput(contract.FuelRequest{TotalSleighLoads: res.TotalSleighLoads}),
		workflow.WithActivityRetryPolicy(&workflow.RetryPolicy{
			MaxAttempts:          3,
			InitialRetryInterval: time.Second,
			BackoffCoefficient:   2,
			MaxRetryInterval:     10 * time.Second,
		}),
	).Await(&res.Fuel); err != nil {
		return nil, fmt.Errorf("fuel sleigh: %w", err)
	}

	// Whichever finishes first wins, the decision or the timer.
	decision := ctx.WaitForExternalEvent(goNoGoEvent, -1)
	winner, err := ctx.Select(decision, ctx.CreateTimer(goNoGoTimeout))
	if err != nil {
		return nil, err
	}
	if winner == 0 {
		var d Decision
		if err := decision.Await(&d); err != nil {
			return nil, err
		}
		switch d.Decision {
		case "go":
			res.Status = "launched"
		case "no-go":
		default:
			return nil, fmt.Errorf("invalid decision %q", d.Decision)
		}
	}
	return res, nil
}

// DistrictWorkflow chains the two planning steps: the manifest is printed from the planned loads.
func DistrictWorkflow(ctx *workflow.WorkflowContext) (any, error) {
	var d District
	if err := ctx.GetInput(&d); err != nil {
		return nil, err
	}
	plan := DistrictPlan{District: d.District}
	if err := ctx.CallActivity(PlanSleighLoads, workflow.WithActivityInput(d)).Await(&plan.SleighLoads); err != nil {
		return nil, err
	}
	if err := ctx.CallActivity(PrintManifest, workflow.WithActivityInput(plan)).Await(&plan.ManifestID); err != nil {
		return nil, err
	}
	return plan, nil
}

// PlanSleighLoads returns how many loads the district needs.
func PlanSleighLoads(ctx workflow.ActivityContext) (any, error) {
	var d District
	if err := ctx.GetInput(&d); err != nil {
		return nil, err
	}
	return sleighLoads(d.Households), nil
}

func sleighLoads(households int) int {
	return (households + householdsPerLoad - 1) / householdsPerLoad // rounded up
}

// PrintManifest logs the district's planned loads and returns the manifest ID.
func PrintManifest(ctx workflow.ActivityContext) (any, error) {
	var plan DistrictPlan
	if err := ctx.GetInput(&plan); err != nil {
		return nil, err
	}
	id := "MAN-" + plan.District
	log.Printf("%s: %d sleigh loads", id, plan.SleighLoads)
	return id, nil
}

func main() {
	r := workflow.NewRegistry()
	for _, w := range []workflow.Workflow{LaunchWorkflow, DistrictWorkflow} {
		if err := r.AddWorkflow(w); err != nil {
			log.Fatal(err)
		}
	}
	for _, a := range []workflow.Activity{PlanSleighLoads, PrintManifest} {
		if err := r.AddActivity(a); err != nil {
			log.Fatal(err)
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	client, err := dapr.NewWorkflowClient()
	if err != nil {
		log.Fatal(err)
	}
	if err := client.StartWorker(ctx, r); err != nil {
		log.Fatal(err)
	}
	log.Print("station is ready")
	<-ctx.Done()
}
