// Challenge 07: book a sleigh run in four steps, and undo the completed ones if a later step fails.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/dapr/durabletask-go/workflow"
	dapr "github.com/dapr/go-sdk/client"
)

type Booking struct {
	BookingID      string `json:"bookingId"`
	Toy            string `json:"toy"`
	Quantity       int    `json:"quantity"`
	WrappingLine   string `json:"wrappingLine"`
	SleighBay      string `json:"sleighBay"`
	Pilot          string `json:"pilot"`
	PilotAvailable bool   `json:"pilotAvailable"`
}

type BookingResult struct {
	BookingID        string   `json:"bookingId"`
	Status           string   `json:"status"` // booked or compensated
	FailedStep       string   `json:"failedStep,omitempty"`
	Reason           string   `json:"reason,omitempty"`
	CompletedSteps   []string `json:"completedSteps"`
	Compensations    []string `json:"compensations"`
	CompensationsRun int      `json:"compensationsRun"`
}

// steps are the reservations in booking order, each with the activity that undoes it.
// AssignPilot is last, so nothing after it can fail and it needs no release.
var steps = []struct{ reserve, release string }{
	{"ReserveStock", "ReleaseStock"},
	{"ReserveWrappingLine", "ReleaseWrappingLine"},
	{"ReserveSleighBay", "ReleaseSleighBay"},
	{"AssignPilot", ""},
}

// SleighBookingWorkflow runs every activity with a retry policy, so a call only returns an error
// once its retries are exhausted.
func SleighBookingWorkflow(ctx *workflow.WorkflowContext) (any, error) {
	var b Booking
	if err := ctx.GetInput(&b); err != nil {
		return nil, err
	}
	return book(b.BookingID, func(activity string) error {
		return ctx.CallActivity(activity,
			workflow.WithActivityInput(b),
			workflow.WithActivityRetryPolicy(&workflow.RetryPolicy{
				MaxAttempts:          3,
				InitialRetryInterval: time.Second,
				BackoffCoefficient:   2,
				MaxRetryInterval:     10 * time.Second,
			})).Await(nil)
	})
}

// book calls each reservation in turn. On the first failure it releases the completed ones, last
// one first. A failed release doesn't stop the others, but it does fail the workflow.
func book(bookingID string, call func(activity string) error) (*BookingResult, error) {
	result := &BookingResult{BookingID: bookingID, Status: "booked", CompletedSteps: []string{}, Compensations: []string{}}
	var releases []string
	for _, step := range steps {
		if err := call(step.reserve); err != nil {
			result.Status = "compensated"
			result.FailedStep = step.reserve
			result.Reason = strings.TrimPrefix(err.Error(), "task failed with an error: ")
			break
		}
		result.CompletedSteps = append(result.CompletedSteps, step.reserve)
		releases = append(releases, step.release)
	}
	if result.Status == "booked" {
		return result, nil
	}

	var errs []error
	for _, release := range slices.Backward(releases) {
		if err := call(release); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", release, err))
			continue
		}
		result.Compensations = append(result.Compensations, release)
	}
	result.CompensationsRun = len(result.Compensations)
	return result, errors.Join(errs...)
}

// describe reads the booking and returns text about it as the activity result.
func describe(ctx workflow.ActivityContext, text func(Booking) string) (any, error) {
	var b Booking
	if err := ctx.GetInput(&b); err != nil {
		return nil, err
	}
	return text(b), nil
}

func ReserveStock(ctx workflow.ActivityContext) (any, error) {
	return describe(ctx, func(b Booking) string { return fmt.Sprintf("reserved %d x %s", b.Quantity, b.Toy) })
}

func ReserveWrappingLine(ctx workflow.ActivityContext) (any, error) {
	return describe(ctx, func(b Booking) string { return "reserved " + b.WrappingLine })
}

func ReserveSleighBay(ctx workflow.ActivityContext) (any, error) {
	return describe(ctx, func(b Booking) string { return "reserved " + b.SleighBay })
}

// AssignPilot fails on every attempt when the pilot isn't available.
func AssignPilot(ctx workflow.ActivityContext) (any, error) {
	var b Booking
	if err := ctx.GetInput(&b); err != nil {
		return nil, err
	}
	if !b.PilotAvailable {
		return nil, fmt.Errorf("pilot %s is not available", b.Pilot)
	}
	return "assigned " + b.Pilot, nil
}

func ReleaseStock(ctx workflow.ActivityContext) (any, error) {
	return describe(ctx, func(b Booking) string { return fmt.Sprintf("released %d x %s", b.Quantity, b.Toy) })
}

func ReleaseWrappingLine(ctx workflow.ActivityContext) (any, error) {
	return describe(ctx, func(b Booking) string { return "released " + b.WrappingLine })
}

func ReleaseSleighBay(ctx workflow.ActivityContext) (any, error) {
	return describe(ctx, func(b Booking) string { return "released " + b.SleighBay })
}

func main() {
	r := workflow.NewRegistry()
	if err := r.AddWorkflow(SleighBookingWorkflow); err != nil {
		log.Fatal(err)
	}
	for _, a := range []workflow.Activity{
		ReserveStock, ReserveWrappingLine, ReserveSleighBay, AssignPilot,
		ReleaseStock, ReleaseWrappingLine, ReleaseSleighBay,
	} {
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

	input := Booking{
		BookingID: "BK-12", Toy: "TRAIN", Quantity: 40, WrappingLine: "WL-2",
		SleighBay: "BAY-4", Pilot: "Rudolph", PilotAvailable: false,
	}
	id, err := client.ScheduleWorkflow(ctx, "SleighBookingWorkflow", workflow.WithInput(input))
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("started workflow instance %s", id)

	meta, err := client.WaitForWorkflowCompletion(ctx, id)
	if err != nil {
		log.Fatal(err)
	}
	var out BookingResult
	if err := json.Unmarshal([]byte(meta.Output.GetValue()), &out); err != nil {
		log.Fatalf("workflow %s ended %s: %v", id, meta.String(), err)
	}
	pretty, _ := json.MarshalIndent(out, "", "  ")
	fmt.Printf("instance %s %s\n%s\n", id, meta.String(), pretty)
}
