package demo

import (
	"context"
	"testing"

	p "github.com/dashu-ai-lab/dashu-control-panel/internal/application/panel"
	r "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
)

func TestPublishReconciliationRequiresMatchingEvidenceAndGeneration(t *testing.T) {
	for _, tc := range []struct {
		name, evidence, want, wantReceipt string
		generation                        uint64
	}{
		{"unknown", "", "RECONCILING", "UNKNOWN", 3},
		{"not-applied", "NOT_APPLIED", "FAILED", "NOT_APPLIED", 3},
		{"verified-stale", "VERIFIED", "RECONCILING", "VERIFIED", 4},
		{"verified-current", "VERIFIED", "SUCCEEDED", "VERIFIED", 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := NewPanel(false)
			a := r.Actor{ID: "publisher", Role: "publisher", Scope: r.Scope{Tenant: "org", Team: "team", Environment: "test"}}
			f := m.unit(a)
			f.bindings["binding"] = p.Binding{ID: "binding", ActiveApprovalID: "current", Generation: tc.generation}
			op := p.Operation{ID: "operation", ApprovalID: "candidate", Plan: p.Plan{BindingID: "binding", ExpectedGeneration: 3}, State: "RECONCILING"}
			f.operations[op.ID] = op
			if tc.evidence == "" {
				// A receipt for a different plan must not activate this operation.
				f.target[op.ID] = targetEvidence{plan: p.Plan{BindingID: "other"}, state: "VERIFIED"}
			} else {
				f.target[op.ID] = targetEvidence{plan: op.Plan, state: tc.evidence}
			}
			before := f.target[op.ID]
			result, err := m.Reconcile(context.Background(), a, op.ID, "reconcile")
			if err != nil || result.ID != op.ID || result.State != tc.want || len(result.Receipts) != 1 || result.Receipts[0].State != tc.wantReceipt {
				t.Fatalf("unexpected reconciliation: %+v, %v", result, err)
			}
			if f.target[op.ID] != before || len(f.target) != 1 {
				t.Fatal("reconciliation mutated target evidence")
			}
			b := f.bindings["binding"]
			wantActive, wantGeneration := "current", tc.generation
			if tc.want == "SUCCEEDED" {
				wantActive, wantGeneration = op.ApprovalID, tc.generation+1
			}
			if b.ActiveApprovalID != wantActive || b.Generation != wantGeneration {
				t.Fatalf("unexpected binding: %+v", b)
			}
		})
	}
}
