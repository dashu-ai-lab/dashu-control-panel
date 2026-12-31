package demo

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	w "github.com/dashu-ai-lab/dashu-control-panel/internal/application/work"
	r "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
)

// Work simulates task, template and approval services. It never executes a model or reads files.
// State is isolated by scope and lives only for the mock process lifetime.
type Work struct {
	mu                   sync.Mutex
	scopes               map[r.Scope]*workFixture
	resourceOwners       map[string]map[string]bool
	now                  func() time.Time
	loseDispatchResponse bool
}
type workFixture struct {
	tasks      map[string]w.Task
	operations map[string]string
	events     map[string][]w.TaskEvent
	cursors    map[string]map[uint64]eventCursor
	due        map[string]time.Time
	flows      map[string]w.Flow
	commands   map[commandKey]record
	// Simulates downstream receipts, separate from the task coordinator's observed status.
	accepted map[string]string
	previews map[string]previewRecord
	locked   map[string]taskLock
}

type previewRecord struct {
	owner       string
	inputDigest string
	effective   w.VersionRef
	expiresAt   time.Time
}

type taskLock struct {
	input     w.ConfirmedInput
	effective w.VersionRef
}

type eventCursor struct {
	token     string
	expiresAt time.Time
}

const DemoApprovalResource = "demo-order-resource"

func NewWork(resourceOwners map[string][]string) *Work {
	return NewWorkWithDispatchScenario(resourceOwners, false)
}

func NewWorkWithDispatchScenario(resourceOwners map[string][]string, loseResponse bool) *Work {
	owners := make(map[string]map[string]bool, len(resourceOwners))
	for resourceID, people := range resourceOwners {
		owners[resourceID] = make(map[string]bool, len(people))
		for _, person := range people {
			if person != "" {
				owners[resourceID][person] = true
			}
		}
	}
	return &Work{scopes: map[r.Scope]*workFixture{}, resourceOwners: owners, now: time.Now, loseDispatchResponse: loseResponse}
}

func (m *Work) canDecide(a r.Actor, f w.Flow) bool {
	return a.Role == "reviewer" && a.ID != f.Owner && m.resourceOwners[f.ResourceID][a.ID]
}
func (m *Work) unit(a r.Actor) *workFixture {
	f := m.scopes[a.Scope]
	if f == nil {
		f = &workFixture{tasks: map[string]w.Task{}, operations: map[string]string{}, events: map[string][]w.TaskEvent{}, cursors: map[string]map[uint64]eventCursor{}, due: map[string]time.Time{}, flows: map[string]w.Flow{}, commands: map[commandKey]record{}, accepted: map[string]string{}, previews: map[string]previewRecord{}, locked: map[string]taskLock{}}
		m.scopes[a.Scope] = f
	}
	return f
}
func workReplay[I comparable, O any](f *workFixture, a r.Actor, route, key string, in I, fn func() (O, error)) (out O, err error) {
	if !text(key, 128) {
		return out, r.ErrInvalid
	}
	k := commandKey{a.ID, route, key}
	if v, ok := f.commands[k]; ok {
		if v.input != in {
			return out, r.ErrIdempotency
		}
		return v.output.(O), nil
	}
	out, err = fn()
	if err == nil {
		f.commands[k] = record{in, out}
	}
	return
}
func employee(a r.Actor) error {
	switch a.Role {
	case "employee", "owner", "reviewer", "publisher":
		return a.Require(a.Role)
	default:
		return r.ErrForbidden
	}
}
func requester(a r.Actor) error {
	switch a.Role {
	case "employee", "owner":
		return a.Require(a.Role)
	default:
		return r.ErrForbidden
	}
}
func materials() []w.Material {
	return []w.Material{{ID: "demo-material-1", Name: "测试材料 A：项目周报样例"}, {ID: "demo-material-2", Name: "测试材料 B：联合评审修订样例"}}
}
func validMaterial(id string) bool {
	for _, m := range materials() {
		if m.ID == id {
			return true
		}
	}
	return false
}
func template() w.Template {
	return w.Template{ID: "joint-review", Version: "v1", Name: "资源负责人审批", Description: "本机样例固定绑定 demo-order-resource；任一有审批权限的负责人批准即通过。尚未接入 Dify 或真实审批服务。"}
}
func (m *Work) Materials(_ context.Context, a r.Actor) ([]w.Material, error) {
	if e := employee(a); e != nil {
		return nil, e
	}
	return materials(), nil
}
func (m *Work) ListTemplates(_ context.Context, a r.Actor) ([]w.Template, error) {
	if e := requester(a); e != nil {
		return nil, e
	}
	return []w.Template{template()}, nil
}
func (m *Work) Recommend(_ context.Context, a r.Actor, in string) ([]w.Template, error) {
	if e := requester(a); e != nil {
		return nil, e
	}
	if !text(in, 1200) {
		return nil, r.ErrInvalid
	}
	if strings.Contains(in, "评审") || strings.Contains(in, "审批") {
		return []w.Template{template()}, nil
	}
	return []w.Template{}, nil
}

// Call under the same fixture lock used to update the task projection.
func appendTaskEvent(f *workFixture, t w.Task, kind, summary string, artifact *w.VersionRef) {
	seq := uint64(len(f.events[t.ID])) + 1
	f.events[t.ID] = append(f.events[t.ID], w.TaskEvent{
		EventID: fmt.Sprintf("%s:%d", t.ID, seq), Sequence: seq, TaskID: t.ID,
		AttemptID: t.AttemptID, Type: kind, OccurredAt: t.UpdatedAt,
		Summary: summary, ArtifactRef: artifact,
	})
}

func fixtureRef(id, content string) w.VersionRef {
	return w.VersionRef{ID: id, VersionID: "mock-v1", Digest: fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(content)))}
}

func artifactContent(t w.Task) string {
	return "【固定联调样例，非 AI 生成】\n材料：" + t.MaterialRef + "\n交办：" + t.Instruction + "\n此成果用于验证预览、下载与续改流程。未调用 Harness、模型或真实文档。"
}

func (m *Work) settle(f *workFixture, t w.Task) w.Task {
	if t.State == "QUEUED" && !m.now().Before(f.due[t.ID]) {
		t.State = "SUCCEEDED"
		t.UpdatedAt = f.due[t.ID].UTC()
		t.ArtifactID = "mock-artifact-" + t.ID
		f.tasks[t.ID] = t
		ref := fixtureRef(t.ArtifactID, artifactContent(t))
		appendTaskEvent(f, t, "ARTIFACT_READY", "模拟成果已就绪", &ref)
		appendTaskEvent(f, t, "STATE_CHANGED", "任务已完成（模拟）", nil)
	}
	return t
}
func (m *Work) ListTasks(_ context.Context, a r.Actor) ([]w.Task, error) {
	if e := employee(a); e != nil {
		return nil, e
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	f := m.unit(a)
	out := []w.Task{}
	for _, t := range sorted(f.tasks) {
		if t.Owner == a.ID {
			out = append(out, m.settle(f, t))
		}
	}
	return out, nil
}
func (m *Work) GetTask(_ context.Context, a r.Actor, id string) (w.Task, error) {
	if e := employee(a); e != nil {
		return w.Task{}, e
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	f := m.unit(a)
	t, ok := f.tasks[id]
	if !ok || t.Owner != a.ID {
		return w.Task{}, r.ErrNotFound
	}
	return m.settle(f, t), nil
}

func (m *Work) GetTaskSnapshot(_ context.Context, a r.Actor, id string) (w.TaskSnapshot, error) {
	if err := employee(a); err != nil {
		return w.TaskSnapshot{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	f := m.scopes[a.Scope]
	if f == nil || f.tasks[id].Owner != a.ID {
		return w.TaskSnapshot{}, r.ErrNotFound
	}
	t := m.settle(f, f.tasks[id])
	v := w.TaskSnapshot{ID: id, Kind: "OPEN_TASK", Status: t.State, Stage: "ADMISSION",
		AttemptID: &t.AttemptID, ExecutionMode: "LOCAL", OperationID: t.OperationID,
		MaterialRefs: []w.VersionRef{}, ArtifactRefs: []w.VersionRef{}, AllowedActions: []string{},
		SnapshotSequence: uint64(len(f.events[id])), UpdatedAt: t.UpdatedAt}
	if locked, ok := f.locked[id]; ok {
		input := locked.input
		v.Kind, v.ExecutionMode = input.Kind, input.ExecutionMode
		if input.ProjectRef != nil {
			project := *input.ProjectRef
			v.ProjectRef = &project
		}
		v.MaterialRefs = append(v.MaterialRefs, input.MaterialRefs...)
		v.RuntimeProfile, v.RuntimeConfigRef = "MODEL", &locked.effective
	} else {
		for _, material := range materials() {
			if material.ID == t.MaterialRef {
				v.MaterialRefs = append(v.MaterialRefs, fixtureRef(material.ID, material.Name))
			}
		}
	}
	switch t.State {
	case "QUEUED":
		v.AllowedActions = append(v.AllowedActions, "task.cancel")
	case "SUCCEEDED":
		v.Stage = "COMPLETED"
		v.ArtifactRefs = append(v.ArtifactRefs, fixtureRef(t.ArtifactID, artifactContent(t)))
		if requester(a) == nil {
			v.AllowedActions = append(v.AllowedActions, "task.continue")
		}
	case "CANCELLED":
		v.Stage = "TERMINATED"
	}
	return v, nil
}

func (m *Work) ListTaskEvents(_ context.Context, a r.Actor, id string, q w.TaskEventQuery) (w.TaskEventPage, error) {
	if err := employee(a); err != nil {
		return w.TaskEventPage{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	f := m.scopes[a.Scope]
	if f == nil || f.tasks[id].Owner != a.ID {
		return w.TaskEventPage{}, r.ErrNotFound
	}
	if q.Limit < 1 || q.Limit > 100 || (q.Cursor != "" && q.AfterSequence != nil) {
		return w.TaskEventPage{}, r.ErrInvalid
	}
	now := m.now()
	var after uint64
	if q.Cursor != "" {
		for position, c := range f.cursors[id] {
			if c.token == q.Cursor && now.Before(c.expiresAt) {
				after = position
				break
			}
		}
		if after == 0 {
			return w.TaskEventPage{}, r.ErrInvalid
		}
	} else if q.AfterSequence != nil {
		after = *q.AfterSequence
	}
	m.settle(f, f.tasks[id])
	events := f.events[id]
	if after > uint64(len(events)) {
		return w.TaskEventPage{}, r.ErrInvalid
	}
	end := min(int(after)+q.Limit, len(events))
	out := w.TaskEventPage{Items: append([]w.TaskEvent{}, events[int(after):end]...)}
	for i, event := range out.Items {
		if event.ArtifactRef != nil {
			ref := *event.ArtifactRef
			out.Items[i].ArtifactRef = &ref
		}
	}
	if end < len(events) {
		if f.cursors[id] == nil {
			f.cursors[id] = make(map[uint64]eventCursor)
		}
		c := f.cursors[id][uint64(end)]
		if !now.Before(c.expiresAt) {
			token, err := r.NewID()
			if err != nil {
				return w.TaskEventPage{}, err
			}
			c = eventCursor{token: token, expiresAt: now.Add(10 * time.Minute)}
			f.cursors[id][uint64(end)] = c
		}
		out.NextCursor = &c.token
	}
	return out, nil
}

func (m *Work) GetTaskOperation(_ context.Context, a r.Actor, id string) (w.TaskOperation, error) {
	if err := employee(a); err != nil {
		return w.TaskOperation{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	f := m.scopes[a.Scope]
	if f == nil {
		return w.TaskOperation{}, r.ErrNotFound
	}
	t, ok := f.tasks[f.operations[id]]
	if !ok || t.Owner != a.ID {
		return w.TaskOperation{}, r.ErrNotFound
	}
	t = m.settle(f, t)
	return w.TaskOperation{ID: id, TaskID: t.ID, Status: t.State, UpdatedAt: t.UpdatedAt}, nil
}

// PreviewTask checks the same input and role as StartTask without allocating an ID,
// creating a scope fixture, or executing a model.
func (m *Work) PreviewTask(_ context.Context, a r.Actor, in w.TaskInput) (w.TaskPreview, error) {
	if e := requester(a); e != nil {
		return w.TaskPreview{}, e
	}
	return previewTask(a, in)
}
func previewTask(a r.Actor, in w.TaskInput) (w.TaskPreview, error) {
	if !text(in.Instruction, 1200) {
		return w.TaskPreview{}, r.ErrInvalid
	}
	for _, material := range materials() {
		if material.ID == in.MaterialRef {
			return w.TaskPreview{TaskInput: in, MaterialName: material.Name, EnvironmentRef: a.Scope.Environment, ExecutionMode: "local-mock", OutputKind: "text/plain", Mock: true}, nil
		}
	}
	return w.TaskPreview{}, r.ErrInvalid
}
func newTask(m *Work, f *workFixture, a r.Actor, in w.TaskInput, parent string) (w.Task, error) {
	if _, e := previewTask(a, in); e != nil {
		return w.Task{}, e
	}
	return admitTask(m, f, a, in, parent)
}

func admitTask(m *Work, f *workFixture, a r.Actor, in w.TaskInput, parent string) (w.Task, error) {
	id, e := r.NewID()
	if e != nil {
		return w.Task{}, e
	}
	operation, e := r.NewID()
	if e != nil {
		return w.Task{}, e
	}
	attempt, e := r.NewID()
	if e != nil {
		return w.Task{}, e
	}
	if operation == id || attempt == id || attempt == operation || f.operations[operation] != "" || f.tasks[id].ID != "" {
		return w.Task{}, r.ErrConflict
	}
	now := m.now().UTC()
	t := w.Task{ID: id, TaskInput: in, Owner: a.ID, State: "QUEUED", ParentID: parent, OperationID: operation, AttemptID: attempt, UpdatedAt: now}
	f.tasks[id] = t
	appendTaskEvent(f, t, "STATE_CHANGED", "任务已排队（模拟）", nil)
	f.operations[operation] = id
	f.due[id] = now.Add(3 * time.Second)
	return t, nil
}
func (m *Work) StartTask(_ context.Context, a r.Actor, key string, in w.TaskInput) (w.Task, error) {
	if e := requester(a); e != nil {
		return w.Task{}, e
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	f := m.unit(a)
	return workReplay(f, a, "task", key, in, func() (w.Task, error) { return newTask(m, f, a, in, "") })
}

const confirmedPreviewTTL = 5 * time.Minute

// These are deliberately local fixture references, not discovery or a Governance API.
func DemoModelRef(id string) w.VersionRef { return fixtureRef(id, "mock model "+id) }

func testDigest(v any) string {
	// Only fixed, JSON-serializable fixture structs are passed to this helper.
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return fmt.Sprintf("sha256:%x", sha256.Sum256(b))
}

func (m *Work) resolveConfirmed(f *workFixture, a r.Actor, d w.TaskDraft) (w.VersionRef, error) {
	in := d.Input
	if in.RuntimeConfigRef.ID != "demo-model-a" && in.RuntimeConfigRef.ID != "demo-model-b" {
		return w.VersionRef{}, r.ErrNotFound
	}
	if in.RuntimeConfigRef != DemoModelRef(in.RuntimeConfigRef.ID) {
		return w.VersionRef{}, r.ErrConflict
	}
	if in.ProjectRef != nil && *in.ProjectRef != "demo-project" {
		return w.VersionRef{}, r.ErrNotFound
	}
	for _, ref := range in.MaterialRefs {
		if !validMaterial(ref.ID) {
			return w.VersionRef{}, r.ErrNotFound
		}
		for _, mat := range materials() {
			if mat.ID == ref.ID && fixtureRef(mat.ID, mat.Name) != ref {
				return w.VersionRef{}, r.ErrConflict
			}
		}
	}
	for _, sel := range in.RuntimeResources {
		id := "demo-" + strings.ToLower(sel.Kind)
		if sel.ResourceRef.ID != id {
			return w.VersionRef{}, r.ErrNotFound
		}
		if fixtureRef(id, "mock runtime resource "+id) != sel.ResourceRef {
			return w.VersionRef{}, r.ErrConflict
		}
		for _, tool := range sel.ToolKeys {
			if tool != "search" {
				return w.VersionRef{}, r.ErrForbidden
			}
		}
	}
	if c := d.Continuation; c != nil {
		if f == nil {
			return w.VersionRef{}, r.ErrNotFound
		}
		parent, ok := f.tasks[c.ParentTaskID]
		if !ok || parent.Owner != a.ID {
			return w.VersionRef{}, r.ErrNotFound
		}
		// Observe the simulated due time without modifying the parent or events.
		if parent.State == "QUEUED" && !m.now().Before(f.due[parent.ID]) {
			parent.State, parent.ArtifactID = "SUCCEEDED", "mock-artifact-"+parent.ID
		}
		if parent.State != "SUCCEEDED" || len(c.ArtifactRefs) != 1 || c.ArtifactRefs[0] != fixtureRef(parent.ArtifactID, artifactContent(parent)) {
			return w.VersionRef{}, r.ErrConflict
		}
	}
	digest := testDigest(struct {
		Scope     r.Scope
		Model     w.VersionRef
		Resources []w.RuntimeSelection
		Mode      string
		Project   *string
	}{a.Scope, in.RuntimeConfigRef, in.RuntimeResources, in.ExecutionMode, in.ProjectRef})
	return w.VersionRef{ID: "demo-runtime-" + digest[7:], VersionID: "mock-v1", Digest: digest}, nil
}

func (m *Work) PreviewConfirmedTask(ctx context.Context, a r.Actor, d w.TaskDraft) (w.ConfirmedPreview, error) {
	if err := requester(a); err != nil {
		return w.ConfirmedPreview{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return w.ConfirmedPreview{}, err
	}
	effective, err := m.resolveConfirmed(m.scopes[a.Scope], a, d)
	if err != nil {
		return w.ConfirmedPreview{}, err
	}
	f := m.unit(a)
	now := m.now().UTC()
	for digest, rec := range f.previews {
		if !now.Before(rec.expiresAt) {
			delete(f.previews, digest)
		}
	}
	if len(f.previews) >= 4096 {
		return w.ConfirmedPreview{}, r.ErrDependencyUnavailable
	}
	nonce, err := r.NewID()
	if err != nil {
		return w.ConfirmedPreview{}, err
	}
	v := w.ConfirmedPreview{TaskDraft: d, InputDigest: testDigest(d), EffectiveRuntimeConfigRef: &effective,
		Budget: w.Budget{Status: "AVAILABLE", EstimatedUnits: "0", Unit: "MOCK"}, AllowedExecutionModes: []string{"LOCAL", "BACKGROUND"},
		MissingPermissions: []string{}, BlockingIssues: []w.PreviewIssue{}, ExpectedOutputs: []string{"模拟文本成果"}, ExpiresAt: now.Add(confirmedPreviewTTL)}
	v.PreviewDigest = testDigest(struct {
		Preview w.ConfirmedPreview
		Owner   string
		Nonce   string
	}{v, a.ID, nonce})
	f.previews[v.PreviewDigest] = previewRecord{a.ID, v.InputDigest, effective, v.ExpiresAt}
	return v, nil
}

func (m *Work) SubmitConfirmedTask(ctx context.Context, a r.Actor, key string, d w.TaskDraft, previewDigest string) (w.TaskReceipt, error) {
	if err := requester(a); err != nil {
		return w.TaskReceipt{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return w.TaskReceipt{}, err
	}
	f := m.unit(a)
	route, parent := "confirmed-task-v2", ""
	if d.Continuation != nil {
		parent = d.Continuation.ParentTaskID
		route += "/" + parent
	}
	inputDigest := testDigest(d)
	return workReplay(f, a, route, key, [2]string{inputDigest, previewDigest}, func() (w.TaskReceipt, error) {
		record, ok := f.previews[previewDigest]
		if !ok || record.owner != a.ID || record.inputDigest != inputDigest || !m.now().Before(record.expiresAt) {
			return w.TaskReceipt{}, r.ErrConflict
		}
		effective, err := m.resolveConfirmed(f, a, d)
		if err != nil {
			return w.TaskReceipt{}, err
		}
		if effective != record.effective {
			return w.TaskReceipt{}, r.ErrConflict
		}
		legacy := w.TaskInput{Instruction: d.Input.Instruction}
		if len(d.Input.MaterialRefs) > 0 {
			legacy.MaterialRef = d.Input.MaterialRefs[0].ID
		}
		var locked w.ConfirmedInput
		data, err := json.Marshal(d.Input)
		if err != nil {
			return w.TaskReceipt{}, err
		}
		if err := json.Unmarshal(data, &locked); err != nil {
			return w.TaskReceipt{}, err
		}
		t, err := admitTask(m, f, a, legacy, parent)
		if err != nil {
			return w.TaskReceipt{}, err
		}
		f.locked[t.ID] = taskLock{locked, effective}
		return w.TaskReceipt{OperationID: t.OperationID, TaskID: t.ID, Status: t.State}, nil
	})
}

func (m *Work) CancelTask(_ context.Context, a r.Actor, id, key string) (w.Task, error) {
	if e := employee(a); e != nil {
		return w.Task{}, e
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	f := m.unit(a)
	return workReplay(f, a, "cancel/"+id, key, id, func() (w.Task, error) {
		t, ok := f.tasks[id]
		if !ok || t.Owner != a.ID {
			return w.Task{}, r.ErrNotFound
		}
		t = m.settle(f, t)
		if t.State != "QUEUED" {
			return w.Task{}, r.ErrConflict
		}
		t.State = "CANCELLED"
		t.UpdatedAt = m.now().UTC()
		f.tasks[id] = t
		appendTaskEvent(f, t, "CANCEL_REQUESTED", "取消请求已登记（模拟）", nil)
		appendTaskEvent(f, t, "STATE_CHANGED", "任务已取消（模拟）", nil)
		return t, nil
	})
}
func (m *Work) ContinueTask(_ context.Context, a r.Actor, id, key string, in w.TaskInput) (w.Task, error) {
	if e := requester(a); e != nil {
		return w.Task{}, e
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	f := m.unit(a)
	return workReplay(f, a, "continue/"+id, key, in, func() (w.Task, error) {
		t, ok := f.tasks[id]
		if !ok || t.Owner != a.ID {
			return w.Task{}, r.ErrNotFound
		}
		if _, locked := f.locked[id]; locked {
			// A v1 request cannot bypass the locked parent's v2 confirmation flow.
			return w.Task{}, r.ErrConflict
		}
		if m.settle(f, t).State != "SUCCEEDED" {
			return w.Task{}, r.ErrConflict
		}
		return newTask(m, f, a, in, id)
	})
}
func (m *Work) GetArtifact(_ context.Context, a r.Actor, id string) (w.Artifact, error) {
	if e := employee(a); e != nil {
		return w.Artifact{}, e
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	f := m.unit(a)
	t, ok := f.tasks[strings.TrimPrefix(id, "mock-artifact-")]
	if !ok || t.Owner != a.ID {
		return w.Artifact{}, r.ErrNotFound
	}
	t = m.settle(f, t)
	if t.State != "SUCCEEDED" || t.ArtifactID != id {
		return w.Artifact{}, r.ErrNotFound
	}
	return w.Artifact{ID: id, TaskID: t.ID, Name: "模拟任务成果.txt", Content: artifactContent(t), Mock: true}, nil
}
func cloneFlow(v w.Flow) w.Flow {
	v.Reviews = append([]w.Review(nil), v.Reviews...)
	v.History = append([]w.ReviewRound(nil), v.History...)
	for i := range v.History {
		v.History[i].Reviews = append([]w.Review(nil), v.History[i].Reviews...)
	}
	return v
}
func (m *Work) visible(a r.Actor, f w.Flow) bool {
	return f.Owner == a.ID || m.canDecide(a, f)
}
func (m *Work) ListFlows(_ context.Context, a r.Actor) ([]w.Flow, error) {
	if e := employee(a); e != nil {
		return nil, e
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []w.Flow{}
	for _, f := range sorted(m.unit(a).flows) {
		if m.visible(a, f) {
			out = append(out, cloneFlow(f))
		}
	}
	return out, nil
}
func (m *Work) GetFlow(_ context.Context, a r.Actor, id string) (w.Flow, error) {
	if e := employee(a); e != nil {
		return w.Flow{}, e
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.unit(a).flows[id]
	if !ok || !m.visible(a, v) {
		return w.Flow{}, r.ErrNotFound
	}
	return cloneFlow(v), nil
}
func ownerApproval() ([]w.Review, error) {
	id, e := r.NewID()
	if e != nil {
		return nil, e
	}
	// Preserve the demo's reviews array and route during migration; it holds one request, not one entry per person.
	return []w.Review{{ID: id, Group: "OWNER", State: "PENDING"}}, nil
}
func (m *Work) StartFlow(_ context.Context, a r.Actor, key string, in w.FlowInput) (w.Flow, error) {
	if e := requester(a); e != nil {
		return w.Flow{}, e
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	f := m.unit(a)
	v, e := workReplay(f, a, "flow", key, in, func() (w.Flow, error) {
		if in.TemplateID != template().ID || in.TemplateVersion != template().Version || !validMaterial(in.MaterialRef) || !text(in.Title, 240) {
			return w.Flow{}, r.ErrInvalid
		}
		id, e := r.NewID()
		if e != nil {
			return w.Flow{}, e
		}
		rs, e := ownerApproval()
		if e != nil {
			return w.Flow{}, e
		}
		v := w.Flow{ID: id, FlowInput: in, Owner: a.ID, ResourceID: DemoApprovalResource, State: "WAITING_REVIEW", MaterialVersion: 1, Reviews: rs}
		f.flows[id] = cloneFlow(v)
		return v, nil
	})
	return cloneFlow(v), e
}
func (m *Work) Resubmit(_ context.Context, a r.Actor, id, key string, in w.ResubmitInput) (w.Flow, error) {
	if e := requester(a); e != nil {
		return w.Flow{}, e
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	f := m.unit(a)
	v, e := workReplay(f, a, "resubmit/"+id, key, in, func() (w.Flow, error) {
		v, ok := f.flows[id]
		if !ok || v.Owner != a.ID {
			return w.Flow{}, r.ErrNotFound
		}
		if v.State != "RETURNED" || v.MaterialVersion != in.ExpectedVersion {
			return w.Flow{}, r.ErrConflict
		}
		if !validMaterial(in.MaterialRef) || in.MaterialRef == v.MaterialRef {
			return w.Flow{}, r.ErrInvalid
		}
		rs, e := ownerApproval()
		if e != nil {
			return w.Flow{}, e
		}
		v = cloneFlow(v)
		v.History = append(v.History, w.ReviewRound{MaterialRef: v.MaterialRef, MaterialVersion: v.MaterialVersion, Reviews: v.Reviews})
		v.MaterialRef = in.MaterialRef
		v.MaterialVersion++
		v.Reviews = rs
		v.State = "WAITING_REVIEW"
		f.flows[id] = cloneFlow(v)
		return v, nil
	})
	return cloneFlow(v), e
}
func (m *Work) ListTodos(_ context.Context, a r.Actor) ([]w.Todo, error) {
	if e := employee(a); e != nil {
		return nil, e
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []w.Todo{}
	if a.Role != "reviewer" {
		return out, nil
	}
	for _, v := range sorted(m.unit(a).flows) {
		if v.State != "WAITING_REVIEW" || !m.canDecide(a, v) {
			continue
		}
		for _, rev := range v.Reviews {
			if rev.State == "PENDING" {
				out = append(out, w.Todo{FlowID: v.ID, ReviewID: rev.ID, Title: v.Title, ResourceID: v.ResourceID, Group: rev.Group, MaterialVersion: v.MaterialVersion})
			}
		}
	}
	return out, nil
}
func findReview(f *workFixture, id string) (w.Flow, int, bool) {
	for _, v := range f.flows {
		for i, rev := range v.Reviews {
			if rev.ID == id {
				return v, i, true
			}
		}
		for _, round := range v.History {
			for _, rev := range round.Reviews {
				if rev.ID == id {
					return v, -1, true
				}
			}
		}
	}
	return w.Flow{}, -1, false
}

func (m *Work) OwnsReview(_ context.Context, a r.Actor, id string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	f := m.scopes[a.Scope]
	if f == nil {
		return false, nil
	}
	_, _, ok := findReview(f, id)
	return ok, nil
}

func (m *Work) DecideReview(_ context.Context, a r.Actor, id, key string, in w.Decision) (w.Flow, error) {
	if e := a.Require("reviewer"); e != nil {
		return w.Flow{}, e
	}
	if (in.Action != "APPROVE" && in.Action != "RETURN") || in.MaterialVersion < 1 || len(in.Reason) > 600 || (in.Action == "RETURN" && strings.TrimSpace(in.Reason) == "") {
		return w.Flow{}, r.ErrInvalid
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	f := m.unit(a)
	current, i, found := findReview(f, id)
	if !found {
		return w.Flow{}, r.ErrNotFound
	}
	if !m.canDecide(a, current) {
		return w.Flow{}, r.ErrForbidden
	}
	v, e := workReplay(f, a, "review/"+id, key, in, func() (w.Flow, error) {
		v := current
		if i < 0 || v.State != "WAITING_REVIEW" || v.MaterialVersion != in.MaterialVersion || v.Reviews[i].State != "PENDING" {
			return w.Flow{}, r.ErrConflict
		}
		v = cloneFlow(v)
		v.Reviews[i].Reason = in.Reason
		if in.Action == "RETURN" {
			v.Reviews[i].State = "RETURNED"
			v.State = "RETURNED"
		} else {
			// The same lock guards the pending check, approval and simulated acceptance.
			dispatch, e := r.NewID()
			if e != nil {
				return w.Flow{}, e
			}
			v.Reviews[i].State = "APPROVED"
			v.DispatchID = dispatch
			v.State = "APPROVED"
			f.accepted[dispatch] = "mock-receipt-" + dispatch
			v.DispatchState = "RECONCILING"
			if !m.loseDispatchResponse {
				v.DispatchState = "DISPATCHED"
				v.DispatchReceipt = f.accepted[dispatch]
			}
		}
		f.flows[v.ID] = cloneFlow(v)
		return v, nil
	})
	return cloneFlow(v), e
}

// ReconcileDispatch only reads the receipt of the existing operation; it cannot submit work.
func (m *Work) ReconcileDispatch(_ context.Context, a r.Actor, id, operation, key string) (w.Flow, error) {
	if e := requester(a); e != nil {
		return w.Flow{}, e
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	f := m.unit(a)
	v, ok := f.flows[id]
	if !ok || v.Owner != a.ID {
		return w.Flow{}, r.ErrNotFound
	}
	if operation == "" || v.DispatchID != operation || v.State != "APPROVED" {
		return w.Flow{}, r.ErrConflict
	}
	out, e := workReplay(f, a, "reconcile-dispatch/"+id, key, operation, func() (w.Flow, error) {
		if receipt := f.accepted[operation]; receipt != "" {
			v.DispatchState, v.DispatchReceipt = "DISPATCHED", receipt
			f.flows[id] = cloneFlow(v)
		}
		return cloneFlow(v), nil
	})
	return cloneFlow(out), e
}

var (
	_ w.Tasks     = (*Work)(nil)
	_ w.Templates = (*Work)(nil)
	_ w.Workflows = (*Work)(nil)
	_ w.Reviews   = (*Work)(nil)
)
