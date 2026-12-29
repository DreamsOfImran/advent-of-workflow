# Challenge 11: The Second Workshop

Cross-app activity calls with fan-out / fan-in, retries, and an external event raced against a
durable timer, in Go. Two apps, each its own process and app ID:

- [`station`](station/main.go) hosts `ShipmentWorkflow` and registers no activities.
- [`southern-workshop`](southern-workshop/main.go) registers `Paint` and `QualityCheck`, and hosts no
  workflow.
- [`contract`](contract/contract.go) holds the activity names and message types both apps use.

How it works:

- The workflow schedules both activities with `workflow.WithActivityAppID("southern-workshop")`.
- `Paint` has a retry policy (3 attempts, 1 s first interval, doubling, 10 s cap). Its attempt count
  is in `southern-workshop`'s Dapr state store, keyed by instance ID and toy. `KITE` fails once.
- The fan-in uses `ctx.Select` over every unfinished toy, because in the Go SDK a retry only moves
  forward while its task is being waited on.
- `shipment-confirmed` races a 30-second durable timer. If the timer wins, the carrier is
  `unconfirmed`.
- `paintedBy` and `checkedBy` are the app ID `southern-workshop` reads from its own sidecar.

## Run

```sh
dapr run -f dapr.yaml              # both apps, until Ctrl+C
go test ./...                      # attempt counting and the colour check
```

`station` starts one instance and raises `shipment-confirmed` after 5 seconds. To see the timer win,
run it with `SKIP_CONFIRMATION=1`.

## Output

Attempts: TRAIN 1 + DOLL 1 + KITE 2 = 4.

```json
{
  "shipmentId": "SH-21",
  "toys": [
    { "toy": "TRAIN", "colour": "red", "paintedBy": "southern-workshop", "attempts": 1 },
    { "toy": "DOLL", "colour": "red", "paintedBy": "southern-workshop", "attempts": 1 },
    { "toy": "KITE", "colour": "red", "paintedBy": "southern-workshop", "attempts": 2 }
  ],
  "paintAttempts": 4,
  "carrier": "polar-express",
  "qualityCheck": { "passed": true, "checkedBy": "southern-workshop" }
}
```

![Event history: three Paint calls, one retry, the confirmation and QualityCheck](event-history.png)

Both apps running:

![Dev Dashboard with southern-workshop and station healthy](both-apps.png)

## Diagrid run (optional bonus)

```sh
diagrid dev run --project default -f dapr.yaml
```

Instance `4874c5a7-06be-44bf-b992-6eed275e791f` completed with the same output. The graph labels
`KITE` "2 retries": it was painted in two attempts, one failure and one retry.

![Diagrid workflow graph](diagrid-graph.png)
