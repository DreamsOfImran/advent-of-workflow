// Challenge 03: score a child's conduct and, in the grey band, race a human
// verdict (external event) against a durable timer.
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

const verdictTimeout = 30 * time.Second

type Deed struct {
	Deed   string `json:"deed"`
	Points int    `json:"points"`
}

type Conduct struct {
	ChildID string `json:"childId"`
	Child   string `json:"child"`
	Deeds   []Deed `json:"deeds"`
}

type VerdictEvent struct {
	Verdict string `json:"verdict"`
}

type Result struct {
	ChildID    string `json:"childId"`
	Score      int    `json:"score"`
	Band       string `json:"band"`
	Verdict    string `json:"verdict"`
	DecidedBy  string `json:"decidedBy"`
	GiftBudget int    `json:"giftBudget"`
}

func NiceListWorkflow(ctx *workflow.WorkflowContext) (any, error) {
	var in Conduct
	if err := ctx.GetInput(&in); err != nil {
		return nil, err
	}

	var score int
	if err := ctx.CallActivity(ScoreConduct, workflow.WithActivityInput(in.Deeds)).Await(&score); err != nil {
		return nil, err
	}

	res := Result{ChildID: in.ChildID, Score: score, Band: band(score)}
	switch res.Band {
	case "naughty", "nice":
		res.Verdict, res.DecidedBy = res.Band, "score"
	default:
		// Grey band: whichever finishes first wins, the operator's event or the timer.
		verdict := ctx.WaitForExternalEvent("verdict", -1)
		timer := ctx.CreateTimer(verdictTimeout)
		winner, err := ctx.Select(verdict, timer)
		if err != nil {
			return nil, err
		}
		if winner == 0 {
			var ev VerdictEvent
			if err := verdict.Await(&ev); err != nil {
				return nil, err
			}
			if ev.Verdict != "nice" && ev.Verdict != "naughty" {
				return nil, fmt.Errorf("invalid verdict %q", ev.Verdict)
			}
			res.Verdict, res.DecidedBy = ev.Verdict, "operator"
		} else {
			res.Verdict, res.DecidedBy = "nice", "timeout"
		}
	}
	if res.Verdict == "nice" {
		res.GiftBudget = 100
	}
	return res, nil
}

// ScoreConduct returns the sum of the deed points.
func ScoreConduct(ctx workflow.ActivityContext) (any, error) {
	var deeds []Deed
	if err := ctx.GetInput(&deeds); err != nil {
		return nil, err
	}
	return scoreConduct(deeds), nil
}

func scoreConduct(deeds []Deed) int {
	total := 0
	for _, d := range deeds {
		total += d.Points
	}
	return total
}

func band(score int) string {
	switch {
	case score < 40:
		return "naughty"
	case score <= 60:
		return "grey"
	default:
		return "nice"
	}
}

func main() {
	r := workflow.NewRegistry()
	if err := r.AddWorkflow(NiceListWorkflow); err != nil {
		log.Fatal(err)
	}
	if err := r.AddActivity(ScoreConduct); err != nil {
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

	input := Conduct{ChildID: "C-104", Child: "Bo", Deeds: []Deed{
		{"shared sledge", 20}, {"fed reindeer", 15}, {"snowball at elf", -10}, {"tidied workshop", 25},
	}}

	// Run A: the operator answers. Run B: nobody answers and the timer decides.
	runA, err := client.ScheduleWorkflow(ctx, "NiceListWorkflow", workflow.WithInput(input))
	if err != nil {
		log.Fatal(err)
	}
	runB, err := client.ScheduleWorkflow(ctx, "NiceListWorkflow", workflow.WithInput(input))
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("run A %s, run B %s", runA, runB)

	time.Sleep(5 * time.Second) // let run A reach the wait, well inside the timeout
	if err := client.RaiseEvent(ctx, runA, "verdict", workflow.WithEventPayload(VerdictEvent{Verdict: "naughty"})); err != nil {
		log.Fatal(err)
	}
	log.Printf("raised verdict naughty on run A")

	for _, run := range []struct{ name, id string }{{"A", runA}, {"B", runB}} {
		meta, err := client.WaitForWorkflowCompletion(ctx, run.id)
		if err != nil {
			log.Fatal(err)
		}
		var out Result
		if err := json.Unmarshal([]byte(meta.Output.GetValue()), &out); err != nil {
			log.Fatalf("run %s (%s) ended %s: %v", run.name, run.id, meta.String(), err)
		}
		pretty, _ := json.MarshalIndent(out, "", "  ")
		fmt.Printf("run %s instance %s %s\n%s\n", run.name, run.id, meta.String(), pretty)
	}
}
