package release

import "time"

type Status string

const (
	Queued      Status = "QUEUED"
	Applying    Status = "APPLYING"
	Reconciling Status = "RECONCILING"
	Succeeded   Status = "SUCCEEDED"
	Failed      Status = "FAILED"
)

type ReceiptStatus string

const (
	Pending    ReceiptStatus = "PENDING"
	Verified   ReceiptStatus = "VERIFIED"
	NotApplied ReceiptStatus = "NOT_APPLIED"
	Unknown    ReceiptStatus = "UNKNOWN"
)

type Receipt struct {
	Target   string        `json:"target"`
	Status   ReceiptStatus `json:"status"`
	Evidence string        `json:"evidence"`
}
type Operation struct {
	ID         string    `json:"operation_id"`
	ResourceID string    `json:"resource_id"`
	VersionID  string    `json:"version_id"`
	ApprovalID string    `json:"approval_id"`
	ActorID    string    `json:"actor_id"`
	Status     Status    `json:"status"`
	Reason     string    `json:"reason"`
	Epoch      int64     `json:"-"`
	LeaseUntil time.Time `json:"-"`
	Receipts   []Receipt `json:"receipts"`
}

func Plan(discovery string) []Receipt {
	r := []Receipt{{Target: "himarket", Status: Pending}}
	if discovery == "nacos" {
		r = append(r, Receipt{Target: "nacos", Status: Pending})
	}
	return append(r, Receipt{Target: "higress", Status: Pending})
}
func (o Operation) AllVerified() bool {
	if len(o.Receipts) == 0 {
		return false
	}
	for _, r := range o.Receipts {
		if r.Status != Verified || r.Evidence == "" {
			return false
		}
	}
	return true
}
