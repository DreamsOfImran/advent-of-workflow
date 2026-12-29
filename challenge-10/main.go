// Challenge 10: assemble crates as widely as the workflow likes, while config.yaml has the runtime
// run at most three Assemble activities at once.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"slices"
	"strconv"
	"time"

	"github.com/dapr/durabletask-go/workflow"
	dapr "github.com/dapr/go-sdk/client"
)

const stateStore = "statestore"

// state is the Dapr client Assemble keeps its attempt counts with. Set once in main.
var state dapr.Client

var weightGrams = map[string]int{
	"TRAIN": 1200, "DOLL": 450, "KITE": 300, "ROBOT": 2100, "DRUM": 950, "BLOCKS": 600, "PUZZLE": 350,
}

type Crate struct {
	CrateID string   `json:"crateId"`
	Toys    []string `json:"toys"`
}

type Batch struct {
	BatchID string  `json:"batchId"`
	Crates  []Crate `json:"crates"`
}

// AssembleRequest carries the instance ID because the Go activity context doesn't expose it.
type AssembleRequest struct {
	InstanceID string `json:"instanceId"`
	Toy        string `json:"toy"`
}

type AssembledToy struct {
	Toy         string `json:"toy"`
	WeightGrams int    `json:"weightGrams"`
}

type CrateResult struct {
	CrateID     string `json:"crateId"`
	ItemCount   int    `json:"itemCount"`
	WeightGrams int    `json:"weightGrams"`
}

type BatchResult struct {
	BatchID          string        `json:"batchId"`
	Crates           []CrateResult `json:"crates"`
	TotalItems       int           `json:"totalItems"`
	TotalWeightGrams int           `json:"totalWeightGrams"`
}

// BatchWorkflow is the parent: one CrateWorkflow per crate, all at once.
func BatchWorkflow(ctx *workflow.WorkflowContext) (any, error) {
	var batch Batch
	if err := ctx.GetInput(&batch); err != nil {
		return nil, err
	}
	children := make([]workflow.Task, len(batch.Crates))
	for i, crate := range batch.Crates {
		children[i] = ctx.CallChildWorkflow(CrateWorkflow, workflow.WithChildWorkflowInput(crate))
	}
	crates := make([]CrateResult, len(children))
	for i, child := range children {
		if err := child.Await(&crates[i]); err != nil {
			return nil, fmt.Errorf("crate %s: %w", batch.Crates[i].CrateID, err)
		}
	}
	return sumBatch(batch.BatchID, crates), nil
}

// CrateWorkflow fans out one Assemble per toy. It doesn't limit anything: config.yaml does.
func CrateWorkflow(ctx *workflow.WorkflowContext) (any, error) {
	var crate Crate
	if err := ctx.GetInput(&crate); err != nil {
		return nil, err
	}
	tasks := make([]workflow.Task, len(crate.Toys))
	for i, toy := range crate.Toys {
		tasks[i] = ctx.CallActivity(Assemble,
			workflow.WithActivityInput(AssembleRequest{ctx.ID(), toy}),
			workflow.WithActivityRetryPolicy(&workflow.RetryPolicy{
				MaxAttempts:          3,
				InitialRetryInterval: time.Second,
				BackoffCoefficient:   2,
				MaxRetryInterval:     10 * time.Second,
			}))
	}

	// A retry only moves forward while its task is being waited on, so wait on every unfinished
	// toy together rather than one by one.
	for pending := slices.Clone(tasks); len(pending) > 0; {
		i, err := ctx.Select(pending...)
		if err != nil {
			return nil, err
		}
		pending = slices.Delete(pending, i, i+1)
	}

	result := CrateResult{CrateID: crate.CrateID}
	for i, task := range tasks {
		var toy AssembledToy
		if err := task.Await(&toy); err != nil {
			return nil, fmt.Errorf("toy %s: %w", crate.Toys[i], err)
		}
		result.ItemCount++
		result.WeightGrams += toy.WeightGrams
	}
	return result, nil
}

// Assemble returns the toy's weight. ROBOT fails on its first attempt in each crate.
func Assemble(ctx workflow.ActivityContext) (any, error) {
	var req AssembleRequest
	if err := ctx.GetInput(&req); err != nil {
		return nil, err
	}
	weight, ok := weightGrams[req.Toy]
	if !ok {
		return nil, fmt.Errorf("unknown toy %q", req.Toy)
	}
	attempts, err := countAttempt(ctx.Context(), req.InstanceID+"-"+req.Toy)
	if err != nil {
		return nil, err
	}
	if req.Toy == "ROBOT" && attempts == 1 {
		return nil, fmt.Errorf("the ROBOT's arm fell off on attempt %d", attempts)
	}
	return AssembledToy{req.Toy, weight}, nil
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

func sumBatch(batchID string, crates []CrateResult) BatchResult {
	batch := BatchResult{BatchID: batchID, Crates: crates}
	for _, c := range crates {
		batch.TotalItems += c.ItemCount
		batch.TotalWeightGrams += c.WeightGrams
	}
	return batch
}

func main() {
	r := workflow.NewRegistry()
	for _, w := range []workflow.Workflow{BatchWorkflow, CrateWorkflow} {
		if err := r.AddWorkflow(w); err != nil {
			log.Fatal(err)
		}
	}
	if err := r.AddActivity(Assemble); err != nil {
		log.Fatal(err)
	}

	var err error
	if state, err = dapr.NewClient(); err != nil {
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

	input := Batch{BatchID: "BATCH-19", Crates: []Crate{
		{"C1", []string{"TRAIN", "DOLL", "KITE", "ROBOT"}},
		{"C2", []string{"DRUM", "BLOCKS", "PUZZLE", "DOLL"}},
		{"C3", []string{"ROBOT", "TRAIN", "BLOCKS", "KITE"}},
	}}
	id, err := client.ScheduleWorkflow(ctx, "BatchWorkflow", workflow.WithInput(input))
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("started workflow instance %s", id)

	meta, err := client.WaitForWorkflowCompletion(ctx, id)
	if err != nil {
		log.Fatal(err)
	}
	var out BatchResult
	if err := json.Unmarshal([]byte(meta.Output.GetValue()), &out); err != nil {
		log.Fatalf("workflow %s ended %s: %v", id, meta.String(), err)
	}
	pretty, _ := json.MarshalIndent(out, "", "  ")
	fmt.Printf("instance %s %s\n%s\n", id, meta.String(), pretty)
}
