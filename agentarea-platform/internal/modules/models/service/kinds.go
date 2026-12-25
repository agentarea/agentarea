package service

import (
	"context"
	"fmt"
	"slices"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/models/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/models/store"
)

var (
	_ api.ModelKinds    = (*Service)(nil)
	_ api.InstanceNames = (*Service)(nil)
)

// ModelKind is AgentService._model_instance_kind's read: instance.model_spec.kind.
func (s *Service) ModelKind(ctx context.Context, ws scope.Workspace, id string) (string, bool, error) {
	u, err := uuid.Parse(id)
	if err != nil {
		return "", false, nil
	}
	v, ok, err := s.instanceView(ctx, ws, u)
	if err != nil || !ok {
		return "", false, err
	}
	if v.Model == nil {
		return "", false, fmt.Errorf("model instance %s: model spec %s is not visible to the workspace", id, v.ModelSpecID)
	}
	return v.Model.Kind, true, nil
}

// InstanceName is the instance's own name, its model's name, its kind and the reasoning levels it takes.
func (s *Service) InstanceName(ctx context.Context, ws scope.Workspace, id string) (api.InstanceName, bool, error) {
	u, err := uuid.Parse(id)
	if err != nil {
		return api.InstanceName{}, false, nil
	}
	v, ok, err := s.instanceView(ctx, ws, u)
	if err != nil || !ok {
		return api.InstanceName{}, false, err
	}
	if v.Model == nil {
		return api.InstanceName{}, false, fmt.Errorf("model instance %s: model spec %s is not visible to the workspace", id, v.ModelSpecID)
	}
	levels := v.Model.ReasoningEfforts
	if len(levels) == 0 && v.Provider != nil {
		levels = v.Provider.ReasoningEfforts
	}
	return api.InstanceName{ID: v.ID, Name: v.Name, ModelName: v.Model.ModelName, Kind: v.Model.Kind, ReasoningLevels: levels, SignedIn: signedIn(v)}, true, nil
}

// DefaultChatModel is the chat model a workspace's platform agent starts on:
// a platform model tagged default when the workspace sees one, else the
// newest active chat instance it sees. found is false when it sees none.
func (s *Service) DefaultChatModel(ctx context.Context, ws scope.Workspace) (string, bool, error) {
	sess, release, err := s.d.DB.Read(ctx, ws)
	if err != nil {
		return "", false, err
	}
	defer release()
	active := true
	ins, err := s.st.Instances(ctx, sess, store.InstanceFilter{IsActive: &active})
	if err != nil {
		return "", false, err
	}
	views, err := s.instanceViews(ctx, sess, ws, ins)
	if err != nil {
		return "", false, err
	}
	first := ""
	for _, v := range views {
		if v.Model == nil || v.Model.Kind != "chat" {
			continue
		}
		if slices.Contains(v.Tags, "default") {
			return v.ID, true, nil
		}
		if first == "" {
			first = v.ID
		}
	}
	return first, first != "", nil
}
