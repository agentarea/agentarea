package handlers

import (
	"context"
	"errors"
	"math"
	"net/http"

	"github.com/go-chi/chi/v5"

	gen "github.com/agentarea/agentarea/agentarea-platform/api/openapi/agents"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/service"
)

type versionInput struct{ skipMissing bool }

func skipMissingQuery(q map[string][]string, in *input, errs *[]httpx.FieldError) {
	in.area = versionInput{skipMissing: queryBool(q, "skip_missing", false, errs)}
}

// numberBounds are the bounds of a version number in a path.
func numberBounds() httpx.IntBounds {
	return httpx.IntBounds{Ge: 1, HasGe: true, Le: math.MaxInt32, HasLe: true}
}

// mountVersions registers the routes of an agent's saved versions.
func mountVersions(on func(rq request) chi.Router, w *gen.ServerInterfaceWrapper) {
	p := httpx.WorkspacePrefix + "/agents/{agent_id}/versions"
	number := []string{"number"}
	on(request{}).Get(p, w.ListAgentVersionsV1AgentsAgentIdVersionsGet)
	on(request{pathNumbers: number}).Get(p+"/{number}", w.GetAgentVersionV1AgentsAgentIdVersionsNumberGet)
	on(request{pathNumbers: number, query: skipMissingQuery}).
		Post(p+"/{number}/restore", w.RestoreAgentVersionV1AgentsAgentIdVersionsNumberRestorePost)
}

func mapVersionError(err error) (*httpx.Error, bool) {
	var missing *service.VersionMissingError
	if errors.As(err, &missing) {
		return httpx.NewError(http.StatusConflict, "version_incomplete", missing.Error()).With("missing", missingJSON(missing.Missing)), true
	}
	return nil, false
}

func missingJSON(ms []service.Missing) []any {
	out := make([]any, len(ms))
	for i, m := range ms {
		out[i] = wirejson.Object{{Key: "kind", Value: m.Kind}, {Key: "id", Value: m.ID}, {Key: "name", Value: m.Name}}
	}
	return out
}

// versionJSON is AgentVersionSummary in its field order.
func versionJSON(v domain.Version, current bool) wirejson.Object {
	changes := make([]any, len(v.Changes))
	for i, c := range v.Changes {
		changes[i] = c
	}
	var restored any
	if v.RestoredFrom != nil {
		restored = int64(*v.RestoredFrom)
	}
	return wirejson.Object{
		{Key: "number", Value: int64(v.Number)}, {Key: "current", Value: current}, {Key: "origin", Value: v.Origin},
		{Key: "changes", Value: changes}, {Key: "restored_from", Value: restored}, {Key: "created_by", Value: v.CreatedBy},
		{Key: "acting_agent_id", Value: orNil(v.ActingAgentID)}, {Key: "created_at", Value: skillUTCISO(v.CreatedAt)},
	}
}

func (s *Server) ListAgentVersionsV1AgentsAgentIdVersionsGet(ctx context.Context, rq gen.ListAgentVersionsV1AgentsAgentIdVersionsGetRequestObject) (gen.ListAgentVersionsV1AgentsAgentIdVersionsGetResponseObject, error) {
	c, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	vs, err := s.svc.Versions(ctx, c, rq.AgentId)
	if err != nil {
		return nil, err
	}
	out := make([]any, len(vs))
	for i, v := range vs {
		out[i] = versionJSON(v, i == 0)
	}
	return ok(out), nil
}

func (s *Server) GetAgentVersionV1AgentsAgentIdVersionsNumberGet(ctx context.Context, rq gen.GetAgentVersionV1AgentsAgentIdVersionsNumberGetRequestObject) (gen.GetAgentVersionV1AgentsAgentIdVersionsNumberGetResponseObject, error) {
	c, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	v, err := s.svc.Version(ctx, c, rq.AgentId, rq.Number)
	if err != nil {
		return nil, err
	}
	kinds, err := s.svc.ToolKinds(ctx, c.Workspace, v.Tools)
	if err != nil {
		return nil, err
	}
	spec := v.Spec
	tools := make([]any, len(v.Tools))
	for i, t := range v.Tools {
		tools[i] = service.ToolView(t, kinds)
	}
	skills := make([]any, len(spec.Skills))
	for i, sk := range spec.Skills {
		skills[i] = wirejson.Object{{Key: "id", Value: sk.ID}, {Key: "name", Value: sk.Name}, {Key: "version_id", Value: orNil(sk.VersionID)}}
	}
	var tokens any
	if spec.ReasoningMaxTokens != nil {
		tokens = int64(*spec.ReasoningMaxTokens)
	}
	return ok(append(versionJSON(v.Version, v.Current), wirejson.Object{
		{Key: "instruction", Value: orNil(spec.Instruction)}, {Key: "model_id", Value: orNil(spec.ModelID)},
		{Key: "client_id", Value: orNil(spec.ClientID)}, {Key: "agent_type", Value: spec.AgentType},
		{Key: "planning", Value: spec.Planning != nil && *spec.Planning}, {Key: "a2ui_enabled", Value: spec.A2UIEnabled != nil && *spec.A2UIEnabled},
		{Key: "reasoning_effort", Value: orNil(spec.ReasoningEffort)}, {Key: "reasoning_max_tokens", Value: tokens},
		{Key: "answer_check", Value: answerCheckJSON(spec.AnswerCheck)}, {Key: "tools", Value: tools}, {Key: "skills", Value: skills},
		{Key: "missing", Value: missingJSON(v.Missing)},
	}...)), nil
}

func (s *Server) RestoreAgentVersionV1AgentsAgentIdVersionsNumberRestorePost(ctx context.Context, rq gen.RestoreAgentVersionV1AgentsAgentIdVersionsNumberRestorePostRequestObject) (gen.RestoreAgentVersionV1AgentsAgentIdVersionsNumberRestorePostResponseObject, error) {
	c, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	v, err := s.svc.RestoreVersion(ctx, c, rq.AgentId, rq.Number, areaInput[versionInput](ctx).skipMissing)
	if err != nil {
		return nil, err
	}
	body, err := s.oneAgentJSON(ctx, c, v, true)
	if err != nil {
		return nil, err
	}
	return ok(body), nil
}

func (x response) VisitListAgentVersionsV1AgentsAgentIdVersionsGetResponse(w http.ResponseWriter) error {
	return x.visit(w)
}
func (x response) VisitGetAgentVersionV1AgentsAgentIdVersionsNumberGetResponse(w http.ResponseWriter) error {
	return x.visit(w)
}
func (x response) VisitRestoreAgentVersionV1AgentsAgentIdVersionsNumberRestorePostResponse(w http.ResponseWriter) error {
	return x.visit(w)
}
