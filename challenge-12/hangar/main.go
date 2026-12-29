// Challenge 12, app B (hangar): fuels the sleigh. station's workflow schedules FuelSleigh across apps.
package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/DreamsOfImran/advent-of-workflow/challenge-12/contract"
	"github.com/dapr/durabletask-go/workflow"
	dapr "github.com/dapr/go-sdk/client"
)

const fuelKgPerLoad = 90

// appID is the app ID this process really runs under. Set once in main.
var appID string

func FuelSleigh(ctx workflow.ActivityContext) (any, error) {
	var req contract.FuelRequest
	if err := ctx.GetInput(&req); err != nil {
		return nil, err
	}
	fuel := contract.FuelResult{FuelKg: req.TotalSleighLoads * fuelKgPerLoad, FueledBy: appID}
	log.Printf("FuelSleigh %d loads, %d kg", req.TotalSleighLoads, fuel.FuelKg)
	return fuel, nil
}

func main() {
	r := workflow.NewRegistry()
	if err := r.AddActivity(FuelSleigh); err != nil {
		log.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	client, err := dapr.NewClient()
	if err != nil {
		log.Fatal(err)
	}
	meta, err := client.GetMetadata(ctx)
	if err != nil {
		log.Fatal(err)
	}
	appID = meta.ID

	worker, err := dapr.NewWorkflowClient()
	if err != nil {
		log.Fatal(err)
	}
	if err := worker.StartWorker(ctx, r); err != nil {
		log.Fatal(err)
	}
	log.Printf("%s is ready", appID)
	<-ctx.Done()
}
