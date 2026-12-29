# Challenge 09: Firmware Upgrade, Engines Running

Workflow versioning in Go. Version 2 of the route planner ships while a version 1 instance is still
waiting for its `dispatch` event, and that instance finishes on version 1's steps.

- `v1.go`: `RoutePlannerV1` waits for `dispatch`, then calls `PlanRegion` for each region.
- `v2.go`: `RoutePlannerV2` waits for `dispatch`, plans each region in a `RegionPlanner` child
  workflow, then calls `CheckAirspace` with a retry policy. `CheckAirspace` keeps its attempt count
  in the Dapr state store `statestore`, keyed by the workflow instance ID.
- `main.go` registers both versions and starts new routes on the exact name `RoutePlannerV2`.

The two versions were shipped as two commits, `1f0bcb0` and `80b10ee`. The second one doesn't touch
`v1.go`.

## Run

Each start of the app starts one route on the newest version and logs its instance ID.

```sh
git checkout 1f0bcb0                                   # version 1
dapr run --app-id route-planner -- go run .            # note the v1 instance ID, then Ctrl+C
git checkout main                                      # version 2
dapr run --app-id route-planner -- go run .            # note the v2 instance ID, leave it running

dapr workflow raise-event <v1-id>/dispatch --app-id route-planner
dapr workflow raise-event <v2-id>/dispatch --app-id route-planner

go test ./...                                          # the legs table and the attempt count
```

## Output

Version 1, `5a2062bd-cc37-4f69-b651-3938e4d7c8cc`, in flight when version 2 shipped:

```json
{
  "routeId": "R-9",
  "version": "v1",
  "regions": [{ "region": "north", "legs": 4 }, { "region": "east", "legs": 3 }],
  "totalLegs": 7
}
```

![Event history of the version 1 instance](event-history-v1.png)

Version 2, `aa8f0f93-bb12-429e-beb1-fa973edf2610`:

```json
{
  "routeId": "R-9",
  "version": "v2",
  "regions": [{ "region": "north", "legs": 4 }, { "region": "east", "legs": 3 }],
  "airspace": "clear",
  "totalLegs": 7
}
```

![Event history of the version 2 instance](event-history-v2.png)

## Diagrid run (optional bonus)

The same upgrade, in the same order. The run file copies `resources/statestore.yaml` to the project.

```sh
diagrid dev run --project default -f dapr.yaml
diagrid workflow raise-event --project default --id route-planner -i <id> -e dispatch
```

The version 1 instance `ae20d326-7f61-4a50-b2a1-94029c0035cb` finished on version 1's steps, and the
version 2 instance `24ab121d-da27-4588-b26b-f06febdfc871` completed with the output above.

![Diagrid workflow graph of the version 2 instance](diagrid-graph.png)
