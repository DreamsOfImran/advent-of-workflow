// Challenge 01: one letter through three chained activities.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"unicode"

	"github.com/dapr/durabletask-go/workflow"
	dapr "github.com/dapr/go-sdk/client"
)

type Letter struct {
	LetterID string `json:"letterId"`
	Child    string `json:"child"`
	Text     string `json:"text"`
}

type Scored struct {
	Wishes    []string `json:"wishes"`
	NiceScore int      `json:"niceScore"`
}

type GiftInput struct {
	LetterID string `json:"letterId"`
	Scored
}

type GiftAssignment struct {
	Child     string   `json:"child"`
	Wishes    []string `json:"wishes"`
	NiceScore int      `json:"niceScore"`
	GiftCode  string   `json:"giftCode"`
}

// Catalogue order matters: wishes come back in this order, not letter order.
var catalogue = []struct{ keyword, code string }{
	{"bicycle", "BIK"}, {"chemistry set", "CHM"}, {"kite", "KIT"}, {"puppy", "PUP"},
}

var niceList = map[string]int{"Ada": 92, "Bo": 50, "Cy": 31}

func LetterWorkflow(ctx *workflow.WorkflowContext) (any, error) {
	var letter Letter
	if err := ctx.GetInput(&letter); err != nil {
		return nil, err
	}

	var wishes []string
	if err := ctx.CallActivity(ExtractWishes, workflow.WithActivityInput(letter.Text)).Await(&wishes); err != nil {
		return nil, err
	}

	var scored Scored
	if err := ctx.CallActivity(CheckNiceList, workflow.WithActivityInput(map[string]any{
		"child": letter.Child, "wishes": wishes,
	})).Await(&scored); err != nil {
		return nil, err
	}

	var gift string
	if err := ctx.CallActivity(AssignGift, workflow.WithActivityInput(GiftInput{
		LetterID: letter.LetterID, Scored: scored,
	})).Await(&gift); err != nil {
		return nil, err
	}

	return GiftAssignment{Child: letter.Child, Wishes: scored.Wishes, NiceScore: scored.NiceScore, GiftCode: gift}, nil
}

func ExtractWishes(ctx workflow.ActivityContext) (any, error) {
	var text string
	if err := ctx.GetInput(&text); err != nil {
		return nil, err
	}
	return extractWishes(text), nil
}

func CheckNiceList(ctx workflow.ActivityContext) (any, error) {
	var in struct {
		Child  string   `json:"child"`
		Wishes []string `json:"wishes"`
	}
	if err := ctx.GetInput(&in); err != nil {
		return nil, err
	}
	score, ok := niceList[in.Child]
	if !ok {
		return nil, fmt.Errorf("child %q is not on the nice list", in.Child)
	}
	return Scored{Wishes: in.Wishes, NiceScore: score}, nil
}

func AssignGift(ctx workflow.ActivityContext) (any, error) {
	var in GiftInput
	if err := ctx.GetInput(&in); err != nil {
		return nil, err
	}
	return assignGift(in)
}

func extractWishes(text string) []string {
	lower := strings.ToLower(text)
	wishes := []string{}
	for _, item := range catalogue {
		if strings.Contains(lower, item.keyword) {
			wishes = append(wishes, item.code)
		}
	}
	return wishes
}

func assignGift(in GiftInput) (string, error) {
	digits := strings.Map(func(r rune) rune {
		if unicode.IsDigit(r) {
			return r
		}
		return -1
	}, in.LetterID)
	if in.NiceScore < 70 {
		return "COAL-" + digits, nil
	}
	if len(in.Wishes) == 0 {
		return "", fmt.Errorf("letter %s has no catalogue wishes", in.LetterID)
	}
	return fmt.Sprintf("GIFT-%s-%s", in.Wishes[0], digits), nil
}

func main() {
	r := workflow.NewRegistry()
	if err := r.AddWorkflow(LetterWorkflow); err != nil {
		log.Fatal(err)
	}
	for _, a := range []workflow.Activity{ExtractWishes, CheckNiceList, AssignGift} {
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

	letter := Letter{
		LetterID: "L-0042",
		Child:    "Ada",
		Text:     "Dear Santa, I would like a Bicycle, a Chemistry Set and a puppy. Love, Ada",
	}
	id, err := client.ScheduleWorkflow(ctx, "LetterWorkflow", workflow.WithInput(letter))
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("started workflow instance %s", id)

	meta, err := client.WaitForWorkflowCompletion(ctx, id)
	if err != nil {
		log.Fatal(err)
	}
	var out GiftAssignment
	if err := json.Unmarshal([]byte(meta.Output.GetValue()), &out); err != nil {
		log.Fatalf("workflow %s ended %s: %v", id, meta.String(), err)
	}
	pretty, _ := json.MarshalIndent(out, "", "  ")
	fmt.Printf("instance %s %s\n%s\n", id, meta.String(), pretty)
}
