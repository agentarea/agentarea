package service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/db"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/scope"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/runs/store"
	sandboxapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/api"
)

type publishedArtifacts struct {
	sandboxapi.TaskFiles
	listed []string
}

func (p *publishedArtifacts) Artifacts(_ context.Context, _, taskID string) ([]sandboxapi.TaskArtifact, error) {
	p.listed = append(p.listed, taskID)
	return []sandboxapi.TaskArtifact{
		{ID: "art_1", Path: "outputs/deck.pptx", Name: "deck.pptx", Size: 4, ContentType: "application/x", SHA256: "ab"},
		{ID: "art_2", Path: "outputs/notes.md", Name: "notes.md", Size: 2},
	}, nil
}

type artifactSigner struct {
	sandboxapi.TaskWorkspace
	signed []string
}

func (s *artifactSigner) ArtifactURL(_ context.Context, _, taskID, id string, ttl time.Duration) (sandboxapi.FileURL, error) {
	s.signed = append(s.signed, taskID+":"+id+":"+ttl.String())
	return sandboxapi.FileURL{URL: "https://s3.test/" + id}, nil
}

func TestRunArtifactsAreSignedFromTheFilesTaskAndOnlyWhatTheRunDelivered(t *testing.T) {
	s, p, _, _, _, _ := createSurface(t)
	files, signer := &publishedArtifacts{}, &artifactSigner{}
	s.d.TaskFiles, s.d.Workspaces, s.d.AppURL = files, signer, "https://app.test/"
	ws, _ := scope.NewWorkspace(p.WorkspaceID, "acme")
	parent, child := uuid.NewString(), uuid.NewString()
	if err := s.d.DB.Write(context.Background(), ws, func(ctx context.Context, tx db.Session) error {
		if err := (store.Runs{}).CreateTask(ctx, tx, store.NewTask{ID: parent, AgentID: p.AgentID, Description: "d", Status: "completed", CreatedBy: p.UserID}, time.Now()); err != nil {
			return err
		}
		if err := (store.Runs{}).CreateTask(ctx, tx, store.NewTask{ID: child, AgentID: p.AgentID, Description: "d", Status: "running",
			CreatedBy: p.UserID, Metadata: map[string]any{WorkspaceTaskKey: parent}}, time.Now()); err != nil {
			return err
		}
		_, err := (store.Runs{}).SetOutcome(ctx, tx, child, domain.Outcome{Status: "completed", Result: domain.Ordered{{Key: "artifacts", Value: []any{"outputs/notes.md"}}}}, time.Now())
		return err
	}); err != nil {
		t.Fatal(err)
	}
	c := callerIn(t, p.WorkspaceID, p.UserID)
	c.Workspace = ws

	got, err := s.PlatformRuns().Artifacts(context.Background(), c, parent, 10*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if got.WebURL != "https://app.test/w/acme/tasks/"+parent+"/artifacts" || len(got.Artifacts) != 2 {
		t.Fatalf("parent %+v", got)
	}
	a := got.Artifacts[0]
	if a.ID != "art_1" || a.URL != "https://s3.test/art_1" || a.ExpiresIn != 600 || a.SHA256 == nil || *a.SHA256 != "ab" || got.Artifacts[1].ContentType != nil {
		t.Fatalf("artifact %+v", got.Artifacts)
	}

	got, err = s.PlatformRuns().Artifacts(context.Background(), c, child, 10*time.Minute)
	if err != nil || len(got.Artifacts) != 1 || got.Artifacts[0].ID != "art_2" {
		t.Fatalf("child %+v %v", got, err)
	}
	if files.listed[1] != parent || signer.signed[len(signer.signed)-1] != parent+":art_2:10m0s" {
		t.Fatalf("listed %v signed %v", files.listed, signer.signed)
	}

	other := callerIn(t, uuid.NewString(), p.UserID)
	if _, err := s.PlatformRuns().Artifacts(context.Background(), other, parent, time.Minute); err == nil || err.Error() != runNotFound {
		t.Fatalf("foreign workspace: %v", err)
	}
	s.d.Workspaces = nil
	if _, err := s.PlatformRuns().Artifacts(context.Background(), c, parent, time.Minute); err == nil {
		t.Fatal("signed without a task workspace")
	}
}
