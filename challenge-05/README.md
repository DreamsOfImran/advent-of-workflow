# Challenge 05: The District Relay

Child workflows in Go. The parent, `StationPlanWorkflow`, starts one `DistrictPlanWorkflow` per
district with `ctx.CallChildWorkflow`, waits for all of them, and sums what they return.

Each child chains three activities: `LoadRoster` → `AllocateCapacity` → `SealManifest`.

## Run

```sh
dapr run --app-id district-relay -- go run .
go test ./...                      # rounding and totals
```

## Output

```json
{
  "planId": "PLAN-24",
  "districts": [
    { "district": "north-ridge", "households": 120, "sleighLoads": 3, "manifestId": "MAN-north-ridge" },
    { "district": "glacier-bay", "households": 75, "sleighLoads": 2, "manifestId": "MAN-glacier-bay" },
    { "district": "aurora-flats", "households": 210, "sleighLoads": 5, "manifestId": "MAN-aurora-flats" }
  ],
  "totalHouseholds": 405,
  "totalSleighLoads": 10
}
```

![Parent event history: three child workflows started and completed](event-history.png)

## Diagrid run (optional bonus)

```sh
diagrid dev run --project default --id district-relay -- go run .
```

Instance `e9fe716f-3e56-4120-8d2a-51eb982b3f50` completed with the same output.

![Diagrid workflow graph](diagrid-graph.png)
