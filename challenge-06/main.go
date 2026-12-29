// Challenge 06: test a bank of tubes in parallel, retrying only the ones that flicker.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/dapr/durabletask-go/workflow"
	dapr "github.com/dapr/go-sdk/client"
)

const stateStore = "statestore"

// state is the Dapr client TestTube keeps its attempt counts with. Set once in main.
var state dapr.Client

type Tube struct {
	TubeID    string `json:"tubeId"`
	FailFirst int    `json:"failFirst"`
}

type Bank struct {
	BankID   string `json:"bankId"`
	Tubes    []Tube `json:"tubes"`
	Supplier string `json:"supplier"`
}

// TubeTest carries the instance ID because the Go activity context doesn't expose it.
type TubeTest struct {
	InstanceID string `json:"instanceId"`
	Tube       Tube   `json:"tube"`
}

type TubeResult struct {
	TubeID   string `json:"tubeId"`
	Attempts int    `json:"attempts"`
}

type Order struct {
	Supplier string   `json:"supplier"`
	Tubes    []string `json:"tubes"`
}

type OrderResult struct {
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
}

type BankReport struct {
	BankID           string       `json:"bankId"`
	Tubes            []TubeResult `json:"tubes"`
	TotalAttempts    int          `json:"totalAttempts"`
	Worn             []string     `json:"worn"`
	WornCount        int          `json:"wornCount"`
	ReplacementOrder OrderResult  `json:"replacementOrder"`
}

// SupplierClosedError won't go away on a retry. The Go SDK has no non-retryable marker,
// so OrderReplacement is scheduled without a retry policy instead.
type SupplierClosedError struct{}

func (SupplierClosedError) Error() string { return "supplier closed" }

// TubeBankWorkflow fans out one TestTube per tube, then tries to order replacements.
func TubeBankWorkflow(ctx *workflow.WorkflowContext) (any, error) {
	var bank Bank
	if err := ctx.GetInput(&bank); err != nil {
		return nil, err
	}

	tests := make([]workflow.Task, len(bank.Tubes))
	for i, tube := range bank.Tubes {
		tests[i] = ctx.CallActivity(TestTube,
			workflow.WithActivityInput(TubeTest{ctx.ID(), tube}),
			workflow.WithActivityRetryPolicy(&workflow.RetryPolicy{
				MaxAttempts:          5,
				InitialRetryInterval: time.Second,
				BackoffCoefficient:   2,
				MaxRetryInterval:     10 * time.Second,
			}))
	}
	// A retry only moves forward while its task is being waited on, so wait on every unfinished
	// tube together. Awaiting them one by one would run the retries one tube at a time.
	for pending := slices.Clone(tests); len(pending) > 0; {
		i, err := ctx.Select(pending...)
		if err != nil {
			return nil, err
		}
		pending = slices.Delete(pending, i, i+1)
	}

	results := make([]TubeResult, len(tests))
	for i, test := range tests {
		if err := test.Await(&results[i]); err != nil {
			return nil, fmt.Errorf("tube %s: %w", bank.Tubes[i].TubeID, err)
		}
	}
	report := buildReport(bank.BankID, results)

	// No retry policy: a closed supplier stays closed. Record the failure and carry on.
	order := Order{bank.Supplier, report.Worn}
	if err := ctx.CallActivity(OrderReplacement, workflow.WithActivityInput(order)).Await(&report.ReplacementOrder); err != nil {
		reason := strings.TrimPrefix(err.Error(), "task failed with an error: ")
		report.ReplacementOrder = OrderResult{Status: "failed", Reason: reason}
	}
	return report, nil
}

// TestTube fails a tube's first FailFirst attempts. The runtime does the retrying.
func TestTube(ctx workflow.ActivityContext) (any, error) {
	var in TubeTest
	if err := ctx.GetInput(&in); err != nil {
		return nil, err
	}
	attempts, err := countAttempt(ctx.Context(), in.InstanceID+"-"+in.Tube.TubeID)
	if err != nil {
		return nil, err
	}
	if attempts <= in.Tube.FailFirst {
		return nil, fmt.Errorf("tube %s flickered on attempt %d", in.Tube.TubeID, attempts)
	}
	return TubeResult{in.Tube.TubeID, attempts}, nil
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

// OrderReplacement orders new tubes, unless the supplier is closed.
func OrderReplacement(ctx workflow.ActivityContext) (any, error) {
	var order Order
	if err := ctx.GetInput(&order); err != nil {
		return nil, err
	}
	if order.Supplier == "closed" {
		return nil, SupplierClosedError{}
	}
	return OrderResult{Status: "ordered"}, nil
}

func buildReport(bankID string, results []TubeResult) BankReport {
	report := BankReport{BankID: bankID, Tubes: results, Worn: []string{}}
	for _, r := range results {
		report.TotalAttempts += r.Attempts
		if r.Attempts > 1 {
			report.Worn = append(report.Worn, r.TubeID)
		}
	}
	report.WornCount = len(report.Worn)
	return report
}

func main() {
	r := workflow.NewRegistry()
	if err := r.AddWorkflow(TubeBankWorkflow); err != nil {
		log.Fatal(err)
	}
	for _, a := range []workflow.Activity{TestTube, OrderReplacement} {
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
	ctx := context.Background()
	if err := client.StartWorker(ctx, r); err != nil {
		log.Fatal(err)
	}

	input := Bank{BankID: "B-3", Supplier: "closed", Tubes: []Tube{
		{"T1", 2}, {"T2", 0}, {"T3", 1}, {"T4", 0}, {"T5", 2}, {"T6", 0},
	}}
	id, err := client.ScheduleWorkflow(ctx, "TubeBankWorkflow", workflow.WithInput(input))
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("started workflow instance %s", id)

	meta, err := client.WaitForWorkflowCompletion(ctx, id)
	if err != nil {
		log.Fatal(err)
	}
	var out BankReport
	if err := json.Unmarshal([]byte(meta.Output.GetValue()), &out); err != nil {
		log.Fatalf("workflow %s ended %s: %v", id, meta.String(), err)
	}
	pretty, _ := json.MarshalIndent(out, "", "  ")
	fmt.Printf("instance %s %s\n%s\n", id, meta.String(), pretty)
}
