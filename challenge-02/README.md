# Challenge 02: Assembly Bay Seven

Fan-out / fan-in in Go: `CrateWorkflow` schedules one `Manufacture` activity per toy,
collects all six tasks, then awaits them together and builds the manifest from their results.

## Run

```sh
dapr run --app-id assembly-bay -- go run .
go test ./...                      # manifest rules
```

## Output

```json
{
  "crateId": "CR-7",
  "toyCount": 6,
  "builtCount": 5,
  "defective": ["YOYO"],
  "totalWeightGrams": 5000
}
```

![Event history: six Manufacture tasks scheduled before any completes](event-history.png)

## Diagrid run (optional bonus)

```sh
diagrid dev run --project default --id assembly-bay -- go run .
```

Instance `6b2b6fbe-ff72-4076-97c8-6df5598a7c3d` completed with the same output.

![Diagrid workflow graph](diagrid-graph.png)
