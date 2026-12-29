// Challenge 08: a launch sequence of child workflows, with an HTTP API to start, watch and control it.
package main

import (
	"cmp"
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/dapr/durabletask-go/workflow"
	dapr "github.com/dapr/go-sdk/client"
)

const goNoGoEvent = "go-no-go"

type Mission struct {
	MissionID   string   `json:"missionId"`
	Stages      []string `json:"stages"`
	HoldSeconds int      `json:"holdSeconds"`
}

type StageResult struct {
	Stage  string `json:"stage"`
	Status string `json:"status"`
}

type Decision struct {
	Decision string `json:"decision"`
}

type LaunchResult struct {
	MissionID       string        `json:"missionId"`
	Status          string        `json:"status"` // launched or scrubbed
	Stages          []StageResult `json:"stages"`
	StagesCompleted int           `json:"stagesCompleted"`
}

// LaunchWorkflow runs each stage as a child workflow with a hold in between, then waits for the
// flight director's decision before igniting.
func LaunchWorkflow(ctx *workflow.WorkflowContext) (any, error) {
	var m Mission
	if err := ctx.GetInput(&m); err != nil {
		return nil, err
	}
	result := LaunchResult{MissionID: m.MissionID}

	runStage := func(stage string) error {
		var done StageResult
		if err := ctx.CallChildWorkflow(StageWorkflow, workflow.WithChildWorkflowInput(stage)).Await(&done); err != nil {
			return fmt.Errorf("stage %s: %w", stage, err)
		}
		result.Stages = append(result.Stages, done)
		result.StagesCompleted++
		return nil
	}

	for i, stage := range m.Stages {
		if i > 0 {
			if err := ctx.CreateTimer(time.Duration(m.HoldSeconds) * time.Second).Await(nil); err != nil {
				return nil, err
			}
		}
		if err := runStage(stage); err != nil {
			return nil, err
		}
	}

	var d Decision
	if err := ctx.WaitForExternalEvent(goNoGoEvent, -1).Await(&d); err != nil {
		return nil, err
	}
	switch d.Decision {
	case "go":
		if err := runStage("ignite"); err != nil {
			return nil, err
		}
		result.Status = "launched"
	case "no-go":
		result.Status = "scrubbed"
	default:
		return nil, fmt.Errorf("invalid decision %q", d.Decision)
	}
	return result, nil
}

// StageWorkflow is the child workflow for one launch stage.
func StageWorkflow(ctx *workflow.WorkflowContext) (any, error) {
	var stage string
	if err := ctx.GetInput(&stage); err != nil {
		return nil, err
	}
	return StageResult{Stage: stage, Status: "complete"}, nil
}

func main() {
	r := workflow.NewRegistry()
	for _, w := range []workflow.Workflow{LaunchWorkflow, StageWorkflow} {
		if err := r.AddWorkflow(w); err != nil {
			log.Fatal(err)
		}
	}
	client, err := dapr.NewWorkflowClient()
	if err != nil {
		log.Fatal(err)
	}
	if err := client.StartWorker(context.Background(), r); err != nil {
		log.Fatal(err)
	}

	// Localhost only: the API has no authentication.
	addr := "localhost:" + cmp.Or(os.Getenv("PORT"), "5100")
	log.Printf("mission control on http://%s", addr)
	log.Fatal(http.ListenAndServe(addr, newAPI(client)))
}
