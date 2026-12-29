package httpapi

import (
	w "control-plane-api/internal/application/work"
	r "control-plane-api/internal/domain/resource"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

var taskIDPattern = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,128}$`)

var taskDigestPattern = regexp.MustCompile(`^sha256:[a-f0-9]{64}$`)
var taskKeyPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)

func validTaskRef(ref w.VersionRef) bool {
	return taskIDPattern.MatchString(ref.ID) && taskIDPattern.MatchString(ref.VersionID) && taskDigestPattern.MatchString(ref.Digest)
}

func validateTaskDraft(d w.TaskDraft) error {
	in := d.Input
	if in.MaterialRefs == nil || in.RuntimeResources == nil || missing(in.Kind, in.Instruction, in.ExecutionMode, in.RuntimeConfigRef.ID, in.RuntimeConfigRef.VersionID, in.RuntimeConfigRef.Digest) {
		return errMissingParameter
	}
	if in.Kind == "REQUIREMENT" && in.ProjectRef == nil {
		return errMissingParameter
	}
	if (in.Kind != "OPEN_TASK" && in.Kind != "REQUIREMENT") || (in.ProjectRef != nil && !taskIDPattern.MatchString(*in.ProjectRef)) ||
		(in.ExecutionMode != "LOCAL" && in.ExecutionMode != "BACKGROUND") || !utf8.ValidString(in.Instruction) || utf8.RuneCountInString(in.Instruction) > 4096 || !validTaskRef(in.RuntimeConfigRef) {
		return errInvalidParameter
	}
	checkRefs := func(refs []w.VersionRef) bool {
		if refs == nil || len(refs) > 100 {
			return false
		}
		for _, ref := range refs {
			if !validTaskRef(ref) {
				return false
			}
		}
		return true
	}
	if !checkRefs(in.MaterialRefs) || len(in.RuntimeResources) > 100 {
		return errInvalidParameter
	}
	if d.Continuation != nil && (!taskIDPattern.MatchString(d.Continuation.ParentTaskID) || !checkRefs(d.Continuation.ArtifactRefs)) {
		return errInvalidParameter
	}
	seen := make(map[string]bool)
	for _, resource := range in.RuntimeResources {
		if !validTaskRef(resource.ResourceRef) || seen[resource.ResourceRef.ID] || resource.ToolKeys == nil {
			return errInvalidParameter
		}
		seen[resource.ResourceRef.ID] = true
		switch resource.Kind {
		case "MCP":
			if len(resource.ToolKeys) < 1 || len(resource.ToolKeys) > 100 {
				return errInvalidParameter
			}
		case "SKILL", "PLUGIN":
			if len(resource.ToolKeys) != 0 {
				return errInvalidParameter
			}
		default:
			return errInvalidParameter
		}
		tools := make(map[string]bool)
		for _, tool := range resource.ToolKeys {
			if !taskIDPattern.MatchString(tool) || tools[tool] {
				return errInvalidParameter
			}
			tools[tool] = true
		}
	}
	return nil
}

func confirmedTaskPreview(tasks w.ConfirmedTasks) action {
	return withBody(200, false, func(q *http.Request, a r.Actor, _ string, in struct {
		Input        *w.ConfirmedInput `json:"input"`
		Continuation *w.Continuation   `json:"continuation"`
	}) (w.ConfirmedPreview, error) {
		if in.Input == nil {
			return w.ConfirmedPreview{}, errMissingParameter
		}
		draft := w.TaskDraft{Input: *in.Input, Continuation: in.Continuation}
		if err := validateTaskDraft(draft); err != nil {
			return w.ConfirmedPreview{}, err
		}
		if tasks == nil {
			return w.ConfirmedPreview{}, r.ErrDependencyUnavailable
		}
		return tasks.PreviewConfirmedTask(q.Context(), a, draft)
	})
}

type confirmedSubmission struct {
	Input         *w.ConfirmedInput `json:"input"`
	PreviewDigest string            `json:"preview_digest"`
}

func confirmedTaskSubmit(tasks w.ConfirmedTasks, continuation bool) action {
	submit := func(q *http.Request, a r.Actor, key string, in *confirmedSubmission, next *w.Continuation) (w.TaskReceipt, error) {
		if !taskKeyPattern.MatchString(key) {
			return w.TaskReceipt{}, errInvalidParameter
		}
		if in == nil || in.Input == nil || strings.TrimSpace(in.PreviewDigest) == "" {
			return w.TaskReceipt{}, errMissingParameter
		}
		if !taskDigestPattern.MatchString(in.PreviewDigest) {
			return w.TaskReceipt{}, errInvalidParameter
		}
		draft := w.TaskDraft{Input: *in.Input, Continuation: next}
		if err := validateTaskDraft(draft); err != nil {
			return w.TaskReceipt{}, err
		}
		if tasks == nil {
			return w.TaskReceipt{}, r.ErrDependencyUnavailable
		}
		return tasks.SubmitConfirmedTask(q.Context(), a, key, draft, in.PreviewDigest)
	}
	if continuation {
		return command(202, func(q *http.Request, a r.Actor, key string, in struct {
			Submission   *confirmedSubmission `json:"submission"`
			ArtifactRefs []w.VersionRef       `json:"artifact_refs"`
		}) (w.TaskReceipt, error) {
			if in.ArtifactRefs == nil {
				return w.TaskReceipt{}, errMissingParameter
			}
			return submit(q, a, key, in.Submission, &w.Continuation{ParentTaskID: q.PathValue("task_id"), ArtifactRefs: in.ArtifactRefs})
		})
	}
	return command(202, func(q *http.Request, a r.Actor, key string, in struct {
		Submission *confirmedSubmission `json:"submission"`
	}) (w.TaskReceipt, error) {
		return submit(q, a, key, in.Submission, nil)
	})
}

func taskSnapshot(tasks w.Tasks) action {
	return read(func(q *http.Request, a r.Actor) (w.TaskSnapshot, error) {
		id := q.PathValue("task_id")
		if !taskIDPattern.MatchString(id) {
			return w.TaskSnapshot{}, errInvalidParameter
		}
		if tasks == nil {
			return w.TaskSnapshot{}, r.ErrDependencyUnavailable
		}
		return tasks.GetTaskSnapshot(q.Context(), a, id)
	})
}

func eventQuery(raw string) (w.TaskEventQuery, error) {
	out := w.TaskEventQuery{Limit: 50}
	q, err := url.ParseQuery(raw)
	if err != nil || (q.Has("cursor") && q.Has("after_sequence")) {
		return out, errInvalidParameter
	}
	for name, values := range q {
		if len(values) != 1 || values[0] == "" {
			return out, errInvalidParameter
		}
		value := values[0]
		switch name {
		case "cursor":
			if len(value) > 2048 {
				return out, errInvalidParameter
			}
			out.Cursor = value
		case "after_sequence":
			n, err := strconv.ParseUint(value, 10, 64)
			if err != nil || n > w.MaxTaskSequence {
				return out, errInvalidParameter
			}
			out.AfterSequence = &n
		case "limit":
			n, err := strconv.ParseUint(value, 10, 8)
			if err != nil || n < 1 || n > 100 {
				return out, errInvalidParameter
			}
			out.Limit = int(n)
		default:
			return out, errInvalidParameter
		}
	}
	return out, nil
}

func taskEvents(tasks w.Tasks) action {
	return read(func(q *http.Request, a r.Actor) (w.TaskEventPage, error) {
		id := q.PathValue("task_id")
		if !taskIDPattern.MatchString(id) {
			return w.TaskEventPage{}, errInvalidParameter
		}
		params, err := eventQuery(q.URL.RawQuery)
		if err != nil {
			return w.TaskEventPage{}, err
		}
		if tasks == nil {
			return w.TaskEventPage{}, r.ErrDependencyUnavailable
		}
		page, err := tasks.ListTaskEvents(q.Context(), a, id, params)
		if errors.Is(err, r.ErrInvalid) {
			return w.TaskEventPage{}, errInvalidParameter
		}
		return page, err
	})
}

// Register explicit business routes; no arbitrary URL or downstream proxy.
func registerWork(add func(string, action), s w.Services) {
	add("GET /api/v1/environment", func(out http.ResponseWriter, _ *http.Request, a r.Actor) error {
		write(out, 200, map[string]string{"environment_ref": a.Scope.Environment, "mode": "local-mock", "contract_version": "dev-v1"})
		return nil
	})
	add("GET /api/v1/workspace-links", read(func(q *http.Request, a r.Actor) (w.WorkspaceLink, error) {
		if e := a.Require("owner"); e != nil {
			return w.WorkspaceLink{}, e
		}
		if missing(q.URL.Query().Get("kind")) {
			return w.WorkspaceLink{}, errMissingParameter
		}
		if q.URL.Query().Get("kind") != "DIFY_STUDIO" {
			return w.WorkspaceLink{}, errInvalidParameter
		}
		link := w.WorkspaceLink{Kind: "DIFY_STUDIO", State: "UNCONFIGURED"}
		if s.StudioURL != "" {
			link.State = "CONFIGURED"
			link.URL = s.StudioURL
		}
		return link, nil
	}))
	add("GET /api/v1/task-materials", read(func(q *http.Request, a r.Actor) ([]w.Material, error) { return s.Tasks.Materials(q.Context(), a) }))
	add("GET /api/v1/tasks", read(func(q *http.Request, a r.Actor) ([]w.Task, error) { return s.Tasks.ListTasks(q.Context(), a) }))
	add("GET /api/v1/tasks/{id}", read(func(q *http.Request, a r.Actor) (w.Task, error) {
		return s.Tasks.GetTask(q.Context(), a, q.PathValue("id"))
	}))
	add("POST /api/v1/task-drafts/preview", withBody(200, false, func(q *http.Request, a r.Actor, _ string, in w.TaskInput) (w.TaskPreview, error) {
		if missing(in.Instruction, in.MaterialRef) {
			return w.TaskPreview{}, errMissingParameter
		}
		return s.Tasks.PreviewTask(q.Context(), a, in)
	}))
	add("POST /api/v1/tasks", command(202, func(q *http.Request, a r.Actor, key string, in w.TaskInput) (w.Task, error) {
		if missing(in.Instruction, in.MaterialRef) {
			return w.Task{}, errMissingParameter
		}
		return s.Tasks.StartTask(q.Context(), a, key, in)
	}))
	add("POST /api/v1/tasks/{id}/cancellations", command(200, func(q *http.Request, a r.Actor, key string, _ struct{}) (w.Task, error) {
		return s.Tasks.CancelTask(q.Context(), a, q.PathValue("id"), key)
	}))
	add("POST /api/v1/tasks/{id}/continuations", command(202, func(q *http.Request, a r.Actor, key string, in w.TaskInput) (w.Task, error) {
		return s.Tasks.ContinueTask(q.Context(), a, q.PathValue("id"), key, in)
	}))
	add("GET /api/v1/artifacts/{id}", read(func(q *http.Request, a r.Actor) (w.Artifact, error) {
		return s.Tasks.GetArtifact(q.Context(), a, q.PathValue("id"))
	}))
	add("GET /api/v1/workflow-templates", read(func(q *http.Request, a r.Actor) ([]w.Template, error) {
		return s.Templates.ListTemplates(q.Context(), a)
	}))
	add("POST /api/v1/workflow-templates/recommendations", withBody(200, false, func(q *http.Request, a r.Actor, _ string, in struct {
		Intent string `json:"intent"`
	}) ([]w.Template, error) {
		return s.Templates.Recommend(q.Context(), a, in.Intent)
	}))
	add("GET /api/v1/workflow-instances", read(func(q *http.Request, a r.Actor) ([]w.Flow, error) { return s.Workflows.ListFlows(q.Context(), a) }))
	add("GET /api/v1/workflow-instances/{id}", read(func(q *http.Request, a r.Actor) (w.Flow, error) {
		return s.Workflows.GetFlow(q.Context(), a, q.PathValue("id"))
	}))
	add("POST /api/v1/workflow-instances", command(201, func(q *http.Request, a r.Actor, key string, in w.FlowInput) (w.Flow, error) {
		return s.Workflows.StartFlow(q.Context(), a, key, in)
	}))
	add("POST /api/v1/workflow-instances/{id}/resubmissions", command(200, func(q *http.Request, a r.Actor, key string, in w.ResubmitInput) (w.Flow, error) {
		return s.Workflows.Resubmit(q.Context(), a, q.PathValue("id"), key, in)
	}))
	add("POST /api/v1/workflow-instances/{id}/dispatch-reconciliations", command(200, func(q *http.Request, a r.Actor, key string, in struct {
		OperationID string `json:"operation_id"`
	}) (w.Flow, error) {
		return s.Workflows.ReconcileDispatch(q.Context(), a, q.PathValue("id"), in.OperationID, key)
	}))
	add("GET /api/v1/todos", read(func(q *http.Request, a r.Actor) ([]w.Todo, error) { return s.Reviews.ListTodos(q.Context(), a) }))
}
