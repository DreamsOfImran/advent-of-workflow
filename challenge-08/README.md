# Challenge 08: Mission Control

An async HTTP API and workflow management in Go. `LaunchWorkflow` runs each stage as a
`StageWorkflow` child workflow with a durable timer in between, waits for the `go-no-go` event, then
runs `ignite` as one more child workflow.

`main.go` holds the workflows and `api.go` the API. Every endpoint calls the Go SDK workflow client.

| Call | Does |
|---|---|
| `POST /launches` | Starts a launch and answers `202` at once with `instanceId` and `statusUrl` |
| `GET /launches/{id}` | Status, input and output |
| `POST /launches/{id}/pause` | Suspend |
| `POST /launches/{id}/resume` | Resume |
| `POST /launches/{id}/go-no-go` | Raises the event: `{"decision":"go"}` or `{"decision":"no-go"}` |
| `POST /launches/{id}/terminate` | Terminate |
| `POST /launches/{id}/rerun` | Reruns a finished launch from `{"eventId":4}` as a new instance |
| `DELETE /launches/{id}` | Purge, child workflows included |

A bad request gets `400`, an unknown instance or event `404`, and purging a running launch `409`.
The API listens on localhost only, because it has no authentication.

## Run

```sh
dapr run --app-id mission-control -- go run .     # PORT changes the default port, 5100
go test ./...                                     # each endpoint makes the right management call

curl -d '{"missionId":"XMAS-26","stages":["fuel","align-gyros","warm-engines"],"holdSeconds":30}' localhost:5100/launches
```

In the history of that launch, event 0 is `fuel`, 2 `align-gyros`, 4 `warm-engines` and 6 `ignite`;
1 and 3 are the holds. Each can be a rerun point.

## Output

```json
{
  "missionId": "XMAS-26",
  "status": "launched",
  "stages": [
    { "stage": "fuel", "status": "complete" },
    { "stage": "align-gyros", "status": "complete" },
    { "stage": "warm-engines", "status": "complete" },
    { "stage": "ignite", "status": "complete" }
  ],
  "stagesCompleted": 4
}
```

Original run, `3618c31b-37a0-4ce2-8b78-c2b4293a259e`:

![Event history of the original run](event-history-original.png)

Rerun from event 4 (`warm-engines`), `315959be-80bf-441d-99d3-132e3c3b96dd`, with the same output.
The events before that point are copied from the original run:

![Event history of the rerun](event-history-rerun.png)

Both were then purged.

## Diagrid run (optional bonus)

```sh
diagrid dev run --project default --id mission-control -- go run .
```

Instance `3bea1216-3645-44e4-9964-1b05aa7b125f` was started, paused, resumed and sent `go` through
the same API, and completed with the same output.

![Diagrid workflow graph](diagrid-graph.png)
