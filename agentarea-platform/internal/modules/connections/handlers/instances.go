package handlers

import (
	"errors"
	"net/http"
	"strings"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/service"
)

// instanceError maps the instance routes' errors: MCPValidationError is 422
// with its errors listed, an unfinished runtime retirement 409 or 503 to retry.
func instanceError(err error) (*httpx.Error, bool) {
	var si *domain.SpecInvalid
	var rr *service.RuntimeRetirementError
	switch {
	case errors.As(err, &si):
		list := make([]any, len(si.Errors))
		for i, e := range si.Errors {
			list[i] = e
		}
		return httpx.HTTPError(http.StatusUnprocessableEntity, strings.Join(si.Errors, "; ")).With("errors", list), true
	case errors.As(err, &rr):
		status := http.StatusServiceUnavailable
		if rr.Conflict {
			status = http.StatusConflict
		}
		return httpx.HTTPError(status, rr.Msg).WithHeader("Retry-After", "1"), true
	}
	return nil, false
}

func anyOrNil(m map[string]any) any {
	if m == nil {
		return nil
	}
	return m
}

// shownVerification is an MCP server's verification as a response shows it:
// a bundle's derived from its members, else the stored payload, else the
// default for one never verified.
func shownVerification(v service.InstanceView) any {
	if v.Verification != nil {
		return *v.Verification
	}
	if v.Instance.VerificationRaw == nil {
		return domain.DefaultVerification()
	}
	return v.Instance.VerificationRaw
}

// instanceJSON is MCPServerInstanceResponse in its field order.
func instanceJSON(v service.InstanceView) wirejson.Object {
	i := v.Instance
	verification := shownVerification(v)
	var tools any
	if i.ToolsSet {
		tools = i.Tools
	}
	return wirejson.Object{
		{Key: "id", Value: i.ID},
		{Key: "name", Value: i.Name},
		{Key: "slug", Value: orNil(i.Slug)},
		{Key: "description", Value: orNil(i.Description)},
		{Key: "server_spec_id", Value: i.ServerSpecID},
		{Key: "transport", Value: i.Transport},
		{Key: "json_spec", Value: domain.MaskedSpec(i.JSONSpec, v.SecretNames)},
		{Key: "verification", Value: verification},
		{Key: "last_dispatch", Value: anyOrNil(i.LastDispatch)},
		{Key: "tools", Value: tools},
		{Key: "events", Value: anyOrNil(i.Events)},
		{Key: "auth_config_id", Value: orNil(i.AuthConfigID)},
		{Key: "managed_by", Value: orNil(i.ManagedBy)},
		{Key: "cost", Value: anyOrNil(i.Cost)},
		{Key: "run_on", Value: i.RunOn},
		{Key: "dataplane_id", Value: orNil(i.DataplaneID)},
		{Key: "personal", Value: v.Sharing.Personal},
		{Key: "is_owner", Value: v.Sharing.IsOwner},
		{Key: "created_at", Value: utcISO(i.CreatedAt)},
		{Key: "updated_at", Value: utcISO(i.UpdatedAt)},
	}
}

func toolPoliciesJSON(ps []service.ToolPolicy) []any {
	out := make([]any, 0, len(ps))
	for _, p := range ps {
		out = append(out, wirejson.Object{{Key: "name", Value: p.Name}, {Key: "default", Value: p.Default},
			{Key: "effective", Value: p.Effective}, {Key: "reason", Value: orNil(p.Reason)}})
	}
	return out
}

func stringsOrNil(l []string) any {
	if l == nil {
		return nil
	}
	return l
}

// created is 201, or 202 for a container MCP server still verifying.
func created(v service.InstanceView) int {
	if domain.IsContainer(v.Instance.Transport) {
		return http.StatusAccepted
	}
	return http.StatusCreated
}
