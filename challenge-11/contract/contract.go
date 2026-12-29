// Package contract holds the names and message shapes station and southern-workshop share.
// It has no activity code: the activities exist only in southern-workshop.
package contract

const (
	SouthernWorkshop = "southern-workshop" // app ID that hosts the activities
	Paint            = "Paint"
	QualityCheck     = "QualityCheck"
)

// PaintRequest carries the instance ID because the Go activity context doesn't expose it.
type PaintRequest struct {
	InstanceID string `json:"instanceId"`
	Toy        string `json:"toy"`
	Colour     string `json:"colour"`
}

type PaintedToy struct {
	Toy       string `json:"toy"`
	Colour    string `json:"colour"`
	PaintedBy string `json:"paintedBy"`
	Attempts  int    `json:"attempts"`
}

type CheckRequest struct {
	Colour string       `json:"colour"`
	Toys   []PaintedToy `json:"toys"`
}

type CheckResult struct {
	Passed    bool   `json:"passed"`
	CheckedBy string `json:"checkedBy"`
}
