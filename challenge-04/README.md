# Challenge 04: Reindeer Telemetry Array

Monitor pattern with continue-as-new, in Go. Each generation of `ReindeerMonitorWorkflow` runs one
cycle: call `ReadTelemetry`, check the thresholds, then stop or wait 3 seconds on a durable timer
(`ctx.CreateTimer`) and call `ctx.ContinueAsNew` with the next cycle number and the alerts so far.

It stops when the reindeer is flight-ready, or when the cycle budget runs out.

## Run

```sh
dapr run --app-id reindeer-telemetry -- go run .
go test ./...                      # thresholds and stop rules
```

## Output

```json
{
  "reindeer": "Comet",
  "status": "flight-ready",
  "cyclesRun": 4,
  "alertCount": 2,
  "alerts": [
    { "cycle": 2, "metric": "heartRate", "value": 91 },
    { "cycle": 3, "metric": "harnessTension", "value": 455 }
  ]
}
```

The final generation: its input carries cycle 4 and both earlier alerts, and its history holds only
its own cycle.

![Event history of the final generation](event-history.png)

## Diagrid run (optional bonus)

```sh
diagrid dev run --project default --id reindeer-telemetry -- go run .
```

Instance `f3ce5cc9-955a-4424-9a06-25b414c985d3` completed with the same output.

![Diagrid workflow graph](diagrid-graph.png)
