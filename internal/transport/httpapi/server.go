package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"net/url"
	"reflect"
	"sort"
	"strings"
	"time"

	p "github.com/dashu-ai-lab/dashu-control-panel/internal/application/panel"
	work "github.com/dashu-ai-lab/dashu-control-panel/internal/application/work"
	r "github.com/dashu-ai-lab/dashu-control-panel/internal/domain/resource"
	"github.com/dashu-ai-lab/dashu-control-panel/internal/platform/specconst"
)

type Authenticator interface {
	Authenticate(*http.Request) (r.Actor, error)
}
type action func(http.ResponseWriter, *http.Request, r.Actor) error

// New only receives business interfaces. No database or cross-domain transaction is available here.
func New(c p.Catalog, a p.Approvals, d p.Delivery, auth Authenticator, employee ...work.Services) http.Handler {
	return NewWithEnvironment(c, a, d, auth, Environment{}, employee...)
}

// Environment contains only trusted, public pre-sign-in metadata.
type Environment struct {
	Ref         string   `json:"environment_ref"`
	Issuer      string   `json:"issuer"`
	Audience    string   `json:"audience"`
	APIVersions []string `json:"api_versions"`
}

func NewWithEnvironment(c p.Catalog, a p.Approvals, d p.Delivery, auth Authenticator, environment Environment, employee ...work.Services) http.Handler {
	m := http.NewServeMux()
	environment.APIVersions = append([]string(nil), environment.APIVersions...)
	methods := map[string]bool{}
	handle := func(route string, handler http.HandlerFunc) {
		method, _, _ := strings.Cut(route, " ")
		methods[method] = true
		if method == http.MethodGet {
			methods[http.MethodHead] = true
		}
		m.HandleFunc(route, handler)
	}
	handle("GET /api/v2/environment", withRequest(nil, true, func(w http.ResponseWriter, _ *http.Request, _ r.Actor) error {
		if missing(environment.Ref, environment.Issuer, environment.Audience) || len(environment.APIVersions) == 0 {
			return r.ErrDependencyUnavailable
		}
		write(w, http.StatusOK, environment)
		return nil
	}))
	m.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		write(w, 200, map[string]string{"status": "ok", "mode": "local-mock"})
	})
	// 正式目录只注册 /api/v2；不保留 v1 别名、双轨映射或自动改写。
	add := func(route string, fn action) {
		handle(route, wrap(auth, fn))
	}
	add("GET /api/v2/me", func(w http.ResponseWriter, _ *http.Request, actor r.Actor) error {
		write(w, http.StatusOK, actor)
		return nil
	})
	add("GET /api/v2/resources", read(func(q *http.Request, actor r.Actor) ([]p.Resource,
		error) {
		return c.ListResources(q.Context(), actor)
	}))
	add("POST /api/v2/resources", command(http.StatusCreated, func(q *http.Request, actor r.Actor,
		key string, in p.ResourceInput) (p.Resource, error) {
		if strings.TrimSpace(in.Kind) == "" || strings.TrimSpace(in.Name) == "" || strings.TrimSpace(in.Description) == "" {
			return p.Resource{}, errMissingParameter
		}
		return c.Register(q.Context(), actor, key, in)
	}))
	add("GET /api/v2/delivery-bindings", read(func(q *http.Request, actor r.Actor) ([]p.Binding,
		error) {
		return d.ListBindings(q.Context(), actor)
	}))
	add("POST /api/v2/delivery-bindings", command(http.StatusCreated, func(q *http.Request, actor r.Actor,
		key string, in struct {
			ResourceID  string          `json:"resource_id"`
			Environment string          `json:"environment_ref"`
			Lane        json.RawMessage `json:"lane_key"`
		}) (p.Binding, error) {
		var lane *string
		if len(in.Lane) != 0 && json.Unmarshal(in.Lane, &lane) != nil {
			return p.Binding{}, errInvalidFormat
		}
		// The v2 default applies only to an omitted field, never null or blank.
		if strings.HasPrefix(q.URL.Path, "/api/v2/") {
			if len(in.Lane) == 0 {
				defaultLane := "default"
				lane = &defaultLane
			} else if lane == nil || strings.TrimSpace(*lane) == "" || len(strings.TrimSpace(*lane)) > 40 {
				return p.Binding{}, errInvalidParameter
			}
		}
		if lane == nil || missing(in.ResourceID, in.Environment, *lane) {
			return p.Binding{}, errMissingParameter
		}
		return d.Bind(q.Context(), actor, key, p.BindingInput{ResourceID: in.ResourceID, Environment: in.Environment, Lane: *lane})
	}))
	add("POST /api/v2/delivery-bindings/{id}/plans/preview", withBody(http.StatusOK, false,
		func(q *http.Request, actor r.Actor, _ string, in p.PlanInput) (p.Plan, error) {
			if missing(in.Revision) {
				return p.Plan{}, errMissingParameter
			}
			return d.Preview(q.Context(), actor, q.PathValue("id"), in)
		}))
	add("POST /api/v2/delivery-bindings/{id}/submissions", command(http.StatusCreated, func(q *http.Request,
		actor r.Actor, key string, in p.PlanInput) (p.Approval, error) {
		if missing(in.Revision) {
			return p.Approval{}, errMissingParameter
		}
		return d.Submit(q.Context(), actor, q.PathValue("id"), key, in)
	}))
	add("GET /api/v2/approvals", read(func(q *http.Request, actor r.Actor) ([]p.Approval,
		error) {
		return a.ListApprovals(q.Context(), actor)
	}))
	// Only the local demo has separate approval fixtures. Production must route via
	// the authoritative approval domain; neither branch infers ownership from an ID.
	add("POST /api/v2/approvals/{id}/decisions", command(http.StatusOK, func(q *http.Request, actor r.Actor,
		key string, in work.Decision) (any, error) {
		if missing(in.Action) {
			return nil, errMissingParameter
		}
		if in.Action != "APPROVE" && in.Action != "RETURN" {
			return nil, errInvalidParameter
		}
		if strings.HasPrefix(q.URL.Path, "/api/v2/") && in.Action == "RETURN" && missing(in.Reason) {
			return nil, errMissingParameter
		}
		id := q.PathValue("id")
		if len(employee) > 0 && employee[0].Reviews != nil {
			reviews := employee[0].Reviews
			owned, err := reviews.OwnsReview(q.Context(), actor, id)
			if err != nil {
				return nil, err
			}
			if owned {
				return reviews.DecideReview(q.Context(), actor, id, key, in)
			}
		}
		if in.MaterialVersion != 0 {
			// This demo field is only accepted on workflow decisions. Do not
			// disclose whether an unmatched workflow ID exists in another scope.
			return nil, r.ErrNotFound
		}
		return a.Decide(q.Context(), actor, id, key, p.Decision{Action: in.Action, Reason: in.Reason})
	}))
	add("POST /api/v2/approvals/{id}/withdrawals", command(http.StatusOK, func(q *http.Request,
		actor r.Actor, key string, _ struct{}) (p.Approval, error) {
		return a.Withdraw(q.Context(), actor, q.PathValue("id"), key)
	}))
	add("GET /api/v2/operations", read(func(q *http.Request, actor r.Actor) ([]p.Operation, error) {
		return d.ListOperations(q.Context(), actor)
	}))
	add("GET /api/v2/operations/{id}", read(func(q *http.Request, actor r.Actor) (p.Operation, error) {
		return d.GetOperation(q.Context(), actor, q.PathValue("id"))
	}))
	add("POST /api/v2/delivery-bindings/{id}/operations", command(http.StatusAccepted, func(q *http.Request,
		actor r.Actor, key string, in struct {
			ApprovalID string `json:"approval_id"`
		}) (p.Operation, error) {
		if strings.TrimSpace(in.ApprovalID) == "" {
			return p.Operation{}, errMissingParameter
		}
		return d.Start(q.Context(), actor, q.PathValue("id"), key, in.ApprovalID)
	}))
	add("POST /api/v2/operations/{id}/reconciliations", command(http.StatusOK, func(q *http.Request,
		actor r.Actor, key string, _ struct{}) (p.Operation, error) {
		return d.Reconcile(q.Context(), actor, q.PathValue("id"), key)
	}))
	if len(employee) > 0 {
		s := employee[0]
		registerWork(add, s)
		handle("POST /api/v2/task-drafts/preview", wrap(auth, confirmedTaskPreview(s.ConfirmedTasks)))
		handle("POST /api/v2/tasks", wrap(auth, confirmedTaskSubmit(s.ConfirmedTasks, false)))
		handle("POST /api/v2/tasks/{task_id}/continuations", wrap(auth, confirmedTaskSubmit(s.ConfirmedTasks, true)))
		handle("GET /api/v2/tasks/{task_id}", wrap(auth, taskSnapshot(s.Tasks)))
		handle("GET /api/v2/tasks/{task_id}/events", wrap(auth, taskEvents(s.Tasks)))
		handle("GET /api/v2/task-operations/{id}", wrap(auth, read(func(q *http.Request, actor r.Actor) (work.TaskOperation, error) {
			if s.Tasks == nil {
				return work.TaskOperation{}, r.ErrDependencyUnavailable
			}
			return s.Tasks.GetTaskOperation(q.Context(), actor, q.PathValue("id"))
		})))
	}
	// Detail lookups use the existing scoped Mock lists. Real domain clients must
	// implement scoped, authoritative detail APIs before production pagination.
	handle("GET /api/v2/resources/{id}", wrap(auth, detail(c.ListResources, func(v p.Resource) string { return v.ID })))
	handle("GET /api/v2/delivery-bindings/{id}", wrap(auth, detail(d.ListBindings, func(v p.Binding) string { return v.ID })))
	handle("GET /api/v2/approvals/{id}", wrap(auth, detail(a.ListApprovals, func(v p.Approval) string { return v.ID })))
	registeredMethods := make([]string, 0, len(methods))
	for method := range methods {
		registeredMethods = append(registeredMethods, method)
	}
	sort.Strings(registeredMethods)
	// Use registered methods and the same router matcher; never run a business handler to compute Allow.
	return http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		// 所有响应一律使用正式版信封，旧 v1 路径也按 404001 拒绝而不重定向。
		v2 := &version2Writer{ResponseWriter: w, head: q.Method == http.MethodHead}
		w = v2
		defer func() {
			if recovered := recover(); recovered != nil {
				id := w.Header().Get("X-Request-ID")
				log.Printf("control API internal panic request_id=%s", id)
				if v2.committed {
					panic(http.ErrAbortHandler)
				}
				problem(w, internalError, id)
			}
		}()
		_, pattern := m.Handler(q)
		if pattern == "" {
			var allowed []string
			for _, method := range registeredMethods {
				probe := q.Clone(q.Context())
				probe.Method = method
				if _, supported := m.Handler(probe); supported != "" {
					allowed = append(allowed, method)
				}
			}
			if len(allowed) > 0 {
				if !isV2(w) {
					m.ServeHTTP(w, q)
					return
				}
				// 405 has no registered numeric code in V1.2. Keep native HTTP
				// method semantics without fabricating a JSON business error.
				if id, err := requestID(w, q); err == nil {
					w.Header().Set("X-Request-ID", id)
				}
				w.Header().Set("Allow", strings.Join(allowed, ", "))
				w.Header().Set("Cache-Control", "no-store")
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			wrap(auth, func(http.ResponseWriter, *http.Request, r.Actor) error { return r.ErrNotFound })(w, q)
			return
		}
		m.ServeHTTP(w, q)
	})
}

// Version selection is explicit; both versions share the same authorization and domain calls.
type version2Writer struct {
	http.ResponseWriter
	head      bool
	committed bool
}

func (w *version2Writer) WriteHeader(status int) {
	if w.committed {
		return
	}
	w.committed = true
	w.ResponseWriter.WriteHeader(status)
}
func (w *version2Writer) Write(p []byte) (int, error) {
	if !w.committed {
		w.WriteHeader(http.StatusOK)
	}
	if w.head {
		return len(p), nil
	}
	return w.ResponseWriter.Write(p)
}

func isV2(w http.ResponseWriter) bool    { _, ok := w.(*version2Writer); return ok }
func apiBase(http.ResponseWriter) string { return "/api/v2" }
func detail[T any](list func(context.Context, r.Actor) ([]T, error), id func(T) string) action {
	return read(func(q *http.Request, actor r.Actor) (T, error) {
		var zero T
		items, err := list(q.Context(), actor)
		if err != nil {
			return zero, err
		}
		for _, item := range items {
			if id(item) == q.PathValue("id") {
				return item, nil
			}
		}
		return zero, r.ErrNotFound
	})
}
func missing(values ...string) bool {
	for _, value := range values {
		if strings.TrimSpace(value) == "" {
			return true
		}
	}
	return false
}
func read[T any](fn func(*http.Request, r.Actor) (T, error)) action {
	return func(w http.ResponseWriter, q *http.Request, actor r.Actor) error {
		v, e := fn(q, actor)
		if e == nil {
			write(w, 200, v)
		}
		return e
	}
}
func command[I, O any](status int, fn func(*http.Request, r.Actor, string, I) (O, error)) action {
	return withBody(status, true, fn)
}
func withBody[I, O any](status int, needsKey bool, fn func(*http.Request, r.Actor, string, I) (O, error)) action {
	return func(w http.ResponseWriter, q *http.Request, actor r.Actor) error {
		key := q.Header.Get("Idempotency-Key")
		if needsKey && strings.TrimSpace(key) == "" {
			return errMissingParameter
		}
		if needsKey && (len(key) > 128 || strings.TrimSpace(key) != key || len(q.Header.Values("Idempotency-Key")) != 1) {
			return errInvalidParameter
		}
		var in *I
		if e := decode(w, q, &in); e != nil || in == nil {
			return errInvalidFormat
		}
		v, e := fn(q, actor, key, *in)
		if e != nil {
			return e
		}
		if status == http.StatusAccepted {
			switch value := any(v).(type) {
			case p.Operation:
				if isV2(w) && missing(value.ID, value.State) {
					return r.ErrUpstreamInvalidResponse
				}
				w.Header().Set("Location", apiBase(w)+"/operations/"+url.PathEscape(value.ID))
			case work.TaskReceipt:
				if !taskIDPattern.MatchString(value.TaskID) || !taskIDPattern.MatchString(value.OperationID) || value.TaskID == value.OperationID || (value.Status != "QUEUED" && value.Status != "ACCEPTED") {
					return r.ErrUpstreamInvalidResponse
				}
				w.Header().Set("Location", apiBase(w)+"/task-operations/"+url.PathEscape(value.OperationID))
			case work.Task:
				if isV2(w) {
					if missing(value.ID, value.OperationID) || value.ID == value.OperationID || (value.State != "QUEUED" && value.State != "ACCEPTED") {
						return r.ErrUpstreamInvalidResponse
					}
					w.Header().Set("Location", apiBase(w)+"/task-operations/"+url.PathEscape(value.OperationID))
					write(w, status, map[string]string{"operation_id": value.OperationID, "task_id": value.ID, "status": value.State})
					return nil
				}
				w.Header().Set("Location", apiBase(w)+"/tasks/"+url.PathEscape(value.ID))
				write(w, status, taskAcceptance{Task: value, TaskID: value.ID, Status: value.State})
				return nil
			default:
				if isV2(w) {
					return r.ErrUpstreamInvalidResponse
				}
			}
		}
		if status == http.StatusCreated {
			var path string
			switch value := any(v).(type) {
			case work.Flow:
				path = "/workflow-instances/" + url.PathEscape(value.ID)
			case p.Resource:
				if isV2(w) {
					path = "/resources/" + url.PathEscape(value.ID)
				}
			case p.Binding:
				if isV2(w) {
					path = "/delivery-bindings/" + url.PathEscape(value.ID)
				}
			case p.Approval:
				if isV2(w) {
					path = "/approvals/" + url.PathEscape(value.ID)
				}
			}
			if path != "" {
				w.Header().Set("Location", apiBase(w)+path)
			}
		}
		write(w, status, v)
		return nil
	}
}
func requestID(w http.ResponseWriter, q *http.Request) (string, error) {
	if isV2(w) {
		values := q.Header.Values("X-Request-ID")
		if len(values) == 1 && validRequestID(values[0]) {
			return values[0], nil
		}
	}
	return r.NewID()
}

// Keep correlation values safe for response headers and single-line logs.
// Request IDs are diagnostics only and are never used for authorization.
func validRequestID(s string) bool {
	if len(s) == 0 || len(s) > 128 {
		return false
	}
	for _, c := range s {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune("-._:", c)) {
			return false
		}
	}
	return true
}

func wrap(auth Authenticator, fn action) http.HandlerFunc {
	return withRequest(auth, false, fn)
}

func withRequest(auth Authenticator, public bool, fn action) http.HandlerFunc {
	return func(w http.ResponseWriter, q *http.Request) {
		id, e := requestID(w, q)
		if e != nil {
			if isV2(w) {
				problem(w, internalError, "")
			} else {
				http.Error(w, "internal error", 500)
			}
			return
		}
		w.Header().Set("X-Request-ID", id)
		w.Header().Set("Cache-Control", "no-store")
		ctx, cancel := context.WithTimeout(q.Context(), 10*time.Second)
		defer cancel()
		q = q.WithContext(ctx)
		var actor r.Actor
		if !public {
			e = r.ErrAuthorizationUnavailable
			if auth != nil {
				actor, e = auth.Authenticate(q)
			}
			if e != nil {
				switch {
				case !isV2(w), errors.Is(e, r.ErrMissingCredential):
					w.Header().Set("WWW-Authenticate", "Bearer")
					problem(w, unauthenticated, id)
				case errors.Is(e, r.ErrInvalidCredential):
					w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token"`)
					problem(w, unauthenticated, id)
				case errors.Is(e, r.ErrExpiredCredential):
					w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token"`)
					problem(w, errorDefinition{id: 401002, status: 401, detail: "The session has expired."}, id)
				default:
					problem(w, classifyV2(e), id)
				}
				return
			}
		}
		if e = fn(w, q, actor); e != nil {
			if isV2(w) {
				problem(w, classifyV2(e), id)
			} else {
				problem(w, classify(e), id)
			}
		}
	}
}

type operationResponse struct {
	p.Operation
	OperationID string `json:"operation_id"`
	Status      string `json:"status"`
	StatusURL   string `json:"status_url,omitempty"`
}

type taskAcceptance struct {
	work.Task
	TaskID      string `json:"task_id"`
	Status      string `json:"status"`
	OperationID string `json:"operation_id,omitempty"`
}

func operationURL(id string) string { return "/api/v2/operations/" + url.PathEscape(id) }

func operationView(w http.ResponseWriter, op p.Operation) operationResponse {
	view := operationResponse{op, op.ID, op.State, operationURL(op.ID)}
	if isV2(w) {
		view.StatusURL = ""
	}
	return view
}

type responseEnvelope struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data"`
}
type listData struct {
	Items      any     `json:"items"`
	NextCursor *string `json:"next_cursor"`
}

func write(w http.ResponseWriter, status int, v any) {
	// Add the formal operation receipt fields while retaining legacy id/state for the demo UI.
	switch value := v.(type) {
	case p.Operation:
		v = operationView(w, value)
	case []p.Operation:
		views := make([]operationResponse, 0, len(value))
		for _, op := range value {
			views = append(views, operationView(w, op))
		}
		v = views
	}
	if isV2(w) {
		// All current list calls are unpaged local Mock snapshots.
		if rv := reflect.ValueOf(v); rv.IsValid() && rv.Kind() == reflect.Slice {
			if rv.IsNil() {
				v = reflect.MakeSlice(rv.Type(), 0, 0).Interface()
			}
			v = listData{Items: v}
		}
		v = responseEnvelope{Code: 0, Message: "success", Data: v}
	}
	payload, err := json.Marshal(v)
	if err != nil {
		problem(w, internalError, w.Header().Get("X-Request-ID"))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(append(payload, '\n'))
}

// The five-digit IDs below are retained only for v1 compatibility.
// V2 selects registered six-digit codes and does not guess the cause of failures.
type errorDefinition struct {
	id     int
	kind   string
	status int
	code   string
	detail string
}

var (
	errInvalidFormat      = errors.New("invalid request format")
	errMissingParameter   = errors.New("missing parameter")
	errInvalidParameter   = errors.New("invalid parameter")
	unauthenticated       = errorDefinition{30101, "BUSINESS", 401, "UNAUTHENTICATED", "Sign in with a valid session."}
	dependencyUnavailable = errorDefinition{10002, "SYSTEM", 503, "DEPENDENCY_UNAVAILABLE", "The request could not be completed; verify uncertain writes before retrying."}
	internalError         = errorDefinition{10001, "SYSTEM", 500, "INTERNAL_ERROR", "Internal service error; verify uncertain writes before retrying."}
	errorDefinitions      = []struct {
		cause      error
		definition errorDefinition
	}{
		{errInvalidFormat, errorDefinition{30002, "BUSINESS", 400, "INVALID_FORMAT", "Use a single JSON object matching the request contract."}},
		{errMissingParameter, errorDefinition{30003, "BUSINESS", 400, "MISSING_PARAMETER", "Supply the required request field or header."}},
		{errInvalidParameter, errorDefinition{30004, "BUSINESS", 400, "INVALID_PARAMETER", "Check the parameter constraints."}},
		{r.ErrInvalid, errorDefinition{30001, "BUSINESS", 400, "INVALID_INPUT", "Check the request fields."}},
		{r.ErrForbidden, errorDefinition{30102, "BUSINESS", 403, "FORBIDDEN", "The current identity is not authorized for this action."}},
		{r.ErrNotFound, errorDefinition{30201, "BUSINESS", 404, "NOT_FOUND", "The object is unavailable in the current scope."}},
		{r.ErrIdempotency, errorDefinition{30203, "BUSINESS", 409, "IDEMPOTENCY_CONFLICT", "Verify the original request and idempotency key."}},
		{r.ErrConflict, errorDefinition{30202, "BUSINESS", 409, "STATE_CONFLICT", "Refresh the object state before submitting."}},
		{context.DeadlineExceeded, errorDefinition{10004, "SYSTEM", 504, "UPSTREAM_TIMEOUT", "The deadline expired; verify uncertain writes using the original command."}},
	}
)

func classify(err error) errorDefinition {
	for _, entry := range errorDefinitions {
		if errors.Is(err, entry.cause) {
			return entry.definition
		}
	}
	return dependencyUnavailable
}

// 历史兼容错误 ID 具名登记，只用于映射到正式六位码，不对外输出。
const (
	legacyInvalidStructure      = 30002
	legacyMissingParameter      = 30003
	legacyInvalidParameter      = 30004
	legacyInvalidInput          = 30001
	legacyUnauthenticated       = 30101
	legacyForbidden             = 30102
	legacyNotFound              = 30201
	legacyStateConflict         = 30202
	legacyIdempotencyConflict   = 30203
	legacyInternalError         = 10001
	legacyDependencyUnavailable = 10002
	legacyUpstreamTimeout       = 10004
)

// 只输出已登记六位码；旧五位号段仍仅用于历史兼容分类，不占用正式编号。
var v2ErrorIDs = map[int]int{
	legacyInvalidStructure:      specconst.CodeInvalidStructure,
	legacyMissingParameter:      specconst.CodeMissingParameter,
	legacyInvalidParameter:      specconst.CodeInvalidParameter,
	legacyInvalidInput:          specconst.CodeInvalidStructure,
	legacyUnauthenticated:       specconst.CodeUnauthenticated,
	legacyForbidden:             specconst.CodeForbidden,
	legacyNotFound:              specconst.CodeNotFound,
	legacyStateConflict:         specconst.CodeStateConflict,
	legacyIdempotencyConflict:   specconst.CodeIdempotencyConflict,
	legacyInternalError:         specconst.CodeInternalError,
	legacyDependencyUnavailable: specconst.CodeDependencyUnavailable,
	legacyUpstreamTimeout:       specconst.CodeUpstreamTimeout,
}

// 依赖故障统一映射：只接受 CPD-04 已登记的七类码，不自行占用编号或改状态等式。
func dependencyFailure(err error) (errorDefinition, bool) {
	code, _, ok := specconst.CodeOf(err)
	if !ok {
		return errorDefinition{}, false
	}
	switch code {
	case specconst.CodeManagedConfigError, specconst.CodeUpstreamInvalidResponse,
		specconst.CodeRequiredDatabaseDown, specconst.CodeAuthorizationDown,
		specconst.CodeDependencyUnavailable, specconst.CodeCapacityExhausted,
		specconst.CodeUpstreamTimeout:
	default:
		return errorDefinition{}, false
	}
	d := targetError(code)
	return d, d.status == specconst.StatusOf(code)
}

func classifyV2(err error) errorDefinition {
	switch {
	case errors.Is(err, r.ErrDatabaseUnavailable):
		return errorDefinition{id: 503001, status: 503, detail: "A required database is unavailable."}
	case errors.Is(err, r.ErrAuthorizationUnavailable):
		return errorDefinition{id: 503002, status: 503, detail: "Authorization cannot be verified right now."}
	case errors.Is(err, r.ErrDependencyUnavailable):
		return dependencyUnavailable
	case errors.Is(err, r.ErrUpstreamInvalidResponse):
		return errorDefinition{id: 502001, status: 502, detail: "The upstream response could not be verified; check uncertain writes before retrying."}
	case errors.Is(err, r.ErrUpstreamTimeout):
		return errorDefinition{id: 504001, status: 504, detail: "The upstream deadline expired; check uncertain writes before retrying."}
	case errors.Is(err, context.DeadlineExceeded):
		// A local request deadline alone does not prove an upstream timed out.
		return internalError
	case errors.Is(err, r.ErrStale):
		// A domain revision conflict is not automatically a failed HTTP If-Match.
		return classify(r.ErrConflict)
	}
	// 带码依赖故障按登记码统一映射；托管配置与容量耗尽不再收敛为 500001。
	if d, ok := dependencyFailure(err); ok {
		return d
	}
	d := classify(err)
	if d == dependencyUnavailable {
		return internalError
	}
	return d
}

func problem(w http.ResponseWriter, d errorDefinition, id string) {
	if isV2(w) {
		code, ok := v2ErrorIDs[d.id]
		if !ok && d.id >= 400000 && d.id < 600000 {
			code = d.id // Explicit codes are selected only by classifyV2.
		}
		if _, registered := specconst.RegisteredCodes()[code]; !registered ||
			specconst.StatusOf(code) != d.status {
			d = internalError
			code = specconst.CodeInternalError
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Request-ID", id)
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Del("Location")
		w.WriteHeader(d.status)
		_ = json.NewEncoder(w).Encode(responseEnvelope{Code: code, Message: d.detail, Data: nil})
		return
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.Header().Set("X-Request-ID", id)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(d.status)
	_ = json.NewEncoder(w).Encode(map[string]any{"status": d.status, "title": http.StatusText(d.status), "code": d.code, "error_id": d.id, "error_type": d.kind, "detail": d.detail, "request_id": id})
}
func decode(w http.ResponseWriter, q *http.Request, v any) error {
	media, _, e := mime.ParseMediaType(q.Header.Get("Content-Type"))
	if e != nil || media != "application/json" {
		return r.ErrInvalid
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, q.Body, 64<<10))
	dec.DisallowUnknownFields()
	if e = dec.Decode(v); e != nil {
		return e
	}
	if e = dec.Decode(new(any)); e != io.EOF {
		return r.ErrInvalid
	}
	return nil
}
