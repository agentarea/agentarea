package service

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/money"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	governanceapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/governance/api"
	modelsapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/models/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
)

const appCallPurpose = "app"

// AppCall is a chat call an app makes over the API with one of the workspace's
// models, named by its instance's id or name or by the model's name.
type AppCall struct {
	Model           string
	Messages        []modelsapi.Message
	Tools           []modelsapi.ToolDefinition
	Temperature     *float64
	MaxTokens       *int
	ReasoningEffort string
	ResponseSchema  map[string]any
	ResponseStrict  bool
	CacheKey        string
	OnChunk         func(modelsapi.Chunk)
}

// AppModels are the models an app may call: the workspace's active chat models,
// without those on a person's own subscription, which is sold to that person alone.
func (s *Service) AppModels(ctx context.Context, ws scope.Workspace) ([]modelsapi.InstanceName, error) {
	if s.d.Directory == nil {
		return nil, errors.New("model calls of apps are not wired")
	}
	all, err := s.d.Directory.InstancesOfKind(ctx, ws, modelsapi.KindChat)
	if err != nil {
		return nil, err
	}
	out := make([]modelsapi.InstanceName, 0, len(all))
	for _, m := range all {
		if !m.SignedIn {
			out = append(out, m)
		}
	}
	return out, nil
}

// appModel is the instance ref names. Of several with one name it is the one added
// first, so a model added later never changes what a running app calls.
func (s *Service) appModel(ctx context.Context, ws scope.Workspace, ref string) (string, error) {
	models, err := s.AppModels(ctx, ws)
	if err != nil {
		return "", err
	}
	found := ""
	for _, m := range models {
		if m.ID == ref {
			return m.ID, nil
		}
		if m.Name == ref || m.ModelName == ref {
			found = m.ID
		}
	}
	if found != "" {
		return found, nil
	}
	return "", modelsapi.ErrNotFound
}

// ErrNoUsage: the provider ended the answer without saying what it used.
var ErrNoUsage = errors.New("the model provider ended the answer without reporting its token usage")

// imageTokens is what an image is held at: its URL's length says nothing of what it costs.
const imageTokens = 1600

// estimateAppCall is the most the call can cost, nil when the model is unpriced.
func estimateAppCall(in AppCall, maxTokens int, prices api.ModelPrices) *money.Decimal {
	images := 0
	messages := make([]modelsapi.Message, len(in.Messages))
	for i, m := range in.Messages {
		parts := make([]modelsapi.ContentPart, len(m.Parts))
		for j, part := range m.Parts {
			if part.ImageURL != "" {
				images++
				part.ImageURL = ""
			}
			parts[j] = part
		}
		m.Parts = parts
		messages[i] = m
	}
	v := estimateVendorCost(map[string]any{"messages": messages, "tools": in.Tools, "schema": in.ResponseSchema}, maxTokens, prices)
	if v != nil {
		total := v.Add(money.FromInt(int64(images * imageTokens)).Mul(*prices.Input))
		v = &total
	}
	return v
}

// CallModel makes an app's chat call: gated, held, charged and written to the ledger as a run's
// is, under the caps of the workspace and of the person whose key it is. The call goes on when the
// caller leaves: the provider bills what it generated, and only a finished call says how much.
func (s *Service) CallModel(ctx context.Context, ws scope.Workspace, who api.ModelCallFor, in AppCall) (modelsapi.Reply, error) {
	if s.d.Resolver == nil || s.d.Models == nil || s.d.Policies == nil {
		return modelsapi.Reply{}, errors.New("model calls of apps are not wired")
	}
	if who.UserID == "" {
		return modelsapi.Reply{}, errors.New("a model call of an app needs its user")
	}
	who.Purpose = appCallPurpose
	ctx = context.WithoutCancel(ctx)
	p := Principal{WorkspaceID: ws.ID(), UserID: who.UserID}
	id, err := s.appModel(ctx, ws, in.Model)
	if err != nil {
		return modelsapi.Reply{}, err
	}
	model, err := s.d.Resolver.Model(ctx, modelsapi.Principal(p), id)
	if err != nil {
		return modelsapi.Reply{}, err
	}
	resolved, err := s.d.Policies.Resolve(ctx, governanceapi.RunPrincipal{Workspace: ws, UserID: p.UserID}, nil)
	if err != nil {
		return modelsapi.Reply{}, err
	}
	policy := toRunPolicy(resolved)
	if err := s.gateModelCall(ctx, p, model, policy); err != nil {
		return modelsapi.Reply{}, err
	}
	maxTokens, err := maxTokensFor(in.MaxTokens, model.MaxOutputTokens, policy)
	if err != nil {
		return modelsapi.Reply{}, err
	}
	call := modelCall{Model: model.ModelName}
	if err := s.refuseAtSpendCap(ctx, p, nil, call); err != nil {
		return modelsapi.Reply{}, err
	}
	unpriced := model.Prices.Input == nil || model.Prices.Output == nil
	if err := s.refuseUnpricedUnderCap(ctx, p, nil, call, model, unpriced); err != nil {
		return modelsapi.Reply{}, err
	}
	f, err := s.holdModelCall(ctx, p, model, estimateAppCall(in, maxTokens, model.Prices), "app:"+strings.ReplaceAll(uuid.NewString(), "-", ""))
	if err != nil {
		return modelsapi.Reply{}, err
	}
	reply, err := s.d.Models.Call(ctx, modelsapi.Principal(p), modelsapi.Call{
		Model: model, Messages: in.Messages, Tools: in.Tools, Temperature: in.Temperature, MaxTokens: maxTokens,
		ReasoningEffort: in.ReasoningEffort, ResponseSchema: in.ResponseSchema, ResponseStrict: in.ResponseStrict, CacheKey: in.CacheKey,
		Funded: f.platformFunded, OnChunk: in.OnChunk,
	})
	if err == nil && reply.Usage.Total <= 0 {
		// As in a run: an answer cut off, or one no cap can count, is no answer.
		err = ErrNoUsage
	}
	if err != nil {
		s.d.Log.ErrorContext(ctx, "an app's model call failed", "model", model.ModelID, "api_key_id", who.APIKeyID, "error", err)
		reportPlatformRefusal(ctx, s.d.Log, p, model, "", err)
		s.releaseHold(ctx, f, "the app's model call did not complete")
		return modelsapi.Reply{}, err
	}
	charge, err := s.chargeModelCall(ctx, f, reply.ProviderCostUSD)
	if err != nil {
		return modelsapi.Reply{}, err
	}
	if err := s.recordOneShot(ctx, ws, who, model, charge, &reply.ProviderCostUSD); err != nil {
		return modelsapi.Reply{}, err
	}
	return reply, nil
}
