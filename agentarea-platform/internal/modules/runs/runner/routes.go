package runner

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/redis/go-redis/v9"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/blob"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/durable"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/events"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	agentsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/api"
	dataplanesapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/dataplanes/api"
	identityapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/api"
	projectsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/projects/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/store"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/workflows"
	sandboxapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/api"
)

// Workers opens the Temporal worker a socket polls its client's turns with.
type Workers interface {
	NewWorker(queue string, limits durable.Limits) durable.Worker
	Executor() durable.Executor
}

// Artifacts publishes a task's file as its artifact (sandbox TaskFiles).
type Artifacts interface {
	PublishArtifact(ctx context.Context, workspaceID, taskID, path string, body []byte) (sandboxapi.TaskArtifact, error)
}

// Store commits files into a task's durable workspace (sandbox TaskWorkspace), the store a
// sandbox hydrates from; it needs no live sandbox.
type Store interface {
	PutFiles(ctx context.Context, workspaceID, taskID string, files []sandboxapi.WorkspaceFile, opts sandboxapi.WriteOptions) error
}

// Presence marks a client's runner connected (runner_presence.py).
type Presence interface {
	Mark(ctx context.Context, clientID string) error
}

// Deps are what the runner routes need; app passes them in.
type Deps struct {
	Tasks Tasks
	// Machines authenticates the machine that uploads a turn's files (dataplanes).
	Machines dataplanesapi.Identities
	Clients  agentsapi.RunnerClients
	// Projects is what the projects tell the agents that work in them.
	Projects projectsapi.RunInstructions
	// Graph decides, at every use, whether who bound a client to a machine still manages it.
	Graph    authz.Checker
	Slugs    identityapi.WorkspaceSlugs
	Broker   events.Broker
	Presence Presence
	// Files is the default bucket, where harness files live.
	Files blob.Store
	// Artifacts publishes what a runner puts under outputs/ as the task's artifacts.
	Artifacts Artifacts
	// FileStoreHost is the host of the platform's file store, where a turn downloads the task's
	// files (agentarea_files_download_url); every turn allows it.
	FileStoreHost string
	// Store is the files of the task a subtask works on, its parent's.
	Store   Store
	Workers Workers
	Tokens  authn.TurnTokens
	Live    authn.LiveTurns
	// Plan refuses a turn the workspace's plan does not cover; nil refuses none.
	Plan func(ctx context.Context, workspaceID, agentID string) error
	Log  *slog.Logger
	Now  func() time.Time

	register registrar
}

// RedisPresence keeps runners:online:<client> for three missed pings.
type RedisPresence struct{ RDB redis.Cmdable }

// Mark sets the client's presence key.
func (p RedisPresence) Mark(ctx context.Context, clientID string) error {
	return p.RDB.Set(ctx, "runners:online:"+clientID, "1", leaseSeconds*time.Second).Err()
}

// Online is runner_presence.online: the clients whose presence key is set.
func (p RedisPresence) Online(ctx context.Context, clientIDs []string) (map[string]bool, error) {
	out := map[string]bool{}
	if len(clientIDs) == 0 {
		return out, nil
	}
	keys := make([]string, len(clientIDs))
	for i, id := range clientIDs {
		keys[i] = "runners:online:" + id
	}
	values, err := p.RDB.MGet(ctx, keys...).Result()
	if err != nil {
		return nil, err
	}
	for i, v := range values {
		if s, ok := v.(string); ok && s != "" {
			out[clientIDs[i]] = true
		}
	}
	return out, nil
}

type handlers struct {
	d    *Deps
	errs *httpx.Errors
}

func (d *Deps) defaults() {
	if d.Log == nil {
		d.Log = slog.Default()
	}
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.register == nil {
		d.register = workflows.RegisterRunnerTurns
	}
}

// Mount registers PUT /v1/runner/tasks/{task_id}/files/*: a file a machine's
// harness turn made, from the machine its task's client is bound to. A file
// under outputs/ is also published as the task's artifact, as a run in a
// sandbox publishes its outputs/.
func Mount(r chi.Router, errs *httpx.Errors, d Deps) {
	d.defaults()
	h := &handlers{d: &d, errs: errs}
	r.Put("/v1/runner/tasks/{task_id}/files/*", h.upload)
}

const (
	detailOnlyMachineKey = "Only the key of the machine the task's client runs on is accepted"
	detailNoTask         = "Task not found"
	detailRelative       = "File path must be relative"
	detailTooLarge       = "File too large"
	// outputsDir holds what a task delivers; its files are the task's artifacts.
	outputsDir = "outputs/"
)

// machine is the live machine whose key the request bears.
func (h *handlers) machine(w http.ResponseWriter, r *http.Request) (dataplanesapi.Machine, bool) {
	token, ok := authn.BearerToken(r)
	if !ok {
		h.errs.Write(w, r, httpx.HTTPError(http.StatusUnauthorized, detailOnlyMachineKey))
		return dataplanesapi.Machine{}, false
	}
	m, err := h.d.Machines.AuthenticateMachine(r.Context(), token)
	if errors.Is(err, dataplanesapi.ErrKeyRefused) {
		h.d.Log.Warn("Refused a task file upload without a live machine's key", "error", err.Error())
		h.errs.Write(w, r, httpx.HTTPError(http.StatusUnauthorized, detailOnlyMachineKey))
		return dataplanesapi.Machine{}, false
	}
	if err != nil {
		h.errs.Write(w, r, err)
		return dataplanesapi.Machine{}, false
	}
	return m, true
}

// relativePath is the path PurePosixPath gives: empty and "." segments
// dropped; false for an absolute path, one with "..", or none.
func relativePath(p string) (string, bool) {
	if p == "" || strings.HasPrefix(p, "/") {
		return "", false
	}
	var parts []string
	for _, s := range strings.Split(p, "/") {
		switch s {
		case "", ".":
		case "..":
			return "", false
		default:
			parts = append(parts, s)
		}
	}
	if len(parts) == 0 {
		return "", false
	}
	return strings.Join(parts, "/"), true
}

func contentTypeOf(p string) string {
	t := mime.TypeByExtension(path.Ext(p))
	if t == "" {
		return "application/octet-stream"
	}
	if mt, _, err := mime.ParseMediaType(t); err == nil {
		return mt
	}
	return t
}

// ownFile is the task the URL names, of a client bound to the machine whose key the request
// bears, and the file path after its files/.
func (h *handlers) ownFile(w http.ResponseWriter, r *http.Request) (scope.Workspace, store.RunnerTask, string, bool) {
	fail := func(err error) (scope.Workspace, store.RunnerTask, string, bool) {
		h.errs.Write(w, r, err)
		return scope.Workspace{}, store.RunnerTask{}, "", false
	}
	m, ok := h.machine(w, r)
	if !ok {
		return scope.Workspace{}, store.RunnerTask{}, "", false
	}
	ctx := r.Context()
	rawTask := chi.URLParam(r, "task_id")
	taskID, fe := httpx.ValidateUUID(rawTask, "path", "task_id")
	if fe != nil {
		return fail(httpx.Validation(*fe))
	}
	ws, err := scope.NewWorkspace(m.WorkspaceID, "")
	if err != nil {
		return fail(err)
	}
	task, err := h.d.Tasks.Task(ctx, ws, taskID)
	if err != nil && !errors.Is(err, store.ErrTaskNotFound) {
		return fail(err)
	}
	owner, _ := task.Metadata[runnerClientKey].(string)
	if err != nil || owner == "" {
		return fail(httpx.NotFound(detailNoTask))
	}
	client, found, err := h.d.Clients.Client(ctx, ws, owner)
	if err != nil {
		return fail(err)
	}
	if !found || client.DataplaneID != m.ID {
		h.d.Log.Warn("Refused a task file from a machine its task's client is not bound to", "dataplane_id", m.ID, "task_id", taskID)
		return fail(httpx.NotFound(detailNoTask))
	}
	live, err := h.d.Live.Alive(ctx, taskLease(m.ID, taskID))
	if err != nil {
		return fail(err)
	}
	if !live {
		h.d.Log.Warn("Refused a task file from a machine no turn of the task runs on", "dataplane_id", m.ID, "task_id", taskID)
		return fail(httpx.NotFound(detailNoTask))
	}
	prefix := "/v1/runner/tasks/" + rawTask + "/files/"
	filePath, ok := relativePath(strings.TrimPrefix(r.URL.Path, prefix))
	if !strings.HasPrefix(r.URL.Path, prefix) || !ok {
		return fail(httpx.HTTPError(http.StatusUnprocessableEntity, detailRelative))
	}
	return ws, task, filePath, true
}

// upload is upload_task_file: a file the CLI made, into its task's folder; a subtask's outputs/,
// into the task it works on.
func (h *handlers) upload(w http.ResponseWriter, r *http.Request) {
	ws, task, filePath, ok := h.ownFile(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	taskID := task.ID
	body, err := io.ReadAll(io.LimitReader(r.Body, fileMaxBytes+1))
	if err != nil {
		h.errs.Write(w, r, err)
		return
	}
	if len(body) > fileMaxBytes {
		h.errs.Write(w, r, httpx.HTTPError(http.StatusRequestEntityTooLarge, detailTooLarge))
		return
	}
	contentType := contentTypeOf(filePath)
	if shared, _ := task.Metadata[workspaceTaskKey].(string); shared != "" && strings.HasPrefix(filePath, outputsDir) {
		if err := h.deliverShared(ctx, ws, taskID, shared, filePath, contentType, body); err != nil {
			h.outputLost(w, r, ws, taskID, filePath, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	key := "harness-files/" + ws.ID() + "/" + taskID + "/" + filePath
	if err := h.d.Files.Put(ctx, key, bytes.NewReader(body), int64(len(body)), blob.PutOptions{ContentType: contentType}); err != nil {
		if strings.HasPrefix(filePath, outputsDir) {
			h.outputLost(w, r, ws, taskID, filePath, err)
			return
		}
		h.errs.Write(w, r, err)
		return
	}
	if strings.HasPrefix(filePath, outputsDir) {
		if _, err := h.d.Artifacts.PublishArtifact(ctx, ws.ID(), taskID, filePath, body); err != nil {
			h.outputLost(w, r, ws, taskID, filePath, err)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

// deliverShared commits a subtask's output into the durable workspace of the task it works on
// and publishes it as that task's artifact: neither needs the task's sandbox to be up.
func (h *handlers) deliverShared(ctx context.Context, ws scope.Workspace, taskID, shared, filePath, contentType string, body []byte) error {
	files := []sandboxapi.WorkspaceFile{{Path: filePath, Data: body, ContentType: contentType}}
	if err := h.d.Store.PutFiles(ctx, ws.ID(), shared, files, sandboxapi.WriteOptions{}); err != nil {
		return err
	}
	_, err := h.d.Artifacts.PublishArtifact(ctx, ws.ID(), shared, filePath, body)
	return err
}

// outputLost: an output that did not reach the task is noted on it, so the turn that made it
// ends failed naming the file, and the runner is told to try again later.
func (h *handlers) outputLost(w http.ResponseWriter, r *http.Request, ws scope.Workspace, taskID, filePath string, cause error) {
	ctx := r.Context()
	h.d.Log.ErrorContext(ctx, "A runner's output did not reach the task", "task_id", taskID, "path", filePath, "error", cause.Error())
	if err := h.d.Tasks.NoteLostOutput(ctx, ws, taskID, filePath+" ("+cause.Error()+")"); err != nil {
		h.d.Log.ErrorContext(ctx, "Could not note the runner's lost output on its task", "task_id", taskID, "path", filePath, "error", err.Error())
	}
	w.Header().Set("Retry-After", "5")
	h.errs.Write(w, r, httpx.HTTPError(http.StatusServiceUnavailable, "The file did not reach the task: "+cause.Error()))
}
