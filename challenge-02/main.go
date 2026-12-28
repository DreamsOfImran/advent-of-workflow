// Challenge 02: build a crate by fanning out one Manufacture activity per toy.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	"github.com/dapr/durabletask-go/workflow"
	dapr "github.com/dapr/go-sdk/client"
)

type Crate struct {
	CrateID string   `json:"crateId"`
	Toys    []string `json:"toys"`
}

type Toy struct {
	Toy         string `json:"toy"`
	WeightGrams int    `json:"weightGrams"`
	Defective   bool   `json:"defective"`
}

type Manifest struct {
	CrateID          string   `json:"crateId"`
	ToyCount         int      `json:"toyCount"`
	BuiltCount       int      `json:"builtCount"`
	Defective        []string `json:"defective"`
	TotalWeightGrams int      `json:"totalWeightGrams"`
}

var catalogue = map[string]Toy{
	"TRAIN":  {"TRAIN", 1200, false},
	"DOLL":   {"DOLL", 450, false},
	"KITE":   {"KITE", 300, false},
	"ROBOT":  {"ROBOT", 2100, false},
	"DRUM":   {"DRUM", 950, false},
	"BLOCKS": {"BLOCKS", 600, false},
	"PUZZLE": {"PUZZLE", 350, false},
	"YOYO":   {"YOYO", 80, true},
}

func CrateWorkflow(ctx *workflow.WorkflowContext) (any, error) {
	var crate Crate
	if err := ctx.GetInput(&crate); err != nil {
		return nil, err
	}

	// Fan out: schedule every toy before waiting on any of them.
	tasks := make([]workflow.Task, len(crate.Toys))
	for i, code := range crate.Toys {
		tasks[i] = ctx.CallActivity(Manufacture, workflow.WithActivityInput(code))
	}

	// Fan in: all six are already running; collect results in input order.
	toys := make([]Toy, len(tasks))
	for i, t := range tasks {
		if err := t.Await(&toys[i]); err != nil {
			return nil, err
		}
	}
	return buildManifest(crate.CrateID, toys), nil
}

// Manufacture builds one toy. A defective toy is a result, not an error.
func Manufacture(ctx workflow.ActivityContext) (any, error) {
	var code string
	if err := ctx.GetInput(&code); err != nil {
		return nil, err
	}
	toy, ok := catalogue[code]
	if !ok {
		return nil, fmt.Errorf("toy %q is not in the catalogue", code)
	}
	return toy, nil
}

func buildManifest(crateID string, toys []Toy) Manifest {
	m := Manifest{CrateID: crateID, ToyCount: len(toys), Defective: []string{}}
	for _, t := range toys {
		if t.Defective {
			m.Defective = append(m.Defective, t.Toy)
			continue
		}
		m.BuiltCount++
		m.TotalWeightGrams += t.WeightGrams
	}
	return m
}

func main() {
	r := workflow.NewRegistry()
	if err := r.AddWorkflow(CrateWorkflow); err != nil {
		log.Fatal(err)
	}
	if err := r.AddActivity(Manufacture); err != nil {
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

	crate := Crate{CrateID: "CR-7", Toys: []string{"TRAIN", "DOLL", "KITE", "ROBOT", "YOYO", "DRUM"}}
	id, err := client.ScheduleWorkflow(ctx, "CrateWorkflow", workflow.WithInput(crate))
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("started workflow instance %s", id)

	meta, err := client.WaitForWorkflowCompletion(ctx, id)
	if err != nil {
		log.Fatal(err)
	}
	var out Manifest
	if err := json.Unmarshal([]byte(meta.Output.GetValue()), &out); err != nil {
		log.Fatalf("workflow %s ended %s: %v", id, meta.String(), err)
	}
	pretty, _ := json.MarshalIndent(out, "", "  ")
	fmt.Printf("instance %s %s\n%s\n", id, meta.String(), pretty)
}
