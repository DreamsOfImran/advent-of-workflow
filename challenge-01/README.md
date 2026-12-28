# Challenge 01: The Pneumatic Letter Tube

Task chaining in Go: `LetterWorkflow` schedules three activities in sequence,
`ExtractWishes` → `CheckNiceList` → `AssignGift`, each working from the previous one's output.

## Run

```sh
dapr init                          # once
dapr run --app-id letter-tube -- go run .
go test ./...                      # rule checks
```

## Output

```json
{
  "child": "Ada",
  "wishes": ["BIK", "CHM", "PUP"],
  "niceScore": 92,
  "giftCode": "GIFT-BIK-0042"
}
```

![Event history](event-history.png)

## Diagrid run (optional bonus)

```sh
diagrid dev run --project default --id letter-tube -- go run .
```

Instance `d2e13224-e188-4fa2-bc8a-675ad3e8cd10` completed with the same output.

![Diagrid workflow graph](diagrid-graph.png)
