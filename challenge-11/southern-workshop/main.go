// Challenge 11, app B (southern-workshop): the activities. It has no workflow of its own, station
// schedules these across apps.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strconv"
	"syscall"

	"github.com/DreamsOfImran/advent-of-workflow/challenge-11/contract"
	"github.com/dapr/durabletask-go/workflow"
	dapr "github.com/dapr/go-sdk/client"
)

const stateStore = "statestore"

// Set once in main.
var (
	state dapr.Client // keeps Paint's attempt counts
	appID string      // the app ID this process really runs under
)

// Paint paints one toy. KITE fails on its first attempt in each workflow instance.
func Paint(ctx workflow.ActivityContext) (any, error) {
	var req contract.PaintRequest
	if err := ctx.GetInput(&req); err != nil {
		return nil, err
	}
	attempts, err := countAttempt(ctx.Context(), req.InstanceID+"-"+req.Toy)
	if err != nil {
		return nil, err
	}
	log.Printf("Paint %s attempt %d", req.Toy, attempts)
	if req.Toy == "KITE" && attempts == 1 {
		return nil, fmt.Errorf("the KITE blew away on attempt %d", attempts)
	}
	return contract.PaintedToy{Toy: req.Toy, Colour: req.Colour, PaintedBy: appID, Attempts: attempts}, nil
}

// QualityCheck passes when every toy has the requested colour.
func QualityCheck(ctx workflow.ActivityContext) (any, error) {
	var req contract.CheckRequest
	if err := ctx.GetInput(&req); err != nil {
		return nil, err
	}
	res := contract.CheckResult{Passed: true, CheckedBy: appID}
	for _, toy := range req.Toys {
		if toy.Colour != req.Colour {
			res.Passed = false
		}
	}
	log.Printf("QualityCheck passed=%t", res.Passed)
	return res, nil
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

func main() {
	r := workflow.NewRegistry()
	for _, a := range []workflow.Activity{Paint, QualityCheck} {
		if err := r.AddActivity(a); err != nil {
			log.Fatal(err)
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var err error
	if state, err = dapr.NewClient(); err != nil {
		log.Fatal(err)
	}
	meta, err := state.GetMetadata(ctx)
	if err != nil {
		log.Fatal(err)
	}
	appID = meta.ID

	client, err := dapr.NewWorkflowClient()
	if err != nil {
		log.Fatal(err)
	}
	if err := client.StartWorker(ctx, r); err != nil {
		log.Fatal(err)
	}
	log.Printf("%s is ready", appID)
	<-ctx.Done()
}
