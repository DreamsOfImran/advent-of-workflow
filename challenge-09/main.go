// Challenge 09: ship a new version of a workflow while instances of the old one are still running.
package main

import (
	"context"
	"log"
	"os"
	"os/signal"

	"github.com/dapr/durabletask-go/workflow"
	dapr "github.com/dapr/go-sdk/client"
)

// newest is the exact version new routes start on. Instances in flight keep the name they were
// started with, so every version stays registered until its last instance finishes.
const newest = "RoutePlannerV2"

func main() {
	r := workflow.NewRegistry()
	for _, w := range []workflow.Workflow{RoutePlannerV1, RoutePlannerV2, RegionPlanner} {
		if err := r.AddWorkflow(w); err != nil {
			log.Fatal(err)
		}
	}
	for _, a := range []workflow.Activity{PlanRegion, CheckAirspace} {
		if err := r.AddActivity(a); err != nil {
			log.Fatal(err)
		}
	}

	var err error
	if state, err = dapr.NewClient(); err != nil {
		log.Fatal(err)
	}
	client, err := dapr.NewWorkflowClient()
	if err != nil {
		log.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := client.StartWorker(ctx, r); err != nil {
		log.Fatal(err)
	}

	// Each start of the app plans one new route, then keeps working on every route in flight.
	id, err := client.ScheduleWorkflow(ctx, newest, workflow.WithInput(Route{RouteID: "R-9", Regions: []string{"north", "east"}}))
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("started %s instance %s, waiting for dispatch", newest, id)
	<-ctx.Done()
}
