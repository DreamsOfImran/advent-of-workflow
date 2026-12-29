# Challenge 10: Power Rationing on Deck Four

Workflow concurrency limits with child workflows, fan-out / fan-in and retries in Go.
`BatchWorkflow` starts one `CrateWorkflow` child per crate, all at once, and each child fans out one
`Assemble` per toy. The runtime runs at most three `Assemble` activities at a time.

- The limit is in the Dapr Configuration [`config.yaml`](config.yaml), under
  `spec.workflow.activityConcurrencyLimits`. Nothing in `main.go` limits the fan-out.
- `Assemble` has a retry policy (3 attempts, 1 s first interval, doubling, 10 s cap) and keeps its
  attempt count in the Dapr state store `statestore`, keyed by the child's instance ID and the toy.
  `ROBOT` fails its first attempt in each crate.
- The child waits with `ctx.Select` over every unfinished toy, because in the Go SDK a retry only
  moves forward while its task is being waited on.

## Run

```sh
dapr run --app-id deck-four --config ./config.yaml --resources-path ./resources -- go run .
go test ./...                      # the ROBOT failure and the batch totals
```

## Output

```json
{
  "batchId": "BATCH-19",
  "crates": [
    { "crateId": "C1", "itemCount": 4, "weightGrams": 4050 },
    { "crateId": "C2", "itemCount": 4, "weightGrams": 2350 },
    { "crateId": "C3", "itemCount": 4, "weightGrams": 4200 }
  ],
  "totalItems": 12,
  "totalWeightGrams": 10600
}
```

The batch, with its three crate child workflows:

![Event history: three child workflows created together](event-history.png)

Crate C1, with four `Assemble` activities and the `ROBOT` retry:

![Event history: four parallel assemblies and one retry](event-history-crate.png)

To check the limit, a throwaway copy of the app (not in this repo) held each `Assemble` for a second
and counted how many overlapped. The peak was 3 with `config.yaml` loaded and 12 without it.

## Diagrid run (optional bonus)

`diagrid dev run` does not read `configFilePath` from the run file, so the Configuration is applied
and attached to the app first.

```sh
diagrid apply --project default -f config.yaml
diagrid app create deck-four --project default --app-config deck-four --wait
diagrid dev run --project default -f dapr.yaml
```

Instance `bfc82014-4ca8-4305-aa33-370612934bc0` completed with the same output. The same check
peaked at 3 there too.

![Diagrid workflow graph](diagrid-graph.png)
