package handlers

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authz"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/service"
)

// toolRefusal is the text a tool refusal carries: require_permission's detail.
func toolRefusal(err error) error {
	if errors.Is(err, authz.ErrDenied) {
		return errors.New("Permission denied") //nolint:staticcheck // Python's detail
	}
	return err
}

// requireOn is the tool layer's requires(action, resource, id_param): the
// argument must be a UUID, and the caller must hold action on it.
func requireOn(ctx context.Context, svc *service.Service, c authn.Caller, action, resourceType, param, raw string) (uuid.UUID, error) {
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, errors.New(param + " must be a UUID")
	}
	if err := svc.Require(ctx, c, action, resourceType, id.String()); err != nil {
		return uuid.Nil, toolRefusal(err)
	}
	return id, nil
}

// toolDocument decodes a tool's document as a request body is decoded.
func toolDocument(doc json.RawMessage) (wirejson.Object, error) {
	v, err := wirejson.Unmarshal(doc)
	if err != nil {
		return nil, err
	}
	o, ok := v.(wirejson.Object)
	if !ok {
		return nil, errors.New("the document is not an object")
	}
	return o, nil
}

// checkedInput runs a REST body's input validation over o.
func checkedInput(o wirejson.Object, parse func(any, *input, *[]httpx.FieldError) any) (input, error) {
	var in input
	var fes []httpx.FieldError
	parse(o, &in, &fes)
	return in, httpx.Validation(fes...)
}

func notFoundAs(err, as error) error {
	var nf *domain.NotFound
	if errors.As(err, &nf) {
		return as
	}
	return err
}
