# Challenge 06: Vacuum Tube Failure

Activity retry policies with fan-out / fan-in in Go. `TubeBankWorkflow` schedules one `TestTube` per
tube with a retry policy, waits for all of them together, then calls `OrderReplacement`.

- `TestTube` keeps its attempt count in the Dapr state store `statestore`, keyed by instance ID and
  tube ID. It fails on a tube's first `failFirst` attempts, and the runtime does the retrying.
- `OrderReplacement` has no retry policy. Its `supplier closed` failure is caught and recorded.
- The fan-in uses `ctx.Select` over every unfinished tube, because in the Go SDK a retry only moves
  forward while its task is being waited on. Awaiting tubes one by one would serialise the retries.

## Run

```sh
dapr run --app-id tube-bank --resources-path ./resources -- go run .
go test ./...                      # attempt counting and the report
```

## Output

```json
{
  "bankId": "B-3",
  "tubes": [
    { "tubeId": "T1", "attempts": 3 },
    { "tubeId": "T2", "attempts": 1 },
    { "tubeId": "T3", "attempts": 2 },
    { "tubeId": "T4", "attempts": 1 },
    { "tubeId": "T5", "attempts": 3 },
    { "tubeId": "T6", "attempts": 1 }
  ],
  "totalAttempts": 11,
  "worn": ["T1", "T3", "T5"],
  "wornCount": 3,
  "replacementOrder": { "status": "failed", "reason": "supplier closed" }
}
```

![Event history: six parallel tests, retries, and the caught order failure](event-history.png)

## Diagrid run (optional bonus)

The run file copies `resources/statestore.yaml` to the Diagrid project.

```sh
diagrid dev run --project default -f dapr.yaml
```

Instance `c42ecf1a-5d57-469f-94f8-60568847ae57` completed with the same output.

![Diagrid workflow graph](diagrid-graph.png)
