package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/authn"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/api"
)

// Artifacts is runs_list_artifacts: what the run published, as the task's
// artifacts route lists it, each signed for a download that needs no token.
func (p PlatformRuns) Artifacts(ctx context.Context, c authn.Caller, runID string, ttl time.Duration) (api.RunArtifacts, error) {
	if p.s.d.Workspaces == nil || p.s.d.TaskFiles == nil {
		return api.RunArtifacts{}, errors.New("run artifacts cannot be signed: this deployment has no task workspace")
	}
	t, err := p.task(ctx, c, runID)
	if err != nil {
		return api.RunArtifacts{}, err
	}
	items, err := p.s.taskArtifacts(ctx, c.Workspace, t, t.ID)
	if err != nil {
		return api.RunArtifacts{}, err
	}
	files, _ := artifactsOf(t, t.ID)
	out := api.RunArtifacts{
		RunID:     t.ID,
		WebURL:    strings.TrimRight(p.s.d.AppURL, "/") + "/w/" + c.Workspace.Slug() + "/tasks/" + t.ID + "/artifacts",
		Artifacts: make([]api.RunArtifact, 0, len(items)),
	}
	for _, a := range items {
		signed, err := p.s.d.Workspaces.ArtifactURL(ctx, c.Workspace.ID(), files, a.ID, ttl)
		if err != nil {
			return api.RunArtifacts{}, err
		}
		out.Artifacts = append(out.Artifacts, api.RunArtifact{
			ID: a.ID, Path: a.Path, Name: a.Name, Size: a.Size,
			ContentType: optional(a.ContentType), SHA256: optional(a.SHA256),
			URL: signed.URL, ExpiresIn: int(ttl.Seconds()),
		})
	}
	return out, nil
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
