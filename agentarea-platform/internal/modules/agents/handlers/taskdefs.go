package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"unicode/utf8"

	"github.com/google/uuid"

	gen "github.com/agentarea/agentarea/agentarea-platform/api/openapi/agents"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/service"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/agents/store"
)

const (
	taskDefMaxListLimit   = 1000
	taskDefMaxName        = 255
	taskDefMaxDescription = service.TaskDefMaxDescription
)

// taskDefInput is what a task definition route validated to.
type taskDefInput struct {
	agentID    *uuid.UUID
	limit      int32
	create     service.TaskDefCreate
	patch      service.TaskDefPatch
	parameters wirejson.Object
}

func taskDefListQuery(q map[string][]string, in *input, errs *[]httpx.FieldError) {
	ti := taskDefInput{limit: 100}
	if v, ok := clientLast(q, "agent_id"); ok {
		if id, fe := httpx.ValidateUUID(v, "query", "agent_id"); fe != nil {
			*errs = append(*errs, *fe)
		} else {
			u := uuid.MustParse(id)
			ti.agentID = &u
		}
	}
	if v, ok := clientLast(q, "limit"); ok {
		n, fe := httpx.ValidateInt(v, httpx.IntBounds{Ge: 1, HasGe: true, Le: taskDefMaxListLimit, HasLe: true}, "query", "limit")
		if fe != nil {
			*errs = append(*errs, *fe)
		} else {
			ti.limit = int32(n)
		}
	}
	in.area = ti
}

// taskDefText is a str field with _require_text: bounds first, then stripped and refused when blank.
func taskDefText(o wirejson.Object, key string, maxLen int, nullable bool, errs *[]httpx.FieldError) (*string, bool) {
	v, set := str(o, key, 1, maxLen, nullable, errs)
	if v == nil {
		return nil, set
	}
	s := pyStrip(*v)
	if s == "" {
		*errs = append(*errs, httpx.ValueError("must not be blank", "body", key))
		return nil, set
	}
	return &s, set
}

// at is loc with more under it, in a slice of its own.
func at(loc []any, more ...any) []any { return append(slices.Clip(loc), more...) }

// taskDefParameters is a dict[str, Any] parameters field and its validators; ok when it validated.
func taskDefParameters(o wirejson.Object, nullable bool, errs *[]httpx.FieldError) (params wirejson.Object, set, ok bool) {
	return parametersAt(o, nullable, []any{"body"}, errs)
}

func parametersAt(o wirejson.Object, nullable bool, loc []any, errs *[]httpx.FieldError) (params wirejson.Object, set, ok bool) {
	v, present := o.Get("parameters")
	if !present {
		return nil, false, true
	}
	if v == nil && nullable {
		return nil, true, true
	}
	p, isObj := v.(wirejson.Object)
	if !isObj {
		*errs = append(*errs, httpx.DictType(at(loc, "parameters")...))
		return nil, true, false
	}
	keys := make([]string, len(p))
	for i, m := range p {
		keys[i] = m.Key
	}
	if msg := domain.TaskDefCheckParameters(keys, p.Get); msg != "" {
		*errs = append(*errs, httpx.ValueError(msg, at(loc, "parameters")...))
		return nil, true, false
	}
	return p, true, true
}

func taskDefAgentID(o wirejson.Object, nullable bool, errs *[]httpx.FieldError) (*uuid.UUID, bool) {
	v, present := o.Get("agent_id")
	if !present {
		return nil, false
	}
	if v == nil && !nullable {
		*errs = append(*errs, httpx.FieldError{Type: "uuid_type", Loc: []any{"body", "agent_id"}, Msg: "UUID input should be a string, bytes or UUID object"})
		return nil, true
	}
	id, set := uuidField(o, "agent_id", errs)
	if id == nil {
		return nil, set
	}
	u := uuid.MustParse(*id)
	return &u, set
}

// taskDefAcceptance is a TaskAcceptance field: agent_id a UUID, repairs an integer from 0 to
// service.TaskAcceptanceMaxRepairs that is service.TaskAcceptanceDefaultRepairs when left out. The agent
// is checked against the workspace by the service. A null value is set and nil.
func taskDefAcceptance(o wirejson.Object, errs *[]httpx.FieldError) (a *api.TaskAcceptance, set, ok bool) {
	return acceptanceAt(o, []any{"body"}, errs)
}

func acceptanceAt(o wirejson.Object, loc []any, errs *[]httpx.FieldError) (a *api.TaskAcceptance, set, ok bool) {
	loc = at(loc, "acceptance")
	v, present := o.Get("acceptance")
	if !present {
		return nil, false, true
	}
	if v == nil {
		return nil, true, true
	}
	ao, isObj := v.(wirejson.Object)
	if !isObj {
		*errs = append(*errs, httpx.ModelAttributesType(loc...))
		return nil, true, false
	}
	out := api.TaskAcceptance{Repairs: service.TaskAcceptanceDefaultRepairs}
	valid := true
	av, has := ao.Get("agent_id")
	switch s, isStr := av.(string); {
	case !has:
		*errs = append(*errs, httpx.Missing(at(loc, "agent_id")...))
		valid = false
	case !isStr:
		*errs = append(*errs, httpx.FieldError{Type: "uuid_type", Loc: at(loc, "agent_id"), Msg: "UUID input should be a string, bytes or UUID object"})
		valid = false
	default:
		id, fe := httpx.ValidateUUID(s, at(loc, "agent_id")...)
		if fe != nil {
			*errs = append(*errs, *fe)
			valid = false
		}
		out.AgentID = id
	}
	if rv, has := ao.Get("repairs"); has {
		n, isNum := rv.(json.Number)
		i, err := n.Int64()
		switch {
		case !isNum:
			*errs = append(*errs, httpx.IntType(at(loc, "repairs")...))
			valid = false
		case err != nil:
			*errs = append(*errs, httpx.IntParsing(at(loc, "repairs")...))
			valid = false
		case i < 0:
			*errs = append(*errs, httpx.GreaterThanEqual(0, at(loc, "repairs")...))
			valid = false
		case i > service.TaskAcceptanceMaxRepairs:
			*errs = append(*errs, httpx.LessThanEqual(service.TaskAcceptanceMaxRepairs, at(loc, "repairs")...))
			valid = false
		default:
			out.Repairs = int(i)
		}
	}
	for _, m := range ao {
		if m.Key != "agent_id" && m.Key != "repairs" {
			*errs = append(*errs, httpx.ExtraForbidden(at(loc, m.Key)...))
			valid = false
		}
	}
	if !valid {
		return nil, true, false
	}
	return &out, true, true
}

// taskDefSteps is a list of TaskStep: a key, either a task_definition_id or an agent_id with a
// description, parameters and acceptance, and after, a list of step keys. How the steps fit together
// is checked by the service. A null value is set and empty.
func taskDefSteps(o wirejson.Object, errs *[]httpx.FieldError) (steps []api.TaskStep, set, ok bool) {
	v, present := o.Get("steps")
	if !present || v == nil {
		return nil, present, true
	}
	list, isList := v.([]any)
	if !isList {
		*errs = append(*errs, httpx.ListType("body", "steps"))
		return nil, true, false
	}
	before := len(*errs)
	for i, item := range list {
		loc := []any{"body", "steps", i}
		so, isObj := item.(wirejson.Object)
		if !isObj {
			*errs = append(*errs, httpx.ModelAttributesType(loc...))
			continue
		}
		steps = append(steps, taskStep(so, loc, errs))
	}
	return steps, true, len(*errs) == before
}

func taskStep(o wirejson.Object, loc []any, errs *[]httpx.FieldError) api.TaskStep {
	var s api.TaskStep
	for _, f := range []struct {
		key string
		dst *string
	}{{"key", &s.Key}, {"task_definition_id", &s.TaskDefinitionID}, {"agent_id", &s.AgentID}, {"description", &s.Description}} {
		v, has := o.Get(f.key)
		str, isStr := v.(string)
		switch {
		case isStr:
			*f.dst = str
		case f.key == "key" && !has:
			*errs = append(*errs, httpx.Missing(at(loc, f.key)...))
		case f.key == "key" || v != nil:
			*errs = append(*errs, httpx.StringType(at(loc, f.key)...))
		}
	}
	for _, id := range [][2]string{{"task_definition_id", s.TaskDefinitionID}, {"agent_id", s.AgentID}} {
		if id[1] == "" {
			continue
		}
		if _, fe := httpx.ValidateUUID(id[1], at(loc, id[0])...); fe != nil {
			*errs = append(*errs, *fe)
		}
	}
	if s.Description = pyStrip(s.Description); utf8.RuneCountInString(s.Description) > taskDefMaxDescription {
		*errs = append(*errs, httpx.StringTooLong(taskDefMaxDescription, at(loc, "description")...))
	}
	if p, _, ok := parametersAt(o, true, loc, errs); ok && len(p) > 0 {
		raw, err := taskDefStored(p)
		if err != nil {
			*errs = append(*errs, httpx.DictType(at(loc, "parameters")...))
		}
		s.Parameters = raw
	}
	s.Acceptance, _, _ = acceptanceAt(o, loc, errs)
	if v, has := o.Get("after"); has && v != nil {
		keys, isKeys := v.([]any)
		if !isKeys {
			*errs = append(*errs, httpx.ListType(at(loc, "after")...))
		}
		for j, k := range keys {
			str, isStr := k.(string)
			if !isStr {
				*errs = append(*errs, httpx.StringType(at(loc, "after", j)...))
			}
			s.After = append(s.After, str)
		}
	}
	known := []string{"key", "task_definition_id", "agent_id", "description", "parameters", "acceptance", "after"}
	for _, m := range o {
		if !slices.Contains(known, m.Key) {
			*errs = append(*errs, httpx.ExtraForbidden(at(loc, m.Key)...))
		}
	}
	return s
}

func acceptanceObject(a api.TaskAcceptance) wirejson.Object {
	return wirejson.Object{{Key: "agent_id", Value: a.AgentID}, {Key: "repairs", Value: int64(a.Repairs)}}
}

// taskStepJSON is a TaskStep as the API shows it: the fields of the kind of step it is.
func taskStepJSON(s api.TaskStep) (wirejson.Object, error) {
	out := wirejson.Object{{Key: "key", Value: s.Key}}
	if s.TaskDefinitionID != "" {
		out = append(out, wirejson.Member{Key: "task_definition_id", Value: s.TaskDefinitionID})
	} else {
		out = append(out, wirejson.Member{Key: "agent_id", Value: s.AgentID}, wirejson.Member{Key: "description", Value: s.Description})
	}
	if len(s.Parameters) > 0 {
		params, err := wirejson.Unmarshal(s.Parameters)
		if err != nil {
			return nil, err
		}
		out = append(out, wirejson.Member{Key: "parameters", Value: params})
	}
	if s.Acceptance != nil {
		out = append(out, wirejson.Member{Key: "acceptance", Value: acceptanceObject(*s.Acceptance)})
	}
	after := make([]any, len(s.After))
	for i, k := range s.After {
		after[i] = k
	}
	return append(out, wirejson.Member{Key: "after", Value: after}), nil
}

func taskDefStored(p wirejson.Object) ([]byte, error) {
	return wirejson.Marshal(p, wirejson.Dumps)
}

// taskDefCreateBody is TaskDefinitionCreate (extra="forbid").
func taskDefCreateBody(v any, in *input, errs *[]httpx.FieldError) {
	o, ok := model(v, errs)
	if !ok {
		return
	}
	var ti taskDefInput
	if name, set := taskDefText(o, "name", taskDefMaxName, false, errs); !set {
		*errs = append(*errs, httpx.Missing("body", "name"))
	} else if name != nil {
		ti.create.Name = *name
	}
	if d, set := taskDefText(o, "description", taskDefMaxDescription, false, errs); !set {
		*errs = append(*errs, httpx.Missing("body", "description"))
	} else if d != nil {
		ti.create.Description = *d
	}
	if id, set := taskDefAgentID(o, false, errs); !set {
		*errs = append(*errs, httpx.Missing("body", "agent_id"))
	} else if id != nil {
		ti.create.AgentID = *id
	}
	if p, _, ok := taskDefParameters(o, false, errs); ok {
		if p == nil {
			p = wirejson.Object{}
		}
		raw, err := taskDefStored(p)
		if err != nil {
			*errs = append(*errs, httpx.DictType("body", "parameters"))
		}
		ti.create.Parameters = raw
	}
	if a, _, ok := taskDefAcceptance(o, errs); ok {
		ti.create.Acceptance = a
	}
	if steps, _, ok := taskDefSteps(o, errs); ok {
		ti.create.Steps = steps
	}
	extraForbidden(o, []string{"name", "description", "agent_id", "parameters", "acceptance", "steps"}, errs)
	in.area = ti
}

// taskDefUpdateBody is TaskDefinitionUpdate (extra="forbid"); a field may be left out, never set to null.
func taskDefUpdateBody(v any, in *input, errs *[]httpx.FieldError) {
	o, ok := model(v, errs)
	if !ok {
		return
	}
	var ti taskDefInput
	if !clientNotNull(o, "name", errs) {
		ti.patch.Name, _ = taskDefText(o, "name", taskDefMaxName, false, errs)
	}
	if !clientNotNull(o, "description", errs) {
		ti.patch.Description, _ = taskDefText(o, "description", taskDefMaxDescription, false, errs)
	}
	if !clientNotNull(o, "agent_id", errs) {
		ti.patch.AgentID, _ = taskDefAgentID(o, false, errs)
	}
	if a, set, ok := taskDefAcceptance(o, errs); ok {
		ti.patch.Acceptance, ti.patch.ClearAcceptance = a, set && a == nil
	}
	if steps, set, ok := taskDefSteps(o, errs); ok {
		ti.patch.Steps, ti.patch.SetSteps = steps, set
	}
	if clientNotNull(o, "parameters", errs) {
		extraForbidden(o, []string{"name", "description", "agent_id", "parameters", "acceptance", "steps"}, errs)
		in.area = ti
		return
	}
	if p, _, ok := taskDefParameters(o, false, errs); ok && p != nil {
		raw, err := taskDefStored(p)
		if err != nil {
			*errs = append(*errs, httpx.DictType("body", "parameters"))
		}
		ti.patch.Parameters = raw
	}
	extraForbidden(o, []string{"name", "description", "agent_id", "parameters", "acceptance", "steps"}, errs)
	in.area = ti
}

// taskDefRunBody is TaskDefinitionRun | None (extra="forbid").
func taskDefRunBody(v any, in *input, errs *[]httpx.FieldError) {
	if v == nil {
		return
	}
	o, ok := model(v, errs)
	if !ok {
		return
	}
	var ti taskDefInput
	if p, _, ok := taskDefParameters(o, true, errs); ok {
		ti.parameters = p
	}
	extraForbidden(o, []string{"parameters"}, errs)
	in.area = ti
}

// taskDefJSON is TaskDefinitionResponse.
func taskDefJSON(d store.TaskDefRow) (wirejson.Object, error) {
	var params any = wirejson.Object{}
	if len(d.Parameters) > 0 {
		v, err := wirejson.Unmarshal(d.Parameters)
		if err != nil {
			return nil, err
		}
		if v != nil {
			params = v
		}
	}
	out := wirejson.Object{
		{Key: "id", Value: d.ID.String()}, {Key: "name", Value: d.Name}, {Key: "description", Value: d.Description},
		{Key: "agent_id", Value: d.AgentID.String()}, {Key: "parameters", Value: params}, {Key: "created_by", Value: d.CreatedBy},
		{Key: "created_at", Value: domain.TaskDefISOZ(d.CreatedAt)}, {Key: "updated_at", Value: domain.TaskDefISOZ(d.UpdatedAt)},
	}
	a, err := api.DecodeTaskAcceptance(d.Acceptance)
	if err != nil {
		return nil, err
	}
	if a != nil {
		out = append(out, wirejson.Member{Key: "acceptance", Value: acceptanceObject(*a)})
	}
	steps, err := api.DecodeTaskSteps(d.Steps)
	if err != nil {
		return nil, err
	}
	if len(steps) > 0 {
		list := make([]any, len(steps))
		for i, s := range steps {
			if list[i], err = taskStepJSON(s); err != nil {
				return nil, err
			}
		}
		out = append(out, wirejson.Member{Key: "steps", Value: list})
	}
	return out, nil
}

func taskDefResponse(status int, d store.TaskDefRow, err error) (response, error) {
	if err != nil {
		return response{}, err
	}
	body, err := taskDefJSON(d)
	if err != nil {
		return response{}, err
	}
	return response{status: status, body: body}, nil
}

func (s *Server) ListTaskDefinitionsV1TaskDefinitionsGet(ctx context.Context, _ gen.ListTaskDefinitionsV1TaskDefinitionsGetRequestObject) (gen.ListTaskDefinitionsV1TaskDefinitionsGetResponseObject, error) {
	c, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	in := areaInput[taskDefInput](ctx)
	rows, err := s.ext.TaskDefs.List(ctx, c, in.agentID, in.limit)
	if err != nil {
		return nil, err
	}
	out := make([]any, len(rows))
	for i, d := range rows {
		if out[i], err = taskDefJSON(d); err != nil {
			return nil, err
		}
	}
	return ok(out), nil
}

func (s *Server) CreateTaskDefinitionV1TaskDefinitionsPost(ctx context.Context, _ gen.CreateTaskDefinitionV1TaskDefinitionsPostRequestObject) (gen.CreateTaskDefinitionV1TaskDefinitionsPostResponseObject, error) {
	c, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	d, err := s.ext.TaskDefs.Create(ctx, c, areaInput[taskDefInput](ctx).create)
	return taskDefResponse(http.StatusCreated, d, err)
}

func (s *Server) GetTaskDefinitionV1TaskDefinitionsDefinitionIdGet(ctx context.Context, rq gen.GetTaskDefinitionV1TaskDefinitionsDefinitionIdGetRequestObject) (gen.GetTaskDefinitionV1TaskDefinitionsDefinitionIdGetResponseObject, error) {
	c, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	d, err := s.ext.TaskDefs.Get(ctx, c, rq.DefinitionId)
	return taskDefResponse(http.StatusOK, d, err)
}

func (s *Server) UpdateTaskDefinitionV1TaskDefinitionsDefinitionIdPut(ctx context.Context, rq gen.UpdateTaskDefinitionV1TaskDefinitionsDefinitionIdPutRequestObject) (gen.UpdateTaskDefinitionV1TaskDefinitionsDefinitionIdPutResponseObject, error) {
	c, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	d, err := s.ext.TaskDefs.Update(ctx, c, rq.DefinitionId, areaInput[taskDefInput](ctx).patch)
	return taskDefResponse(http.StatusOK, d, err)
}

func (s *Server) DeleteTaskDefinitionV1TaskDefinitionsDefinitionIdDelete(ctx context.Context, rq gen.DeleteTaskDefinitionV1TaskDefinitionsDefinitionIdDeleteRequestObject) (gen.DeleteTaskDefinitionV1TaskDefinitionsDefinitionIdDeleteResponseObject, error) {
	c, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	deleted, err := s.ext.TaskDefs.Delete(ctx, c, rq.DefinitionId)
	if err != nil {
		return nil, err
	}
	if !deleted {
		return nil, httpx.HTTPError(http.StatusNotFound, "Task definition "+rq.DefinitionId.String()+" not found")
	}
	return noContent(), nil
}

func (s *Server) RunTaskDefinitionV1TaskDefinitionsDefinitionIdRunPost(ctx context.Context, rq gen.RunTaskDefinitionV1TaskDefinitionsDefinitionIdRunPostRequestObject) (gen.RunTaskDefinitionV1TaskDefinitionsDefinitionIdRunPostResponseObject, error) {
	c, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	body, err := s.ext.TaskDefs.Run(ctx, c, rq.DefinitionId, areaInput[taskDefInput](ctx).parameters, "api")
	if err != nil {
		return nil, err
	}
	return response{status: http.StatusCreated, body: body}, nil
}
