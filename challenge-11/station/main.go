// Challenge 11, app A (station): the workflow. Its activities live only in southern-workshop, and
// the workflow schedules them there by app ID.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/signal"
	"slices"
	"syscall"
	"time"

	"github.com/DreamsOfImran/advent-of-workflow/challenge-11/contract"
	"github.com/dapr/durabletask-go/workflow"
	dapr "github.com/dapr/go-sdk/client"
)

const (
	confirmationEvent   = "shipment-confirmed"
	confirmationTimeout = 30 * time.Second
)

type Shipment struct {
	ShipmentID string   `json:"shipmentId"`
	Toys       []string `json:"toys"`
	Colour     string   `json:"colour"`
}

type Confirmation struct {
	Carrier string `json:"carrier"`
}

type ShipmentResult struct {
	ShipmentID    string                `json:"shipmentId"`
	Toys          []contract.PaintedToy `json:"toys"`
	PaintAttempts int                   `json:"paintAttempts"`
	Carrier       string                `json:"carrier"`
	QualityCheck  contract.CheckResult  `json:"qualityCheck"`
}

func ShipmentWorkflow(ctx *workflow.WorkflowContext) (any, error) {
	var in Shipment
	if err := ctx.GetInput(&in); err != nil {
		return nil, err
	}

	paints := make([]workflow.Task, len(in.Toys))
	for i, toy := range in.Toys {
		paints[i] = ctx.CallActivity(contract.Paint,
			workflow.WithActivityAppID(contract.SouthernWorkshop),
			workflow.WithActivityInput(contract.PaintRequest{InstanceID: ctx.ID(), Toy: toy, Colour: in.Colour}),
			workflow.WithActivityRetryPolicy(&workflow.RetryPolicy{
				MaxAttempts:          3,
				InitialRetryInterval: time.Second,
				BackoffCoefficient:   2,
				MaxRetryInterval:     10 * time.Second,
			}))
	}
	// A retry only moves forward while its task is being waited on, so wait on every unfinished
	// toy together rather than one by one.
	for pending := slices.Clone(paints); len(pending) > 0; {
		i, err := ctx.Select(pending...)
		if err != nil {
			return nil, err
		}
		pending = slices.Delete(pending, i, i+1)
	}

	res := ShipmentResult{ShipmentID: in.ShipmentID, Toys: make([]contract.PaintedToy, len(paints)), Carrier: "unconfirmed"}
	for i, paint := range paints {
		if err := paint.Await(&res.Toys[i]); err != nil {
			return nil, fmt.Errorf("paint %s: %w", in.Toys[i], err)
		}
		res.PaintAttempts += res.Toys[i].Attempts
	}

	// Whichever finishes first wins, the confirmation or the timer.
	confirmed := ctx.WaitForExternalEvent(confirmationEvent, -1)
	winner, err := ctx.Select(confirmed, ctx.CreateTimer(confirmationTimeout))
	if err != nil {
		return nil, err
	}
	if winner == 0 {
		var c Confirmation
		if err := confirmed.Await(&c); err != nil {
			return nil, err
		}
		res.Carrier = c.Carrier
	}

	if err := ctx.CallActivity(contract.QualityCheck,
		workflow.WithActivityAppID(contract.SouthernWorkshop),
		workflow.WithActivityInput(contract.CheckRequest{Colour: in.Colour, Toys: res.Toys}),
	).Await(&res.QualityCheck); err != nil {
		return nil, fmt.Errorf("quality check: %w", err)
	}
	return res, nil
}

func main() {
	r := workflow.NewRegistry()
	if err := r.AddWorkflow(ShipmentWorkflow); err != nil {
		log.Fatal(err)
	}
	client, err := dapr.NewWorkflowClient()
	if err != nil {
		log.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := client.StartWorker(ctx, r); err != nil {
		log.Fatal(err)
	}

	id, err := client.ScheduleWorkflow(ctx, "ShipmentWorkflow", workflow.WithInput(
		Shipment{ShipmentID: "SH-21", Toys: []string{"TRAIN", "DOLL", "KITE"}, Colour: "red"}))
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("started workflow instance %s", id)

	// The event is kept if it arrives before the workflow waits for it. SKIP_CONFIRMATION lets the
	// timer win instead.
	if os.Getenv("SKIP_CONFIRMATION") == "" {
		time.Sleep(5 * time.Second)
		if err := client.RaiseEvent(ctx, id, confirmationEvent, workflow.WithEventPayload(Confirmation{Carrier: "polar-express"})); err != nil {
			log.Fatal(err)
		}
		log.Printf("raised %s", confirmationEvent)
	}

	meta, err := client.WaitForWorkflowCompletion(ctx, id)
	if err != nil {
		log.Fatal(err)
	}
	var out ShipmentResult
	if err := json.Unmarshal([]byte(meta.Output.GetValue()), &out); err != nil {
		log.Fatalf("workflow %s ended %s: %v", id, meta.String(), err)
	}
	pretty, _ := json.MarshalIndent(out, "", "  ")
	fmt.Printf("instance %s %s\n%s\n", id, meta.String(), pretty)

	log.Print("done, press Ctrl+C to stop both apps")
	<-ctx.Done()
}
