package service

import (
	"bytes"
	"context"
	"encoding/json"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/catalog/api"
)

var _ api.APIItems = (*Service)(nil)

// APIItem is load_catalog_api_item.
func (s *Service) APIItem(ctx context.Context, ws scope.Workspace, id string) (api.APIItem, error) {
	sess, release, err := s.d.DB.Read(ctx, ws)
	if err != nil {
		return api.APIItem{}, err
	}
	defer release()
	it, ok, err := s.d.Registries.GetItem(ctx, sess, id)
	if err != nil {
		return api.APIItem{}, err
	}
	if !ok {
		return api.APIItem{}, api.ErrAPIItemNotFound
	}
	spec := map[string]any{}
	if len(it.Spec) > 0 && !bytes.Equal(it.Spec, []byte("null")) {
		dec := json.NewDecoder(bytes.NewReader(it.Spec))
		dec.UseNumber()
		var v any
		if err := dec.Decode(&v); err != nil {
			return api.APIItem{}, err
		}
		if m, isObj := v.(map[string]any); isObj {
			spec = m
		}
	}
	r, ok, err := s.d.Registries.Get(ctx, sess, it.RegistryID)
	if err != nil {
		return api.APIItem{}, err
	}
	if !ok || r.RegistryType != "mcp_servers" || spec["connection_type"] != "openapi" {
		return api.APIItem{}, api.ErrNotAPIItem
	}
	if !r.IsActive {
		return api.APIItem{}, api.ErrAPIItemRetired
	}
	return api.APIItem{ID: it.ID, ExternalID: it.ExternalID, Name: it.Name, Description: it.Description, Spec: spec}, nil
}

// ItemIcons implements api.APIItems.
func (s *Service) ItemIcons(ctx context.Context, ws scope.Workspace, ids []string) (map[string]string, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	sess, release, err := s.d.DB.Read(ctx, ws)
	if err != nil {
		return nil, err
	}
	defer release()
	return s.d.Registries.ItemIcons(ctx, sess, ids)
}
