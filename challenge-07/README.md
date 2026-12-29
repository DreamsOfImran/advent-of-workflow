# Challenge 07: Sleigh Bay Rollback

Compensation (the saga pattern) in Go. `SleighBookingWorkflow` chains four reservations:
`ReserveStock` → `ReserveWrappingLine` → `ReserveSleighBay` → `AssignPilot`.

- Every activity has a retry policy: 3 attempts, 1s first interval, backoff coefficient 2, 10s maximum.
- A step only counts as failed once its retries are exhausted. The workflow then releases the steps
  that completed, last one first, and finishes with the status `compensated`.
- If a release fails for good, the remaining releases still run and the workflow ends as failed, so
  a reservation that is still held doesn't go unnoticed.

## Run

```sh
dapr run --app-id sleigh-booking -- go run .
go test ./...                      # which activities run, and in what order, for each failure
```

## Output

```json
{
  "bookingId": "BK-12",
  "status": "compensated",
  "failedStep": "AssignPilot",
  "reason": "pilot Rudolph is not available",
  "completedSteps": ["ReserveStock", "ReserveWrappingLine", "ReserveSleighBay"],
  "compensations": ["ReleaseSleighBay", "ReleaseWrappingLine", "ReleaseStock"],
  "compensationsRun": 3
}
```

![Event history: three reservations, three failed pilot attempts, three releases](event-history.png)

## Diagrid run (optional bonus)

```sh
diagrid dev run --project default --id sleigh-booking -- go run .
```

Instance `ac5b4a10-9fb2-4521-ae71-60bc71987d96` completed with the same output.

![Diagrid workflow graph](diagrid-graph.png)
