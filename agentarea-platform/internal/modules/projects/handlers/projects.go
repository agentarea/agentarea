package handlers

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	gen "github.com/agentarea/agentarea/agentarea-platform/api/openapi/projects"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	connectionsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/projects/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/projects/service"
)

// Server implements the projects routes (api/v1/projects.py).
type Server struct {
	svc *service.Service
}

var _ gen.StrictServerInterface = (*Server)(nil)

// New builds the server.
func New(svc *service.Service) *Server { return &Server{svc: svc} }

// caller is the workspace caller the edge resolved; a route mounted without
// the workspace middleware is a wiring bug.
func caller(ctx context.Context) (authn.Caller, error) {
	c, ok := authn.CallerFrom(ctx)
	if !ok {
		return authn.Caller{}, authn.ErrWorkspaceNotSelected
	}
	return c, nil
}

func workspace(ctx context.Context) (scope.Workspace, error) {
	c, err := caller(ctx)
	return c.Workspace, err
}

// MapError renders the module's errors as Python raises them.
func MapError(err error) (*httpx.Error, bool) {
	var nf *domain.NotFoundError
	var own *authz.OwnershipError
	switch {
	case errors.Is(err, domain.ErrProjectNotFound):
		return httpx.HTTPError(http.StatusNotFound, "Project not found"), true
	case errors.Is(err, service.ErrFileNotFound):
		return httpx.HTTPError(http.StatusNotFound, "File not found"), true
	case errors.As(err, &nf):
		return httpx.NotFound(nf.Error()), true
	case errors.Is(err, domain.ErrCycle):
		return httpx.BadRequest(domain.CycleDetail), true
	case errors.Is(err, domain.ErrNotWritable):
		return httpx.Forbidden("You may view this folder but not change it"), true
	case errors.As(err, &own):
		return httpx.NewError(http.StatusServiceUnavailable, "resource_ownership_unavailable", own.Error()), true
	case errors.Is(err, domain.ErrCannotManageFolder):
		return httpx.Forbidden("Only a manager of this folder can share apps into it"), true
	case errors.Is(err, domain.ErrCannotShareApp):
		return httpx.Forbidden("Only whoever manages this connection can share it, and only whoever added a personal one"), true
	case errors.Is(err, domain.ErrAppNotLinked):
		return httpx.HTTPError(http.StatusConflict, "Link this connection to the folder before sharing it"), true
	}
	return nil, false
}

func refs(rs []domain.Ref) []any {
	out := make([]any, len(rs))
	for i, r := range rs {
		o := wirejson.Object{{Key: "id", Value: r.ID}, {Key: "name", Value: r.Name}}
		if r.App != nil {
			o = append(o, wirejson.Member{Key: "shared", Value: r.App.Shared}, wirejson.Member{Key: "access", Value: r.App.Access})
		}
		out[i] = o
	}
	return out
}

// ofKind keeps the connections of one kind: mcp_instances lists the MCP
// servers only, as it did before a folder held API connections.
func ofKind(rs []domain.Ref, kind string) []domain.Ref {
	out := []domain.Ref{}
	for _, r := range rs {
		if r.Kind == kind {
			out = append(out, r)
		}
	}
	return out
}

// connectionRefs are the folder's connections of every kind, each with its kind.
func connectionRefs(rs []domain.Ref) []any {
	out := refs(rs)
	for i, r := range rs {
		o := out[i].(wirejson.Object)
		out[i] = append(o[:2:2], append(wirejson.Object{{Key: "kind", Value: r.Kind}}, o[2:]...)...)
	}
	return out
}

// projectJSON is ProjectResponse in its field order; activity is when a file
// of the project last changed, nil when none has.
func projectJSON(p domain.Project, r domain.Rights, activity map[string]time.Time) wirejson.Object {
	var lastActivity any
	if at, ok := activity[p.ID]; ok {
		lastActivity = at.UTC().Format(time.RFC3339Nano)
	}
	return wirejson.Object{
		{Key: "id", Value: p.ID},
		{Key: "workspace_id", Value: p.WorkspaceID},
		{Key: "created_by", Value: p.CreatedBy},
		{Key: "name", Value: p.Name},
		{Key: "description", Value: p.Description},
		{Key: "instructions", Value: p.Instructions},
		{Key: "parent_project_id", Value: p.ParentProjectID},
		{Key: "skills", Value: refs(p.Skills)},
		{Key: "mcp_instances", Value: refs(ofKind(p.Connections, "mcp"))},
		{Key: "connections", Value: connectionRefs(p.Connections)},
		{Key: "agents", Value: refs(p.Agents)},
		{Key: "can_write", Value: r.CanWrite},
		{Key: "can_manage", Value: r.CanManage},
		{Key: "last_activity_at", Value: lastActivity},
	}
}

// response is a JSONResponse body as Starlette writes it, or an empty 204.
type response struct {
	status int
	body   any
}

func (x response) visit(w http.ResponseWriter) error {
	if x.status == http.StatusNoContent {
		w.WriteHeader(x.status)
		return nil
	}
	raw, err := wirejson.Marshal(x.body, wirejson.Compact)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Length", strconv.Itoa(len(raw)))
	w.WriteHeader(x.status)
	_, err = w.Write(raw)
	return err
}

func (x response) VisitListProjectsV1ProjectsGetResponse(w http.ResponseWriter) error {
	return x.visit(w)
}
func (x response) VisitCreateProjectV1ProjectsPostResponse(w http.ResponseWriter) error {
	return x.visit(w)
}
func (x response) VisitGetProjectV1ProjectsProjectIdGetResponse(w http.ResponseWriter) error {
	return x.visit(w)
}
func (x response) VisitUpdateProjectV1ProjectsProjectIdPatchResponse(w http.ResponseWriter) error {
	return x.visit(w)
}
func (x response) VisitDeleteProjectV1ProjectsProjectIdDeleteResponse(w http.ResponseWriter) error {
	return x.visit(w)
}
func (x response) VisitAddSkillToProjectV1ProjectsProjectIdSkillsPostResponse(w http.ResponseWriter) error {
	return x.visit(w)
}
func (x response) VisitRemoveSkillFromProjectV1ProjectsProjectIdSkillsSkillIdDeleteResponse(w http.ResponseWriter) error {
	return x.visit(w)
}
func (x response) VisitAddMcpInstanceToProjectV1ProjectsProjectIdMcpInstancesPostResponse(w http.ResponseWriter) error {
	return x.visit(w)
}
func (x response) VisitRemoveMcpInstanceFromProjectV1ProjectsProjectIdMcpInstancesMcpInstanceIdDeleteResponse(w http.ResponseWriter) error {
	return x.visit(w)
}
func (x response) VisitAddConnectionToProjectV1ProjectsProjectIdConnectionsPostResponse(w http.ResponseWriter) error {
	return x.visit(w)
}
func (x response) VisitRemoveConnectionFromProjectV1ProjectsProjectIdConnectionsConnectionIdDeleteResponse(w http.ResponseWriter) error {
	return x.visit(w)
}
func (x response) VisitAddAgentToProjectV1ProjectsProjectIdAgentsPostResponse(w http.ResponseWriter) error {
	return x.visit(w)
}
func (x response) VisitRemoveAgentFromProjectV1ProjectsProjectIdAgentsAgentIdDeleteResponse(w http.ResponseWriter) error {
	return x.visit(w)
}
func (x response) VisitShareMcpInstanceIntoProjectV1ProjectsProjectIdSharesMcpInstancesInstanceIdPutResponse(w http.ResponseWriter) error {
	return x.visit(w)
}
func (x response) VisitUnshareMcpInstanceFromProjectV1ProjectsProjectIdSharesMcpInstancesInstanceIdDeleteResponse(w http.ResponseWriter) error {
	return x.visit(w)
}
func (x response) VisitGetProjectAppV1ProjectsProjectIdAppsInstanceIdGetResponse(w http.ResponseWriter) error {
	return x.visit(w)
}
func (x response) VisitPlanProjectUploadsV1ProjectsProjectIdFilesUploadUrlsPostResponse(w http.ResponseWriter) error {
	return x.visit(w)
}
func (x response) VisitListProjectFilesV1ProjectsProjectIdFilesGetResponse(w http.ResponseWriter) error {
	return x.visit(w)
}
func (x response) VisitDownloadProjectFileV1ProjectsProjectIdFilesFilePathGetResponse(w http.ResponseWriter) error {
	return x.visit(w)
}
func (x response) VisitDeleteProjectFileV1ProjectsProjectIdFilesFilePathDeleteResponse(w http.ResponseWriter) error {
	return x.visit(w)
}

func noContent() response { return response{status: http.StatusNoContent} }

func (s *Server) ListProjectsV1ProjectsGet(ctx context.Context, _ gen.ListProjectsV1ProjectsGetRequestObject) (gen.ListProjectsV1ProjectsGetResponseObject, error) {
	c, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	in := inputFrom(ctx)
	ps, err := s.svc.ListFor(ctx, c, in.limit, in.offset)
	if err != nil {
		return nil, err
	}
	rights, err := s.svc.Rights(ctx, c, ps)
	if err != nil {
		return nil, err
	}
	activity, err := s.svc.LastActivity(ctx, c.Workspace, ps)
	if err != nil {
		return nil, err
	}
	out := make([]any, len(ps))
	for i, p := range ps {
		out[i] = projectJSON(p, rights[i], activity)
	}
	return response{status: http.StatusOK, body: out}, nil
}

func (s *Server) CreateProjectV1ProjectsPost(ctx context.Context, _ gen.CreateProjectV1ProjectsPostRequestObject) (gen.CreateProjectV1ProjectsPostResponseObject, error) {
	c, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	p, err := s.svc.Create(ctx, c.Workspace, c.UserID, inputFrom(ctx).create)
	if err != nil {
		return nil, err
	}
	p.Skills, p.Connections, p.Agents = []domain.Ref{}, []domain.Ref{}, []domain.Ref{}
	return response{status: http.StatusCreated, body: projectJSON(p, domain.Rights{CanWrite: true, CanManage: true}, nil)}, nil
}

func (s *Server) GetProjectV1ProjectsProjectIdGet(ctx context.Context, rq gen.GetProjectV1ProjectsProjectIdGetRequestObject) (gen.GetProjectV1ProjectsProjectIdGetResponseObject, error) {
	c, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.svc.Authorize(ctx, c, rq.ProjectId, false); err != nil {
		return nil, err
	}
	p, err := s.svc.Get(ctx, c.Workspace, rq.ProjectId)
	if err != nil {
		return nil, err
	}
	if err := s.svc.WithAppAccess(ctx, c, &p); err != nil {
		return nil, err
	}
	rights, err := s.svc.Rights(ctx, c, []domain.Project{p})
	if err != nil {
		return nil, err
	}
	activity, err := s.svc.LastActivity(ctx, c.Workspace, []domain.Project{p})
	if err != nil {
		return nil, err
	}
	return response{status: http.StatusOK, body: projectJSON(p, rights[0], activity)}, nil
}

func (s *Server) UpdateProjectV1ProjectsProjectIdPatch(ctx context.Context, rq gen.UpdateProjectV1ProjectsProjectIdPatchRequestObject) (gen.UpdateProjectV1ProjectsProjectIdPatchResponseObject, error) {
	c, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	p, err := s.svc.Update(ctx, c.Workspace, rq.ProjectId, inputFrom(ctx).patch)
	if err != nil {
		return nil, err
	}
	rights, err := s.svc.Rights(ctx, c, []domain.Project{p})
	if err != nil {
		return nil, err
	}
	activity, err := s.svc.LastActivity(ctx, c.Workspace, []domain.Project{p})
	if err != nil {
		return nil, err
	}
	return response{status: http.StatusOK, body: projectJSON(p, rights[0], activity)}, nil
}

func (s *Server) DeleteProjectV1ProjectsProjectIdDelete(ctx context.Context, rq gen.DeleteProjectV1ProjectsProjectIdDeleteRequestObject) (gen.DeleteProjectV1ProjectsProjectIdDeleteResponseObject, error) {
	ws, err := workspace(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.svc.Delete(ctx, ws, rq.ProjectId); err != nil {
		return nil, err
	}
	return noContent(), nil
}

func (s *Server) link(ctx context.Context, k domain.LinkKind, project uuid.UUID) (response, error) {
	ws, err := workspace(ctx)
	if err != nil {
		return response{}, err
	}
	if err := s.svc.Link(ctx, ws, k, project, inputFrom(ctx).association); err != nil {
		return response{}, err
	}
	return noContent(), nil
}

func (s *Server) unlink(ctx context.Context, k domain.LinkKind, project, child uuid.UUID) (response, error) {
	ws, err := workspace(ctx)
	if err != nil {
		return response{}, err
	}
	if err := s.svc.Unlink(ctx, ws, k, project, child); err != nil {
		return response{}, err
	}
	return noContent(), nil
}

func (s *Server) AddSkillToProjectV1ProjectsProjectIdSkillsPost(ctx context.Context, rq gen.AddSkillToProjectV1ProjectsProjectIdSkillsPostRequestObject) (gen.AddSkillToProjectV1ProjectsProjectIdSkillsPostResponseObject, error) {
	return s.link(ctx, domain.LinkSkill, rq.ProjectId)
}

func (s *Server) RemoveSkillFromProjectV1ProjectsProjectIdSkillsSkillIdDelete(ctx context.Context, rq gen.RemoveSkillFromProjectV1ProjectsProjectIdSkillsSkillIdDeleteRequestObject) (gen.RemoveSkillFromProjectV1ProjectsProjectIdSkillsSkillIdDeleteResponseObject, error) {
	return s.unlink(ctx, domain.LinkSkill, rq.ProjectId, rq.SkillId)
}

func (s *Server) AddMcpInstanceToProjectV1ProjectsProjectIdMcpInstancesPost(ctx context.Context, rq gen.AddMcpInstanceToProjectV1ProjectsProjectIdMcpInstancesPostRequestObject) (gen.AddMcpInstanceToProjectV1ProjectsProjectIdMcpInstancesPostResponseObject, error) {
	return s.link(ctx, domain.LinkMCPInstance, rq.ProjectId)
}

func (s *Server) RemoveMcpInstanceFromProjectV1ProjectsProjectIdMcpInstancesMcpInstanceIdDelete(ctx context.Context, rq gen.RemoveMcpInstanceFromProjectV1ProjectsProjectIdMcpInstancesMcpInstanceIdDeleteRequestObject) (gen.RemoveMcpInstanceFromProjectV1ProjectsProjectIdMcpInstancesMcpInstanceIdDeleteResponseObject, error) {
	return s.unlink(ctx, domain.LinkMCPInstance, rq.ProjectId, rq.McpInstanceId)
}

// AddConnectionToProjectV1ProjectsProjectIdConnectionsPost links a connection
// of either kind (ADR-0071).
func (s *Server) AddConnectionToProjectV1ProjectsProjectIdConnectionsPost(ctx context.Context, rq gen.AddConnectionToProjectV1ProjectsProjectIdConnectionsPostRequestObject) (gen.AddConnectionToProjectV1ProjectsProjectIdConnectionsPostResponseObject, error) {
	return s.link(ctx, domain.LinkConnection, rq.ProjectId)
}

func (s *Server) RemoveConnectionFromProjectV1ProjectsProjectIdConnectionsConnectionIdDelete(ctx context.Context, rq gen.RemoveConnectionFromProjectV1ProjectsProjectIdConnectionsConnectionIdDeleteRequestObject) (gen.RemoveConnectionFromProjectV1ProjectsProjectIdConnectionsConnectionIdDeleteResponseObject, error) {
	return s.unlink(ctx, domain.LinkConnection, rq.ProjectId, rq.ConnectionId)
}

func (s *Server) AddAgentToProjectV1ProjectsProjectIdAgentsPost(ctx context.Context, rq gen.AddAgentToProjectV1ProjectsProjectIdAgentsPostRequestObject) (gen.AddAgentToProjectV1ProjectsProjectIdAgentsPostResponseObject, error) {
	return s.link(ctx, domain.LinkAgent, rq.ProjectId)
}

func (s *Server) RemoveAgentFromProjectV1ProjectsProjectIdAgentsAgentIdDelete(ctx context.Context, rq gen.RemoveAgentFromProjectV1ProjectsProjectIdAgentsAgentIdDeleteRequestObject) (gen.RemoveAgentFromProjectV1ProjectsProjectIdAgentsAgentIdDeleteResponseObject, error) {
	return s.unlink(ctx, domain.LinkAgent, rq.ProjectId, rq.AgentId)
}

func (s *Server) share(ctx context.Context, project, instance uuid.UUID, shared bool) (response, error) {
	c, err := caller(ctx)
	if err != nil {
		return response{}, err
	}
	if err := s.svc.ShareApp(ctx, c, project, instance, shared); err != nil {
		return response{}, err
	}
	return noContent(), nil
}

func (s *Server) ShareMcpInstanceIntoProjectV1ProjectsProjectIdSharesMcpInstancesInstanceIdPut(ctx context.Context, rq gen.ShareMcpInstanceIntoProjectV1ProjectsProjectIdSharesMcpInstancesInstanceIdPutRequestObject) (gen.ShareMcpInstanceIntoProjectV1ProjectsProjectIdSharesMcpInstancesInstanceIdPutResponseObject, error) {
	return s.share(ctx, rq.ProjectId, rq.InstanceId, true)
}

func (s *Server) UnshareMcpInstanceFromProjectV1ProjectsProjectIdSharesMcpInstancesInstanceIdDelete(ctx context.Context, rq gen.UnshareMcpInstanceFromProjectV1ProjectsProjectIdSharesMcpInstancesInstanceIdDeleteRequestObject) (gen.UnshareMcpInstanceFromProjectV1ProjectsProjectIdSharesMcpInstancesInstanceIdDeleteResponseObject, error) {
	return s.share(ctx, rq.ProjectId, rq.InstanceId, false)
}

// GetProjectAppV1ProjectsProjectIdAppsInstanceIdGet is FolderAppResponse.
func (s *Server) GetProjectAppV1ProjectsProjectIdAppsInstanceIdGet(ctx context.Context, rq gen.GetProjectAppV1ProjectsProjectIdAppsInstanceIdGetRequestObject) (gen.GetProjectAppV1ProjectsProjectIdAppsInstanceIdGetResponseObject, error) {
	c, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	app, access, err := s.svc.FolderApp(ctx, c, rq.ProjectId, rq.InstanceId)
	if err != nil {
		return nil, err
	}
	return response{status: http.StatusOK, body: wirejson.Object{
		{Key: "id", Value: app.ID},
		{Key: "name", Value: app.Name},
		{Key: "kind", Value: app.Kind},
		{Key: "transport", Value: appTransport(app)},
		{Key: "verification", Value: appVerification(app)},
		{Key: "tools", Value: app.Tools},
		{Key: "access", Value: access},
	}}, nil
}

// appTransport is an MCP server's transport; an API connection has none.
func appTransport(app connectionsapi.App) any {
	if app.Kind != connectionsapi.KindMCP {
		return nil
	}
	return app.Transport
}

// appVerification is an MCP server's last verification; an API connection has none.
func appVerification(app connectionsapi.App) any {
	if app.Kind != connectionsapi.KindMCP {
		return nil
	}
	return wirejson.Object{{Key: "status", Value: app.VerificationStatus}}
}
