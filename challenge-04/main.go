// Challenge 04: monitor one reindeer, one cycle per continue-as-new generation.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/dapr/durabletask-go/workflow"
	dapr "github.com/dapr/go-sdk/client"
)

const (
	interval          = 3 * time.Second
	maxHeartRate      = 85
	maxHarnessTension = 400
)

type Alert struct {
	Cycle  int    `json:"cycle"`
	Metric string `json:"metric"`
	Value  int    `json:"value"`
}

// MonitorState is the workflow input, carried into each new generation.
type MonitorState struct {
	Reindeer    string  `json:"reindeer"`
	Cycle       int     `json:"cycle"`
	CycleBudget int     `json:"cycleBudget"`
	Alerts      []Alert `json:"alerts"`
}

type ReadingRequest struct {
	Reindeer string `json:"reindeer"`
	Cycle    int    `json:"cycle"`
}

type Reading struct {
	HeartRate      int  `json:"heartRate"`
	HarnessTension int  `json:"harnessTension"`
	FlightReady    bool `json:"flightReady"`
}

type Report struct {
	Reindeer   string  `json:"reindeer"`
	Status     string  `json:"status"`
	CyclesRun  int     `json:"cyclesRun"`
	AlertCount int     `json:"alertCount"`
	Alerts     []Alert `json:"alerts"`
}

var telemetry = map[ReadingRequest]Reading{
	{"Comet", 1}: {62, 310, false},
	{"Comet", 2}: {91, 320, false},
	{"Comet", 3}: {70, 455, false},
	{"Comet", 4}: {66, 300, true},
}

func ReindeerMonitorWorkflow(ctx *workflow.WorkflowContext) (any, error) {
	var state MonitorState
	if err := ctx.GetInput(&state); err != nil {
		return nil, err
	}

	var reading Reading
	if err := ctx.CallActivity(ReadTelemetry, workflow.WithActivityInput(ReadingRequest{
		Reindeer: state.Reindeer, Cycle: state.Cycle,
	})).Await(&reading); err != nil {
		return nil, err
	}
	state.Alerts = append(state.Alerts, checkReading(state.Cycle, reading)...)

	if status := stopStatus(state, reading); status != "" {
		return Report{
			Reindeer:   state.Reindeer,
			Status:     status,
			CyclesRun:  state.Cycle,
			AlertCount: len(state.Alerts),
			Alerts:     state.Alerts,
		}, nil
	}

	if err := ctx.CreateTimer(interval).Await(nil); err != nil {
		return nil, err
	}
	state.Cycle++
	ctx.ContinueAsNew(state)
	return nil, nil
}

// ReadTelemetry returns the reading for one reindeer and cycle.
func ReadTelemetry(ctx workflow.ActivityContext) (any, error) {
	var req ReadingRequest
	if err := ctx.GetInput(&req); err != nil {
		return nil, err
	}
	reading, ok := telemetry[req]
	if !ok {
		return nil, fmt.Errorf("no telemetry for %s in cycle %d", req.Reindeer, req.Cycle)
	}
	return reading, nil
}

func checkReading(cycle int, r Reading) []Alert {
	alerts := []Alert{}
	if r.HeartRate > maxHeartRate {
		alerts = append(alerts, Alert{cycle, "heartRate", r.HeartRate})
	}
	if r.HarnessTension > maxHarnessTension {
		alerts = append(alerts, Alert{cycle, "harnessTension", r.HarnessTension})
	}
	return alerts
}

// stopStatus returns "" while the monitor should keep going.
func stopStatus(s MonitorState, r Reading) string {
	switch {
	case r.FlightReady:
		return "flight-ready"
	case s.Cycle >= s.CycleBudget:
		return "budget-exhausted"
	default:
		return ""
	}
}

func main() {
	r := workflow.NewRegistry()
	if err := r.AddWorkflow(ReindeerMonitorWorkflow); err != nil {
		log.Fatal(err)
	}
	if err := r.AddActivity(ReadTelemetry); err != nil {
		log.Fatal(err)
	}

	client, err := dapr.NewWorkflowClient()
	if err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()
	if err := client.StartWorker(ctx, r); err != nil {
		log.Fatal(err)
	}

	input := MonitorState{Reindeer: "Comet", Cycle: 1, CycleBudget: 6, Alerts: []Alert{}}
	id, err := client.ScheduleWorkflow(ctx, "ReindeerMonitorWorkflow", workflow.WithInput(input))
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("started workflow instance %s", id)

	meta, err := client.WaitForWorkflowCompletion(ctx, id)
	if err != nil {
		log.Fatal(err)
	}
	var out Report
	if err := json.Unmarshal([]byte(meta.Output.GetValue()), &out); err != nil {
		log.Fatalf("workflow %s ended %s: %v", id, meta.String(), err)
	}
	pretty, _ := json.MarshalIndent(out, "", "  ")
	fmt.Printf("instance %s %s\n%s\n", id, meta.String(), pretty)
}
