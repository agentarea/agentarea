package service

import (
	"context"
	"errors"

	sandboxapi "github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/api"
)

// ValidateArtifacts is the completion barrier: the declared sandbox files are
// persisted into the workspace artifacts, each path with the media type
// declared for it, and checked; the verdict fails closed.
func (s *Service) ValidateArtifacts(ctx context.Context, p Principal, taskID string, paths []string, mediaTypes map[string]string) (sandboxapi.ArtifactValidation, error) {
	if _, err := workspace(p); err != nil {
		return sandboxapi.ArtifactValidation{}, err
	}
	if s.d.Runtime == nil {
		return sandboxapi.ArtifactValidation{}, errors.New("validating artifacts needs the sandbox runtime")
	}
	declared := make([]sandboxapi.DeclaredArtifact, 0, len(paths))
	for _, path := range paths {
		declared = append(declared, sandboxapi.DeclaredArtifact{Path: path, MediaType: mediaTypes[path]})
	}
	v, err := s.d.Runtime.ValidateArtifacts(ctx, p.WorkspaceID, taskID, declared)
	if err != nil {
		return sandboxapi.ArtifactValidation{}, err
	}
	switch v.State {
	case "passed", "failed", "unavailable":
	default:
		v.State = "unavailable"
	}
	if v.State == "passed" && len(v.Issues) > 0 {
		v.State = "failed"
	}
	return v, nil
}
