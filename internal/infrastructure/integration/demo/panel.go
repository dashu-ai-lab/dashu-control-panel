package demo

import (
	"context"
	"net/url"
	"reflect"
	"sort"
	"strings"
	"sync"

	p "github.com/dashu-ai-lab/dashu-control-panel/internal/application/panel"
	r "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
)

// Panel simulates downstream service APIs in process. Nothing is persisted or sent over the network.
type Panel struct {
	mu        sync.Mutex
	scopes    map[r.Scope]*fixture
	failFirst bool
}
type fixture struct {
	resources  map[string]p.Resource
	bindings   map[string]p.Binding
	approvals  map[string]p.Approval
	operations map[string]p.Operation
	commands   map[commandKey]record
	target     mockPublishTarget
}

// mockPublishTarget models the target's own evidence, separate from operation status.
// It never performs network or infrastructure operations.
type mockPublishTarget map[string]targetEvidence

type targetEvidence struct {
	plan  p.Plan
	state string
}

func (target mockPublishTarget) apply(op p.Operation) {
	target[op.ID] = targetEvidence{plan: op.Plan, state: "VERIFIED"}
}

func (target mockPublishTarget) readBack(op p.Operation) string {
	if evidence, ok := target[op.ID]; ok && evidence.plan == op.Plan {
		if evidence.state == "VERIFIED" || evidence.state == "NOT_APPLIED" {
			return evidence.state
		}
	}
	return "UNKNOWN"
}

type commandKey struct{ actor, route, key string }
type record struct {
	input  any
	output any
}

func NewPanel(failFirst bool) *Panel {
	return &Panel{scopes: map[r.Scope]*fixture{}, failFirst: failFirst}
}
func (m *Panel) unit(a r.Actor) *fixture {
	f := m.scopes[a.Scope]
	if f == nil {
		f = &fixture{resources: map[string]p.Resource{}, bindings: map[string]p.Binding{}, approvals: map[string]p.Approval{}, operations: map[string]p.Operation{}, commands: map[commandKey]record{}, target: mockPublishTarget{}}
		m.scopes[a.Scope] = f
	}
	return f
}
func replay[I any, O any](f *fixture, a r.Actor, route, key string, in I, fn func() (O, error)) (out O, err error) {
	if strings.TrimSpace(key) == "" || len(key) > 128 {
		return out, r.ErrInvalid
	}
	k := commandKey{a.ID, route, key}
	if existing, ok := f.commands[k]; ok {
		if !reflect.DeepEqual(existing.input, in) {
			return out, r.ErrIdempotency
		}
		return existing.output.(O), nil
	}
	out, err = fn()
	if err == nil {
		f.commands[k] = record{in, out}
	}
	return
}
func sorted[T any](items map[string]T) []T {
	keys := make([]string, 0, len(items))
	for id := range items {
		keys = append(keys, id)
	}
	sort.Strings(keys)
	out := make([]T, 0, len(keys))
	for _, id := range keys {
		out = append(out, items[id])
	}
	return out
}
func readAllowed(a r.Actor) error {
	switch a.Role {
	case "owner", "reviewer", "publisher":
		return a.Require(a.Role)
	default:
		return r.ErrForbidden
	}
}
func text(s string, n int) bool { return strings.TrimSpace(s) != "" && len(s) <= n }

// References are metadata only; never resolve, fetch or execute them in this adapter.
func safeResourceRef(s string) bool {
	if !text(s, 1000) || strings.ContainsAny(s, "\r\n\t\x00") || strings.ContainsAny(s, "?#") {
		return false
	}
	if strings.Contains(s, "://") {
		u, err := url.Parse(s)
		if err != nil || u.Hostname() == "" || (u.User != nil && u.Scheme != "ssh") {
			return false
		}
		if u.User != nil {
			if _, present := u.User.Password(); present {
				return false
			}
		}
		return u.Scheme == "https" || u.Scheme == "http" || u.Scheme == "ssh" || u.Scheme == "git"
	}
	return true
}
func copyResource(v p.Resource) p.Resource {
	v.RelatedCodeIDs = append([]string(nil), v.RelatedCodeIDs...)
	return v
}

func (m *Panel) ListResources(_ context.Context, a r.Actor) ([]p.Resource, error) {
	if e := readAllowed(a); e != nil {
		return nil, e
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	items := sorted(m.unit(a).resources)
	for i := range items {
		items[i] = copyResource(items[i])
	}
	return items, nil
}
func (m *Panel) Register(_ context.Context, a r.Actor, key string, in p.ResourceInput) (p.Resource, error) {
	if e := a.Require("owner"); e != nil {
		return p.Resource{}, e
	}
	in.Name = strings.TrimSpace(in.Name)
	in.Description = strings.TrimSpace(in.Description)
	if !text(in.Name, 180) || !text(in.Description, 1200) {
		return p.Resource{}, r.ErrInvalid
	}
	in.CodePath = strings.TrimSpace(in.CodePath)
	in.WorkflowRef = strings.TrimSpace(in.WorkflowRef)
	if in.Kind != "WORKFLOW" && in.WorkflowRef != "" {
		return p.Resource{}, r.ErrInvalid
	}
	if in.Kind == "WORKFLOW" && !safeResourceRef(in.WorkflowRef) {
		return p.Resource{}, r.ErrInvalid
	}
	in.PluginHost = strings.TrimSpace(in.PluginHost)
	in.PluginScope = strings.TrimSpace(in.PluginScope)
	in.PluginPackageRef = strings.TrimSpace(in.PluginPackageRef)
	in.PluginDigest = strings.TrimSpace(in.PluginDigest)
	in.PluginCompatibility = strings.TrimSpace(in.PluginCompatibility)
	if in.Kind == "PLUGIN" {
		validScope := (in.PluginHost == "HARNESS" && (in.PluginScope == "PLATFORM" || in.PluginScope == "SESSION")) || (in.PluginHost == "DIFY" && (in.PluginScope == "PLATFORM" || in.PluginScope == "WORKSPACE"))
		validDigest := len(in.PluginDigest) == 71 && strings.HasPrefix(in.PluginDigest, "sha256:") && strings.IndexFunc(in.PluginDigest[7:], func(c rune) bool { return !strings.ContainsRune("0123456789abcdef", c) }) == -1
		if !validScope || !validDigest || !safeResourceRef(in.PluginPackageRef) || !text(in.PluginCompatibility, 180) {
			return p.Resource{}, r.ErrInvalid
		}
	} else if in.PluginHost != "" || in.PluginScope != "" || in.PluginPackageRef != "" || in.PluginDigest != "" || in.PluginCompatibility != "" {
		return p.Resource{}, r.ErrInvalid
	}
	in.TestDeploymentRef = strings.TrimSpace(in.TestDeploymentRef)
	in.ProductionDeploymentRef = strings.TrimSpace(in.ProductionDeploymentRef)
	in.RelatedCodeIDs = append([]string(nil), in.RelatedCodeIDs...)
	sort.Strings(in.RelatedCodeIDs)
	switch in.Kind {
	case "CODE":
		if !safeResourceRef(in.CodePath) || len(in.RelatedCodeIDs) != 0 || in.TestDeploymentRef != "" || in.ProductionDeploymentRef != "" {
			return p.Resource{}, r.ErrInvalid
		}
	case "SERVICE":
		if in.CodePath != "" || len(in.RelatedCodeIDs) == 0 || len(in.RelatedCodeIDs) > 32 || !safeResourceRef(in.TestDeploymentRef) || !safeResourceRef(in.ProductionDeploymentRef) || in.TestDeploymentRef == in.ProductionDeploymentRef {
			return p.Resource{}, r.ErrInvalid
		}
		for i, id := range in.RelatedCodeIDs {
			if !text(id, 128) || (i > 0 && id == in.RelatedCodeIDs[i-1]) {
				return p.Resource{}, r.ErrInvalid
			}
		}
	case "MCP", "SKILL", "PLUGIN", "WORKFLOW":
		if in.CodePath != "" || len(in.RelatedCodeIDs) != 0 || in.TestDeploymentRef != "" || in.ProductionDeploymentRef != "" {
			return p.Resource{}, r.ErrInvalid
		}
	default:
		return p.Resource{}, r.ErrInvalid
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	f := m.unit(a)
	result, err := replay(f, a, "register", key, in, func() (p.Resource, error) {
		for _, id := range in.RelatedCodeIDs {
			code, ok := f.resources[id]
			if !ok || code.Kind != "CODE" {
				return p.Resource{}, r.ErrNotFound
			}
		}
		for _, x := range f.resources {
			if x.Kind == in.Kind && strings.EqualFold(x.Name, in.Name) {
				return p.Resource{}, r.ErrConflict
			}
		}
		id, e := r.NewID()
		if e != nil {
			return p.Resource{}, e
		}
		v := p.Resource{ID: id, ResourceInput: in}
		f.resources[id] = v
		return v, nil
	})
	return copyResource(result), err
}
func (m *Panel) ListBindings(_ context.Context, a r.Actor) ([]p.Binding, error) {
	if e := readAllowed(a); e != nil {
		return nil, e
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return sorted(m.unit(a).bindings), nil
}
func (m *Panel) Bind(_ context.Context, a r.Actor, key string, in p.BindingInput) (p.Binding, error) {
	if e := a.Require("owner"); e != nil {
		return p.Binding{}, e
	}
	in.Lane = strings.TrimSpace(in.Lane)
	if in.Environment != a.Scope.Environment || !text(in.Lane, 64) {
		return p.Binding{}, r.ErrInvalid
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	f := m.unit(a)
	return replay(f, a, "bind", key, in, func() (p.Binding, error) {
		resource, ok := f.resources[in.ResourceID]
		if !ok {
			return p.Binding{}, r.ErrNotFound
		}
		deploymentRef := ""
		if resource.Kind == "SERVICE" {
			// This adapter may only bind local test deployments. A production candidate
			// is metadata, never authorization to bind or deploy across environments.
			if in.Environment != "test" {
				return p.Binding{}, r.ErrForbidden
			}
			deploymentRef = resource.TestDeploymentRef
		}
		for _, b := range f.bindings {
			if b.BindingInput == in {
				return p.Binding{}, r.ErrConflict
			}
		}
		id, e := r.NewID()
		if e != nil {
			return p.Binding{}, e
		}
		b := p.Binding{ID: id, BindingInput: in, DeploymentRef: deploymentRef}
		f.bindings[id] = b
		return b, nil
	})
}
func buildPlan(f *fixture, bid string, in p.PlanInput) (p.Plan, error) {
	b, ok := f.bindings[bid]
	if !ok {
		return p.Plan{}, r.ErrNotFound
	}
	if in.PreviewGeneration != nil && *in.PreviewGeneration != b.Generation {
		// Approval must bind the same plan the user confirmed, not a recomputed newer one.
		return p.Plan{}, r.ErrConflict
	}
	in.PreviewGeneration = nil // canonical plan uses its own ExpectedGeneration value
	if !text(in.Revision, 200) {
		return p.Plan{}, r.ErrInvalid
	}
	if f.resources[b.ResourceID].Kind == "MCP" && in.Endpoint == "" {
		return p.Plan{}, r.ErrInvalid
	}
	if in.Endpoint != "" {
		u, e := url.Parse(in.Endpoint)
		if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || len(in.Endpoint) > 300 {
			return p.Plan{}, r.ErrInvalid
		}
	}
	return p.Plan{BindingID: b.ID, ResourceID: b.ResourceID, Environment: b.Environment, Lane: b.Lane, DeploymentRef: b.DeploymentRef, ExpectedGeneration: b.Generation, PlanInput: in}, nil
}
func (m *Panel) Preview(_ context.Context, a r.Actor, bid string, in p.PlanInput) (p.Plan, error) {
	if e := readAllowed(a); e != nil {
		return p.Plan{}, e
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return buildPlan(m.unit(a), bid, in)
}
func (m *Panel) Submit(_ context.Context, a r.Actor, bid, key string, in p.PlanInput) (p.Approval, error) {
	if e := a.Require("owner"); e != nil {
		return p.Approval{}, e
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	f := m.unit(a)
	return replay(f, a, "submit/"+bid, key, in, func() (p.Approval, error) {
		plan, e := buildPlan(f, bid, in)
		if e != nil {
			return p.Approval{}, e
		}
		for _, v := range f.approvals {
			if v.Plan == plan && (v.State == "PENDING" || v.State == "APPROVED") {
				return p.Approval{}, r.ErrConflict
			}
		}
		id, e := r.NewID()
		if e != nil {
			return p.Approval{}, e
		}
		v := p.Approval{ID: id, Plan: plan, State: "PENDING", Requester: a.ID}
		f.approvals[id] = v
		return v, nil
	})
}
func (m *Panel) ListApprovals(_ context.Context, a r.Actor) ([]p.Approval, error) {
	if e := readAllowed(a); e != nil {
		return nil, e
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return sorted(m.unit(a).approvals), nil
}
func (m *Panel) Decide(_ context.Context, a r.Actor, id, key string, in p.Decision) (p.Approval, error) {
	if e := a.Require("reviewer"); e != nil {
		return p.Approval{}, e
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if (in.Action != "APPROVE" && in.Action != "RETURN") || len(in.Reason) > 600 || (in.Action == "RETURN" && in.Reason == "") {
		return p.Approval{}, r.ErrInvalid
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	f := m.unit(a)
	return replay(f, a, "decide/"+id, key, in, func() (p.Approval, error) {
		v, ok := f.approvals[id]
		if !ok {
			return v, r.ErrNotFound
		}
		if v.Requester == a.ID {
			return v, r.ErrForbidden
		}
		if v.State != "PENDING" {
			return v, r.ErrConflict
		}
		v.State = "APPROVED"
		if in.Action == "RETURN" {
			v.State = "RETURNED"
		}
		v.Reason = in.Reason
		f.approvals[id] = v
		return v, nil
	})
}
func (m *Panel) Withdraw(_ context.Context, a r.Actor, id, key string) (p.Approval, error) {
	if e := a.Require("owner"); e != nil {
		return p.Approval{}, e
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	f := m.unit(a)
	return replay(f, a, "withdraw/"+id, key, id, func() (p.Approval, error) {
		v, ok := f.approvals[id]
		if !ok {
			return v, r.ErrNotFound
		}
		if v.Requester != a.ID {
			return v, r.ErrForbidden
		}
		if v.State != "PENDING" {
			return v, r.ErrConflict
		}
		v.State = "WITHDRAWN"
		f.approvals[id] = v
		return v, nil
	})
}
func (m *Panel) Start(_ context.Context, a r.Actor, bid, key, aid string) (p.Operation, error) {
	if e := a.Require("publisher"); e != nil {
		return p.Operation{}, e
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	f := m.unit(a)
	v, e := replay(f, a, "start/"+bid, key, aid, func() (p.Operation, error) {
		ap, ok := f.approvals[aid]
		if !ok || ap.Plan.BindingID != bid {
			return p.Operation{}, r.ErrNotFound
		}
		if ap.State != "APPROVED" || f.bindings[bid].Generation != ap.Plan.ExpectedGeneration {
			return p.Operation{}, r.ErrConflict
		}
		for _, op := range f.operations {
			inFlight := op.State != "SUCCEEDED" && op.State != "FAILED"
			if op.ApprovalID == aid || (op.Plan.BindingID == bid && inFlight) {
				return p.Operation{}, r.ErrConflict
			}
		}
		id, e := r.NewID()
		if e != nil {
			return p.Operation{}, e
		}
		// In this in-memory downstream simulator, recording the unique operation
		// consumes its exact approved plan and reserves the binding atomically.
		// Real approval/release services must provide their own durable receipts.
		op := p.Operation{ID: id, ApprovalID: aid, Plan: ap.Plan, State: "QUEUED", Receipts: []p.Receipt{{Target: "deployment", State: "PENDING"}}}
		f.operations[id] = op
		return op, nil
	})
	if e == nil {
		// The admission receipt is QUEUED even if the simulated worker runs quickly.
		// Never execute a target on the request's synchronous call stack.
		go m.RunQueued(a, v.ID)
	}
	return copyOperation(v), e
}

// RunQueued is the in-process mock release worker, not a production executor.
// Repeated wakeups/replays are safe: only QUEUED may perform the one mock apply.
func (m *Panel) RunQueued(a r.Actor, id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	f := m.unit(a)
	op, ok := f.operations[id]
	if !ok || op.State != "QUEUED" {
		return
	}
	b, ok := f.bindings[op.Plan.BindingID]
	if !ok || b.Generation != op.Plan.ExpectedGeneration {
		op.State = "FAILED"
		f.operations[id] = op
		return
	}
	op.State = "APPLYING"
	f.operations[id] = op
	f.target.apply(op)
	op.State = "RECONCILING"
	op.Receipts = []p.Receipt{{Target: "deployment", State: "UNKNOWN"}}
	f.operations[id] = op
	if !m.failFirst {
		verifyAndActivate(f, op)
	}
}

// Called while holding the fixture lock. Read-back is not another apply.
func verifyAndActivate(f *fixture, op p.Operation) p.Operation {
	verified := f.target.readBack(op)
	op.Receipts = []p.Receipt{{Target: "deployment", State: verified}}
	b, exists := f.bindings[op.Plan.BindingID]
	switch {
	case verified == "NOT_APPLIED":
		op.State = "FAILED"
	case verified == "VERIFIED" && exists && b.Generation == op.Plan.ExpectedGeneration:
		b.ActiveApprovalID = op.ApprovalID
		b.Generation++
		f.bindings[b.ID] = b
		op.State = "SUCCEEDED"
	default:
		// Unknown target state or a changed generation cannot activate a plan.
		op.State = "RECONCILING"
	}
	f.operations[op.ID] = op
	return op
}
func copyOperation(v p.Operation) p.Operation {
	v.Receipts = append([]p.Receipt(nil), v.Receipts...)
	return v
}
func (m *Panel) Reconcile(_ context.Context, a r.Actor, id, key string) (p.Operation, error) {
	if e := a.Require("publisher"); e != nil {
		return p.Operation{}, e
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	f := m.unit(a)
	v, e := replay(f, a, "reconcile/"+id, key, id, func() (p.Operation, error) {
		op, ok := f.operations[id]
		if !ok {
			return op, r.ErrNotFound
		}
		if op.State != "RECONCILING" {
			return op, r.ErrConflict
		}
		return verifyAndActivate(f, op), nil
	})
	return copyOperation(v), e
}
func (m *Panel) GetOperation(_ context.Context, a r.Actor, id string) (p.Operation, error) {
	if e := readAllowed(a); e != nil {
		return p.Operation{}, e
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	op, ok := m.unit(a).operations[id]
	if !ok {
		return op, r.ErrNotFound
	}
	return copyOperation(op), nil
}
func (m *Panel) ListOperations(_ context.Context, a r.Actor) ([]p.Operation, error) {
	if e := readAllowed(a); e != nil {
		return nil, e
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	ops := sorted(m.unit(a).operations)
	for i := range ops {
		ops[i] = copyOperation(ops[i])
	}
	return ops, nil
}

var (
	_ p.Catalog   = (*Panel)(nil)
	_ p.Approvals = (*Panel)(nil)
	_ p.Delivery  = (*Panel)(nil)
)
