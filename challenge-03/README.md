# Challenge 03: The Nice List Terminal

External event raced against a durable timer, in Go. `NiceListWorkflow` scores the deeds with the
`ScoreConduct` activity. In the grey band (40–60) it waits for a `verdict` event
(`ctx.WaitForExternalEvent`) and a 30-second durable timer (`ctx.CreateTimer`), and takes whichever
`ctx.Select` returns first. If the timer wins, the default verdict is `nice`.

The app starts two instances with the same input. It raises `{"verdict":"naughty"}` on run A after
5 seconds through the workflow client, and raises nothing on run B.

## Run

```sh
dapr run --app-id nice-list -- go run .
go test ./...                      # score and band rules
```

## Output

Score 20 + 15 − 10 + 25 = 50, so both runs land in the grey band.

Run A (operator):

```json
{"childId":"C-104","score":50,"band":"grey","verdict":"naughty","decidedBy":"operator","giftBudget":0}
```

Run B (timeout):

```json
{"childId":"C-104","score":50,"band":"grey","verdict":"nice","decidedBy":"timeout","giftBudget":100}
```

Run A: `EventRaised verdict` ends the wait.

![Run A event history](event-history-run-a.png)

Run B: `TimerFired` after 30 s ends the wait.

![Run B event history](event-history-run-b.png)

## Diagrid run (optional bonus)

```sh
diagrid dev run --project default --id nice-list -- go run .
```

Run A `08e4c393-6534-4ca6-b098-fed5d454ef67` (operator, budget 0) and run B
`1ffd8b46-f2d0-4272-ac86-55a9661cd39b` (timeout, budget 100).

![Run A Diagrid graph](diagrid-graph-run-a.png)
![Run B Diagrid graph](diagrid-graph-run-b.png)
