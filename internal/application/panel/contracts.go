// Package panel defines the control plane's downstream business interfaces.
package panel

import (
	"context"

	r "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
)

type ResourceInput struct {
	Kind                string   `json:"kind"`
	Name                string   `json:"name"`
	Description         string   `json:"description"`
	CodePath            string   `json:"code_path,omitempty"`
	WorkflowRef         string   `json:"workflow_ref,omitempty"`
	PluginHost          string   `json:"plugin_host,omitempty"`
	PluginScope         string   `json:"plugin_scope,omitempty"`
	PluginPackageRef    string   `json:"plugin_package_ref,omitempty"`
	PluginDigest        string   `json:"plugin_digest,omitempty"`
	PluginCompatibility string   `json:"plugin_compatibility,omitempty"`
	RelatedCodeIDs      []string `json:"related_code_ids,omitempty"`
	// Candidate deployment configuration references, not active delivery bindings.
	TestDeploymentRef       string `json:"test_deployment_ref,omitempty"`
	ProductionDeploymentRef string `json:"production_deployment_ref,omitempty"`
}
type Resource struct {
	ID string `json:"id"`
	ResourceInput
}
type BindingInput struct {
	ResourceID  string `json:"resource_id"`
	Environment string `json:"environment_ref"`
	Lane        string `json:"lane_key"`
}
type Binding struct {
	ID string `json:"id"`
	BindingInput
	DeploymentRef    string `json:"deployment_ref,omitempty"`
	ActiveApprovalID string `json:"active_approval_id,omitempty"`
	Generation       uint64 `json:"generation"`
}
type PlanInput struct {
	Revision string `json:"revision_ref"`
	Endpoint string `json:"endpoint,omitempty"`
	// Optional for legacy demo clients; a confirmed preview must send its generation.
	PreviewGeneration *uint64 `json:"expected_generation,omitempty"`
}
type Plan struct {
	BindingID          string `json:"binding_id"`
	ResourceID         string `json:"resource_id"`
	Environment        string `json:"environment_ref"`
	Lane               string `json:"lane_key"`
	DeploymentRef      string `json:"deployment_ref,omitempty"`
	ExpectedGeneration uint64 `json:"expected_generation"`
	PlanInput
}
type Approval struct {
	ID        string `json:"id"`
	Plan      Plan   `json:"plan"`
	State     string `json:"state"`
	Requester string `json:"requester"`
	Reason    string `json:"reason,omitempty"`
}
type Decision struct {
	Action string `json:"action"`
	Reason string `json:"reason,omitempty"`
}
type Receipt struct {
	Target string `json:"target"`
	State  string `json:"state"`
}
type Operation struct {
	ID         string    `json:"id"`
	ApprovalID string    `json:"approval_id"`
	Plan       Plan      `json:"plan"`
	State      string    `json:"state"`
	Receipts   []Receipt `json:"receipts"`
}

type Catalog interface {
	ListResources(context.Context, r.Actor) ([]Resource, error)
	Register(context.Context, r.Actor, string, ResourceInput) (Resource, error)
}
type Approvals interface {
	ListApprovals(context.Context, r.Actor) ([]Approval, error)
	Decide(context.Context, r.Actor, string, string, Decision) (Approval, error)
	Withdraw(context.Context, r.Actor, string, string) (Approval, error)
}
type Delivery interface {
	ListBindings(context.Context, r.Actor) ([]Binding, error)
	Bind(context.Context, r.Actor, string, BindingInput) (Binding, error)
	Preview(context.Context, r.Actor, string, PlanInput) (Plan, error)
	Submit(context.Context, r.Actor, string, string, PlanInput) (Approval, error)
	Start(context.Context, r.Actor, string, string, string) (Operation, error)
	ListOperations(context.Context, r.Actor) ([]Operation, error)
	GetOperation(context.Context, r.Actor, string) (Operation, error)
	Reconcile(context.Context, r.Actor, string, string) (Operation, error)
}
