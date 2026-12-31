package demo

import (
	"context"
	"errors"
	"testing"
	"time"

	w "github.com/dashu-ai-lab/dashu-control-panel/internal/application/work"
	r "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
)

func TestMockTaskCancellationAccessAndContinuation(t *testing.T) {
	ctx := context.Background()
	m := NewWork(nil)
	now := time.Unix(0, 0)
	m.now = func() time.Time { return now }
	a := r.Actor{ID: "employee", Role: "employee", Scope: r.Scope{Tenant: "company", Team: "team", Environment: "test"}}
	other := a
	other.ID = "employee2"
	in := w.TaskInput{Instruction: "summarize", MaterialRef: "demo-material-1"}
	rejected := in
	rejected.MaterialRef = "private-file"
	if _, e := m.StartTask(ctx, a, "bad", rejected); !errors.Is(e, r.ErrInvalid) {
		t.Fatalf("unknown material not rejected: %v", e)
	}
	task, e := m.StartTask(ctx, a, "create", in)
	if e != nil || task.State != "QUEUED" {
		t.Fatalf("start %+v %v", task, e)
	}
	duplicate, e := m.StartTask(ctx, a, "create", in)
	if e != nil || duplicate.ID != task.ID {
		t.Fatal("duplicate task")
	}
	if _, e := m.GetTask(ctx, other, task.ID); !errors.Is(e, r.ErrNotFound) {
		t.Fatal("other employee read task")
	}
	if _, e := m.CancelTask(ctx, other, task.ID, "cancel"); !errors.Is(e, r.ErrNotFound) {
		t.Fatal("other employee cancelled task")
	}
	if _, e := m.GetArtifact(ctx, a, "mock-artifact-"+task.ID); !errors.Is(e, r.ErrNotFound) {
		t.Fatal("early artifact returned")
	}
	cancelled, e := m.CancelTask(ctx, a, task.ID, "cancel")
	if e != nil || cancelled.State != "CANCELLED" {
		t.Fatal("cancel failed", e)
	}
	now = now.Add(time.Minute)
	fetched, e := m.GetTask(ctx, a, task.ID)
	if e != nil || fetched.State != "CANCELLED" || fetched.ArtifactID != "" {
		t.Fatal("cancelled task became success")
	}
	next, e := m.StartTask(ctx, a, "create-2", in)
	if e != nil {
		t.Fatal(e)
	}
	now = now.Add(time.Minute)
	next, e = m.GetTask(ctx, a, next.ID)
	if e != nil || next.State != "SUCCEEDED" || next.ArtifactID == "" {
		t.Fatal("mock task did not complete")
	}
	if _, e := m.GetArtifact(ctx, other, next.ArtifactID); !errors.Is(e, r.ErrNotFound) {
		t.Fatal("other employee read artifact")
	}
	art, e := m.GetArtifact(ctx, a, next.ArtifactID)
	if e != nil || !art.Mock || art.TaskID != next.ID {
		t.Fatal("mock artifact not attributable")
	}
	child, e := m.ContinueTask(ctx, a, next.ID, "continue", w.TaskInput{Instruction: "revise", MaterialRef: in.MaterialRef})
	if e != nil || child.ParentID != next.ID || child.ID == next.ID {
		t.Fatal("continuation did not create new linked task")
	}
}

func TestMockTaskSnapshotAndCursorRecovery(t *testing.T) {
	ctx := context.Background()
	m := NewWork(nil)
	now := time.Unix(0, 0)
	m.now = func() time.Time { return now }
	a := r.Actor{ID: "employee", Role: "employee", Scope: r.Scope{Tenant: "company", Team: "team", Environment: "test"}}
	in := w.TaskInput{Instruction: "summarize", MaterialRef: "demo-material-1"}
	task, err := m.StartTask(ctx, a, "create", in)
	if err != nil {
		t.Fatal(err)
	}
	second, err := m.StartTask(ctx, a, "second", in)
	if err != nil {
		t.Fatal(err)
	}
	before, err := m.GetTaskSnapshot(ctx, a, task.ID)
	if err != nil || before.SnapshotSequence != 1 {
		t.Fatalf("initial snapshot: %+v %v", before, err)
	}
	now = now.Add(3 * time.Second)
	page, err := m.ListTaskEvents(ctx, a, task.ID, w.TaskEventQuery{AfterSequence: &before.SnapshotSequence, Limit: 1})
	if err != nil || len(page.Items) != 1 || page.Items[0].Type != "ARTIFACT_READY" || page.Items[0].ArtifactRef == nil || page.NextCursor == nil {
		t.Fatalf("expected artifact event after snapshot: %+v %v", page, err)
	}
	ref := *page.Items[0].ArtifactRef
	artifact, err := m.GetArtifact(ctx, a, ref.ID)
	if err != nil || ref != fixtureRef(artifact.ID, artifact.Content) {
		t.Fatalf("artifact reference differs: %+v %v", ref, err)
	}
	q := w.TaskEventQuery{Cursor: *page.NextCursor, Limit: 50}
	if _, err := m.ListTaskEvents(ctx, a, second.ID, q); !errors.Is(err, r.ErrInvalid) {
		t.Fatalf("cursor crossed task: %v", err)
	}
	a2 := a
	a2.Scope.Tenant = "other-company"
	if _, err := m.ListTaskEvents(ctx, a2, task.ID, q); !errors.Is(err, r.ErrNotFound) {
		t.Fatalf("cursor crossed tenant: %v", err)
	}
	now = now.Add(10 * time.Minute)
	if _, err := m.ListTaskEvents(ctx, a, task.ID, q); !errors.Is(err, r.ErrInvalid) {
		t.Fatalf("expired cursor accepted: %v", err)
	}
	after, err := m.GetTaskSnapshot(ctx, a, task.ID)
	if err != nil || after.Status != "SUCCEEDED" || after.SnapshotSequence != 3 || len(after.ArtifactRefs) != 1 || after.ArtifactRefs[0] != ref {
		t.Fatalf("invalid recovery snapshot: %+v %v", after, err)
	}
	page, err = m.ListTaskEvents(ctx, a, task.ID, w.TaskEventQuery{AfterSequence: &after.SnapshotSequence, Limit: 50})
	if err != nil || page.Items == nil || len(page.Items) != 0 || page.NextCursor != nil {
		t.Fatalf("expected no duplicates: %+v %v", page, err)
	}
	if _, err = NewWork(nil).GetTaskSnapshot(ctx, a, task.ID); !errors.Is(err, r.ErrNotFound) {
		t.Fatalf("mock incorrectly claims durable history: %v", err)
	}
}

func TestConfirmedAdmissionReplayExpirationAndContinuation(t *testing.T) {
	ctx := context.Background()
	m := NewWork(nil)
	now := time.Unix(0, 0)
	m.now = func() time.Time { return now }
	a := r.Actor{ID: "employee", Role: "employee", Scope: r.Scope{Tenant: "company", Team: "team", Environment: "test"}}
	material := materials()[0]
	in := w.ConfirmedInput{Kind: "OPEN_TASK", Instruction: "summarize", ExecutionMode: "BACKGROUND", RuntimeConfigRef: DemoModelRef("demo-model-a"), MaterialRefs: []w.VersionRef{fixtureRef(material.ID, material.Name)},
		RuntimeResources: []w.RuntimeSelection{{Kind: "MCP", ResourceRef: fixtureRef("demo-mcp", "mock runtime resource demo-mcp"), ToolKeys: []string{"search"}}}}
	draft := w.TaskDraft{Input: in}
	preview, err := m.PreviewConfirmedTask(ctx, a, draft)
	if err != nil || preview.EffectiveRuntimeConfigRef == nil || preview.ExpiresAt != now.UTC().Add(confirmedPreviewTTL) {
		t.Fatalf("preview: %+v %v", preview, err)
	}
	changed := draft
	changed.Input.RuntimeResources = []w.RuntimeSelection{{Kind: "MCP", ResourceRef: in.RuntimeResources[0].ResourceRef, ToolKeys: []string{"export"}}}
	if _, err := m.PreviewConfirmedTask(ctx, a, changed); !errors.Is(err, r.ErrForbidden) {
		t.Fatalf("unapproved tool selection: %v", err)
	}
	if _, err := m.SubmitConfirmedTask(ctx, a, "confirmed-original", changed, preview.PreviewDigest); !errors.Is(err, r.ErrConflict) {
		t.Fatalf("changed tools reused confirmation: %v", err)
	}

	// The fixture uses one critical section for admission and its original receipt.
	type result struct {
		receipt w.TaskReceipt
		err     error
	}
	results := make(chan result, 12)
	for i := 0; i < cap(results); i++ {
		go func() {
			receipt, err := m.SubmitConfirmedTask(ctx, a, "confirmed-original", draft, preview.PreviewDigest)
			results <- result{receipt, err}
		}()
	}
	var parent w.TaskReceipt
	for i := 0; i < cap(results); i++ {
		v := <-results
		if v.err != nil || v.receipt.TaskID == "" || (i > 0 && v.receipt != parent) {
			t.Fatalf("admission replay: %+v", v)
		}
		parent = v.receipt
	}
	var count, _ = m.ListTasks(ctx, a)
	if len(count) != 1 {
		t.Fatal("duplicate task admitted")
	}
	now = now.Add(confirmedPreviewTTL)
	if _, err := m.SubmitConfirmedTask(ctx, a, "unseen-after-expiry", draft, preview.PreviewDigest); !errors.Is(err, r.ErrConflict) {
		t.Fatalf("expired first admission: %v", err)
	}
	if got, err := m.SubmitConfirmedTask(ctx, a, "confirmed-original", draft, preview.PreviewDigest); err != nil || got != parent {
		t.Fatalf("expired replay lost original receipt: %+v %v", got, err)
	}
	if _, err := m.SubmitConfirmedTask(ctx, a, "confirmed-original", draft, testDigest("another-confirmation")); !errors.Is(err, r.ErrIdempotency) {
		t.Fatalf("same key different confirmation: %v", err)
	}
	revoked := a
	revoked.Role = "reviewer"
	if _, err := m.SubmitConfirmedTask(ctx, revoked, "confirmed-original", draft, preview.PreviewDigest); !errors.Is(err, r.ErrForbidden) {
		t.Fatalf("replay bypassed role: %v", err)
	}

	parentView, err := m.GetTaskSnapshot(ctx, a, parent.TaskID)
	if err != nil || len(parentView.ArtifactRefs) != 1 || parentView.RuntimeConfigRef == nil || *parentView.RuntimeConfigRef != *preview.EffectiveRuntimeConfigRef || parentView.ExecutionMode != "BACKGROUND" {
		t.Fatalf("parent lock: %+v %v", parentView, err)
	}
	if _, err := m.ContinueTask(ctx, a, parent.TaskID, "legacy-continue", w.TaskInput{Instruction: "revise", MaterialRef: material.ID}); !errors.Is(err, r.ErrConflict) {
		t.Fatalf("legacy continued v2 task: %v", err)
	}
	next := draft
	next.Input.RuntimeConfigRef = DemoModelRef("demo-model-b")
	next.Continuation = &w.Continuation{ParentTaskID: parent.TaskID, ArtifactRefs: parentView.ArtifactRefs}
	owner2 := a
	owner2.ID = "employee2"
	if _, err := m.PreviewConfirmedTask(ctx, owner2, next); !errors.Is(err, r.ErrNotFound) {
		t.Fatalf("foreign parent visible: %v", err)
	}
	nextPreview, err := m.PreviewConfirmedTask(ctx, a, next)
	if err != nil || nextPreview.EffectiveRuntimeConfigRef == nil {
		t.Fatalf("continuation preview: %+v %v", nextPreview, err)
	}
	changed = next
	copied := *next.Continuation
	copied.ArtifactRefs = append([]w.VersionRef{}, copied.ArtifactRefs...)
	copied.ArtifactRefs[0].VersionID = "stale-version"
	changed.Continuation = &copied
	if _, err := m.SubmitConfirmedTask(ctx, a, "confirmed-continue", changed, nextPreview.PreviewDigest); !errors.Is(err, r.ErrConflict) {
		t.Fatalf("changed artifact accepted: %v", err)
	}
	child, err := m.SubmitConfirmedTask(ctx, a, "confirmed-continue", next, nextPreview.PreviewDigest)
	if err != nil || child.TaskID == parent.TaskID {
		t.Fatalf("continuation admission: %+v %v", child, err)
	}
	childView, err := m.GetTaskSnapshot(ctx, a, child.TaskID)
	if err != nil || childView.RuntimeConfigRef == nil || *childView.RuntimeConfigRef != *nextPreview.EffectiveRuntimeConfigRef || *childView.RuntimeConfigRef == *parentView.RuntimeConfigRef {
		t.Fatalf("continuation lock: %+v %v", childView, err)
	}
	still, err := m.GetTaskSnapshot(ctx, a, parent.TaskID)
	if err != nil || still.RuntimeConfigRef == nil || *still.RuntimeConfigRef != *parentView.RuntimeConfigRef {
		t.Fatalf("parent lock changed: %+v %v", still, err)
	}
}

func TestResourceApprovalWithNoOwnerOrOneOwner(t *testing.T) {
	ctx := context.Background()
	scope := r.Scope{Tenant: "company", Team: "team", Environment: "test"}
	requester := r.Actor{ID: "employee", Role: "employee", Scope: scope}
	approver := r.Actor{ID: "owner-reviewer", Role: "reviewer", Scope: scope}
	input := w.FlowInput{TemplateID: template().ID, TemplateVersion: template().Version, MaterialRef: "demo-material-1", Title: "资源申请"}
	for _, c := range []struct {
		name   string
		owners []string
	}{
		{"no-owner", nil},
		{"one-owner", []string{approver.ID}},
	} {
		t.Run(c.name, func(t *testing.T) {
			m := NewWork(map[string][]string{DemoApprovalResource: c.owners})
			pending, err := m.StartFlow(ctx, requester, "start", input)
			if err != nil || pending.State != "WAITING_REVIEW" || len(pending.Reviews) != 1 || pending.DispatchID != "" {
				t.Fatalf("submission must be waiting without a dispatch: %+v %v", pending, err)
			}
			out, err := m.DecideReview(ctx, approver, pending.Reviews[0].ID, "approve", w.Decision{Action: "APPROVE", MaterialVersion: 1})
			if len(c.owners) == 0 {
				if !errors.Is(err, r.ErrForbidden) || len(m.scopes[scope].accepted) != 0 {
					t.Fatalf("unassigned reviewer must not approve or dispatch: %+v %v", out, err)
				}
				return
			}
			if err != nil || out.State != "APPROVED" || out.DispatchState != "DISPATCHED" || out.DispatchID == "" || len(m.scopes[scope].accepted) != 1 {
				t.Fatalf("single owner must approve and dispatch exactly once: %+v %v", out, err)
			}
		})
	}
}
