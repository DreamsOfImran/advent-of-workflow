// Package contract holds the names and message shapes station and hangar share.
// It has no activity code: FuelSleigh exists only in hangar.
package contract

const (
	Hangar     = "hangar" // app ID that hosts FuelSleigh
	FuelSleigh = "FuelSleigh"
)

type FuelRequest struct {
	TotalSleighLoads int `json:"totalSleighLoads"`
}

type FuelResult struct {
	FuelKg   int    `json:"fuelKg"`
	FueledBy string `json:"fueledBy"`
}
