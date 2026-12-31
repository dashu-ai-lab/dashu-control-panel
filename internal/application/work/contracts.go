// Package work contains consumer-owned interfaces for employee tasks and reviews.
package work

import (
	"context"
	"time"

	r "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
)

type Material struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
type TaskInput struct {
	Instruction string `json:"instruction"`
	MaterialRef string `json:"material_ref"`
}

// TaskPreview describes an advisory, non-mutating draft check. Submit revalidates access.
type TaskPreview struct {
	TaskInput
	MaterialName   string `json:"material_name"`
	EnvironmentRef string `json:"environment_ref"`
	ExecutionMode  string `json:"execution_mode"`
	OutputKind     string `json:"output_kind"`
	Mock           bool   `json:"mock"`
}
type Task struct {
	ID string `json:"id"`
	TaskInput
	Owner      string `json:"owner"`
	State      string `json:"state"`
	ParentID   string `json:"parent_id,omitempty"`
	ArtifactID string `json:"artifact_id,omitempty"`
	// Operation metadata is not part of the legacy task representation.
	OperationID string    `json:"-"`
	AttemptID   string    `json:"-"`
	UpdatedAt   time.Time `json:"-"`
}

type VersionRef struct {
	ID        string `json:"id"`
	VersionID string `json:"version_id"`
	Digest    string `json:"digest"`
}

// ConfirmedTasks is the consumer-owned task authority for v2 writes. The
// authority owns previews, configuration resolution and atomic admission; none
// of that state belongs in the HTTP service.
type ConfirmedTasks interface {
	PreviewConfirmedTask(context.Context, r.Actor, TaskDraft) (ConfirmedPreview, error)
	SubmitConfirmedTask(context.Context, r.Actor, string, TaskDraft, string) (TaskReceipt, error)
}

type RuntimeSelection struct {
	Kind        string     `json:"kind"`
	ResourceRef VersionRef `json:"resource_ref"`
	ToolKeys    []string   `json:"tool_keys"`
}

type ConfirmedInput struct {
	Kind             string             `json:"kind"`
	ProjectRef       *string            `json:"project_ref,omitempty"`
	Instruction      string             `json:"instruction"`
	MaterialRefs     []VersionRef       `json:"material_refs"`
	ExecutionMode    string             `json:"execution_mode"`
	RuntimeConfigRef VersionRef         `json:"runtime_config_ref"`
	RuntimeResources []RuntimeSelection `json:"runtime_resources"`
}

type Continuation struct {
	ParentTaskID string       `json:"parent_task_id"`
	ArtifactRefs []VersionRef `json:"artifact_refs"`
}

type TaskDraft struct {
	Input        ConfirmedInput `json:"input"`
	Continuation *Continuation  `json:"continuation"`
}

type PreviewIssue struct {
	Kind    string   `json:"kind"`
	Message string   `json:"message"`
	Choices []string `json:"choices"`
}

type Budget struct {
	Status         string `json:"status"`
	EstimatedUnits string `json:"estimated_units"`
	Unit           string `json:"unit"`
}

type ConfirmedPreview struct {
	TaskDraft
	InputDigest               string         `json:"input_digest"`
	PreviewDigest             string         `json:"preview_digest"`
	EffectiveRuntimeConfigRef *VersionRef    `json:"effective_runtime_config_ref"`
	Budget                    Budget         `json:"budget"`
	AllowedExecutionModes     []string       `json:"allowed_execution_modes"`
	MissingPermissions        []string       `json:"missing_permissions"`
	BlockingIssues            []PreviewIssue `json:"blocking_issues"`
	ExpectedOutputs           []string       `json:"expected_outputs"`
	ExpiresAt                 time.Time      `json:"expires_at"`
}

type TaskReceipt struct {
	OperationID string `json:"operation_id"`
	TaskID      string `json:"task_id"`
	Status      string `json:"status"`
}

type TaskSnapshot struct {
	ID               string       `json:"id"`
	Kind             string       `json:"kind"`
	ProjectRef       *string      `json:"project_ref"`
	Status           string       `json:"status"`
	Stage            string       `json:"stage"`
	AttemptID        *string      `json:"attempt_id"`
	ExecutionMode    string       `json:"execution_mode"`
	OperationID      string       `json:"operation_id"`
	MaterialRefs     []VersionRef `json:"material_refs"`
	ArtifactRefs     []VersionRef `json:"artifact_refs"`
	SnapshotSequence uint64       `json:"snapshot_sequence"`
	UpdatedAt        time.Time    `json:"updated_at"`
	AllowedActions   []string     `json:"allowed_actions"`
	RuntimeProfile   string       `json:"runtime_profile,omitempty"`
	RuntimeConfigRef *VersionRef  `json:"runtime_config_ref"`
}

type TaskEvent struct {
	EventID     string      `json:"event_id"`
	Sequence    uint64      `json:"sequence"`
	TaskID      string      `json:"task_id"`
	AttemptID   string      `json:"attempt_id"`
	Type        string      `json:"type"`
	OccurredAt  time.Time   `json:"occurred_at"`
	Summary     string      `json:"summary"`
	ArtifactRef *VersionRef `json:"artifact_ref"`
}

type TaskEventQuery struct {
	AfterSequence *uint64
	Cursor        string
	Limit         int
}

const MaxTaskSequence uint64 = 9007199254740991

type TaskEventPage struct {
	Items      []TaskEvent `json:"items"`
	NextCursor *string     `json:"next_cursor"`
}

type TaskOperation struct {
	ID          string    `json:"id"`
	TaskID      string    `json:"task_id"`
	Status      string    `json:"status"`
	FailureCode *int      `json:"failure_code"`
	UpdatedAt   time.Time `json:"updated_at"`
}
type Artifact struct {
	ID      string `json:"id"`
	TaskID  string `json:"task_id"`
	Name    string `json:"name"`
	Content string `json:"content"`
	Mock    bool   `json:"mock"`
}
type Template struct {
	ID          string `json:"id"`
	Version     string `json:"version"`
	Name        string `json:"name"`
	Description string `json:"description"`
}
type FlowInput struct {
	TemplateID      string `json:"template_id"`
	TemplateVersion string `json:"template_version"`
	MaterialRef     string `json:"material_ref"`
	Title           string `json:"title"`
}
type Review struct {
	ID     string `json:"id"`
	Group  string `json:"group"`
	State  string `json:"state"`
	Reason string `json:"reason,omitempty"`
}
type ReviewRound struct {
	MaterialRef     string   `json:"material_ref"`
	MaterialVersion int      `json:"material_version"`
	Reviews         []Review `json:"reviews"`
}
type Flow struct {
	ID string `json:"id"`
	FlowInput
	Owner           string        `json:"owner"`
	ResourceID      string        `json:"resource_id"`
	State           string        `json:"state"`
	MaterialVersion int           `json:"material_version"`
	Reviews         []Review      `json:"reviews"`
	History         []ReviewRound `json:"history,omitempty"`
	DispatchID      string        `json:"dispatch_id,omitempty"`
	DispatchState   string        `json:"dispatch_state,omitempty"`
	DispatchReceipt string        `json:"dispatch_receipt,omitempty"`
}
type ResubmitInput struct {
	MaterialRef     string `json:"material_ref"`
	ExpectedVersion int    `json:"expected_version"`
}
type Decision struct {
	Action          string `json:"action"`
	Reason          string `json:"reason,omitempty"`
	MaterialVersion int    `json:"material_version"`
}
type Todo struct {
	FlowID          string `json:"flow_id"`
	ReviewID        string `json:"review_id"`
	Title           string `json:"title"`
	ResourceID      string `json:"resource_id"`
	Group           string `json:"group"`
	MaterialVersion int    `json:"material_version"`
}

type Tasks interface {
	Materials(context.Context, r.Actor) ([]Material, error)
	ListTasks(context.Context, r.Actor) ([]Task, error)
	GetTask(context.Context, r.Actor, string) (Task, error)
	GetTaskSnapshot(context.Context, r.Actor, string) (TaskSnapshot, error)
	ListTaskEvents(context.Context, r.Actor, string, TaskEventQuery) (TaskEventPage, error)
	GetTaskOperation(context.Context, r.Actor, string) (TaskOperation, error)
	PreviewTask(context.Context, r.Actor, TaskInput) (TaskPreview, error)
	StartTask(context.Context, r.Actor, string, TaskInput) (Task, error)
	CancelTask(context.Context, r.Actor, string, string) (Task, error)
	ContinueTask(context.Context, r.Actor, string, string, TaskInput) (Task, error)
	GetArtifact(context.Context, r.Actor, string) (Artifact, error)
}
type Templates interface {
	ListTemplates(context.Context, r.Actor) ([]Template, error)
	Recommend(context.Context, r.Actor, string) ([]Template, error)
}
type Workflows interface {
	ListFlows(context.Context, r.Actor) ([]Flow, error)
	GetFlow(context.Context, r.Actor, string) (Flow, error)
	StartFlow(context.Context, r.Actor, string, FlowInput) (Flow, error)
	Resubmit(context.Context, r.Actor, string, string, ResubmitInput) (Flow, error)
	ReconcileDispatch(context.Context, r.Actor, string, string, string) (Flow, error)
}
type Reviews interface {
	ListTodos(context.Context, r.Actor) ([]Todo, error)
	// Routes a scoped ID to the workflow approval authority without relying on its format.
	OwnsReview(context.Context, r.Actor, string) (bool, error)
	DecideReview(context.Context, r.Actor, string, string, Decision) (Flow, error)
}

// Services is dependency injection only, not a shared transaction or data store.
type WorkspaceLink struct {
	Kind  string `json:"kind"`
	State string `json:"state"`
	URL   string `json:"url,omitempty"`
}

type Services struct {
	// Configured development navigation only; never a Dify credential or health assertion.
	StudioURL      string
	Tasks          Tasks
	ConfirmedTasks ConfirmedTasks
	Templates      Templates
	Workflows      Workflows
	Reviews        Reviews
}
