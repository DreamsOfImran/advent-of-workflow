# Challenge 12: Christmas Eve Launch

The capstone in Go: one launch workflow across two apps, driven through Dapr's workflow management
API. The apps only host code. Nothing in them starts a launch or raises its event.

- [`station`](station/main.go) hosts `LaunchWorkflow`, `DistrictWorkflow` and the two planning
  activities.
- [`hangar`](hangar/main.go) registers `FuelSleigh`, and hosts no workflow.
- [`contract`](contract/contract.go) holds the activity name and message types both apps use.

Patterns in the launch:

| Pattern | Where |
|---|---|
| Fan-out / fan-in | `LaunchWorkflow` schedules every district first, then waits for them together |
| Child workflows | Each district is a `DistrictWorkflow` |
| Task chaining | `DistrictWorkflow` passes the loads from `PlanSleighLoads` to `PrintManifest` |
| External event with a durable timer | `go-no-go` races a 10-minute timer; `no-go` or no answer ends `scrubbed` |
| Retry policy | On `FuelSleigh`: 3 attempts, 1 s first interval, doubling, 10 s cap |

**Cross-app activity:** `LaunchWorkflow` schedules `FuelSleigh` with
`workflow.WithActivityAppID("hangar")`. `fueledBy` is the app ID `hangar` reads from its own sidecar.

## Run

```sh
dapr run -f dapr.yaml              # both apps, until Ctrl+C
go test ./...                      # rounding up the sleigh loads
```

In a second terminal, drive the launch with `curl` against `station`'s sidecar:

```sh
api=localhost:3500/v1.0/workflows/dapr

id=$(curl -s -H 'Content-Type: application/json' -d @launch.json $api/LaunchWorkflow/start | jq -r .instanceID)
curl -s $api/$id                   # status: RUNNING, holding for go-no-go
curl -X POST $api/$id/pause        # then status: SUSPENDED
curl -X POST $api/$id/resume       # then status: RUNNING
curl -H 'Content-Type: application/json' -d '{"decision":"go"}' $api/$id/raiseEvent/go-no-go
curl -s $api/$id                   # status: COMPLETED, with the output
curl -X POST $api/$id/purge        # then status: 404
```

## Output

Loads: 3 + 2 + 5 = 10. Fuel: 10 × 90 = 900 kg.

```json
{
  "launchId": "XMAS-EVE-26",
  "status": "launched",
  "districts": [
    { "district": "north-ridge", "sleighLoads": 3, "manifestId": "MAN-north-ridge" },
    { "district": "glacier-bay", "sleighLoads": 2, "manifestId": "MAN-glacier-bay" },
    { "district": "aurora-flats", "sleighLoads": 5, "manifestId": "MAN-aurora-flats" }
  ],
  "totalSleighLoads": 10,
  "fuel": { "fuelKg": 900, "fueledBy": "hangar" }
}
```

Instance `1c60f9ee-f6f4-4cd6-84e9-f7edb403ef13`, purged after this screenshot:

![Event history: three districts, FuelSleigh, the hold, pause, resume and go](event-history.png)

Both apps running:

![Dev Dashboard with hangar and station healthy](both-apps.png)

## Diagrid run (optional bonus)

```sh
diagrid dev run --project default -f dapr.yaml

w="--id station --project default --instance-id <id>"
diagrid workflow start LaunchWorkflow $w --data "$(cat launch.json)"
diagrid workflow pause $w
diagrid workflow resume $w
diagrid workflow raise-event $w --event-name go-no-go --data '{"decision":"go"}'
```

Instance `da010369-82fb-41e7-88cc-809c1a1d7506` completed with the same output.

![Diagrid workflow graph](diagrid-graph.png)
