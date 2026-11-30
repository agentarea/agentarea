package service

import (
	"context"
	"encoding/json"
	"fmt"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/backends/sandboxcontrolauth"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/sandbox/domain"
)

const outputsDir = "outputs"

func normalizeDeclared(raw string) (string, error) {
	candidate := strings.TrimSpace(raw)
	for _, prefix := range []string{"/workspace/", "./"} {
		if strings.HasPrefix(candidate, prefix) {
			candidate = candidate[len(prefix):]
			break
		}
	}
	return domain.NormalizeWorkspacePath(candidate)
}

func storeUnavailable(msg string) api.ArtifactValidation {
	return api.ArtifactValidation{
		State: "unavailable", Capability: "published_artifact_store",
		Issues: []api.ArtifactIssue{{Validator: "published_artifact", Code: "capability_unavailable", Message: msg}},
	}
}

// ValidateArtifacts is validate_published_artifacts: every declared path and
// every delivered file is published before the task completes.
func (r runtime) ValidateArtifacts(ctx context.Context, workspaceID, taskID string, declaredArtifacts []api.DeclaredArtifact) (api.ArtifactValidation, error) {
	var declared []string
	mediaTypes := map[string]string{}
	for _, a := range declaredArtifacts {
		p, err := normalizeDeclared(a.Path)
		if err != nil {
			return api.ArtifactValidation{State: "failed", Issues: []api.ArtifactIssue{{
				Path: a.Path, Validator: "published_artifact", Code: "invalid_artifact_path", Message: err.Error(),
			}}}, nil
		}
		if a.MediaType != "" {
			if prev, ok := mediaTypes[p]; ok && prev != a.MediaType {
				return api.ArtifactValidation{State: "failed", Issues: []api.ArtifactIssue{{
					Path: a.Path, Validator: "published_artifact", Code: "conflicting_media_type",
					Message: p + " is declared as both " + prev + " and " + a.MediaType,
				}}}, nil
			}
			mediaTypes[p] = a.MediaType
		}
		if !containsString(declared, p) {
			declared = append(declared, p)
		}
	}
	m := r.s.d.Manager
	if m.URL == "" || m.FileSecret == "" {
		if len(declared) == 0 {
			return api.ArtifactValidation{State: "passed"}, nil
		}
		return storeUnavailable("artifact store authentication is not configured"), nil
	}
	outputs, fail := r.deliveredInSandbox(ctx, workspaceID, taskID)
	if fail != nil {
		return *fail, ctx.Err()
	}
	for _, p := range outputs {
		if !containsString(declared, p) {
			declared = append(declared, p)
		}
	}
	var out api.ArtifactValidation
	var published map[string]publishedArtifact
	for _, p := range declared {
		req := map[string]string{"workspace_id": workspaceID, "task_id": taskID, "path": p}
		if mt := mediaTypes[p]; mt != "" {
			req["content_type"] = mt
		}
		body, err := json.Marshal(req)
		if err != nil {
			return api.ArtifactValidation{}, err
		}
		h, err := r.s.fileAuth(sandboxcontrolauth.ScopeArtifactsWrite, workspaceID, taskID, http.MethodPost, nil, body)
		if err != nil {
			return api.ArtifactValidation{}, err
		}
		h.Set("Content-Type", "application/json")
		resp, err := r.s.call(ctx, http.MethodPost, r.s.managerURL("/sandbox/artifacts", nil), h, body, 60*time.Second)
		if err != nil {
			if ctx.Err() != nil {
				return api.ArtifactValidation{}, ctx.Err()
			}
			r.s.d.Log.WarnContext(ctx, "artifact store could not be reached", "error", err)
			return storeUnavailable("artifact store could not be reached"), nil
		}
		if resp.Status == http.StatusNotFound || resp.Status == http.StatusGone {
			if published == nil {
				var fail *api.ArtifactValidation
				if published, fail = r.publishedArtifacts(ctx, workspaceID, taskID); fail != nil {
					return *fail, ctx.Err()
				}
			}
			if a, ok := published[p]; !ok {
				out.Issues = append(out.Issues, api.ArtifactIssue{Path: p, Validator: "published_artifact", Code: "artifact_missing",
					Message: "file not found: " + p + "; write it before completing, or drop it from artifacts"})
			} else if mt := mediaTypes[p]; mt != "" && !sameMediaType(mt, a.contentType) {
				out.Issues = append(out.Issues, api.ArtifactIssue{Path: p, Validator: "published_artifact", Code: "media_type_not_applied",
					Message: p + " is already published as " + a.contentType + " and is not in the sandbox to publish again as " + mt +
						"; drop it from media_types"})
			} else {
				out.Evidence = append(out.Evidence, a.evidence)
			}
			continue
		}
		ev, issue, blocked := publicationOutcome(p, resp)
		switch {
		case blocked != nil:
			return *blocked, nil
		case issue != nil:
			out.Issues = append(out.Issues, *issue)
		default:
			out.Evidence = append(out.Evidence, *ev)
		}
	}
	out.State = "passed"
	if len(out.Issues) > 0 {
		out.State = "failed"
	}
	return out, nil
}

// delivered is whether a task file goes out with the task's answer: a file at
// the top of the working directory, as a task names one (answer.txt,
// report.pdf), or one under outputs/. Dotfiles and folders other than outputs/
// (downloads, a cloned repository, inputs/) stay task files only.
func delivered(p string) bool {
	if strings.HasPrefix(p, outputsDir+"/") {
		return true
	}
	return !strings.Contains(p, "/") && !strings.HasPrefix(p, ".")
}

func (r runtime) deliveredInSandbox(ctx context.Context, workspaceID, taskID string) ([]string, *api.ArtifactValidation) {
	q := url.Values{"workspace_id": {workspaceID}, "task_id": {taskID}, "list": {""}, "ensure": {"false"}}
	h, err := r.s.fileAuth(sandboxcontrolauth.ScopeFilesRead, workspaceID, taskID, http.MethodGet, q, nil)
	var resp managerResponse
	if err == nil {
		resp, err = r.s.call(ctx, http.MethodGet, r.s.managerURL("/sandbox/files", q), h, nil, 60*time.Second)
	}
	if err != nil {
		r.s.d.Log.WarnContext(ctx, "sandbox outputs could not be listed", "error", err)
		v := storeUnavailable("sandbox outputs could not be listed")
		return nil, &v
	}
	if resp.Status == http.StatusGone {
		return nil, nil
	}
	if resp.Status != http.StatusOK {
		v := storeUnavailable(fmt.Sprintf("sandbox outputs listing returned HTTP %d", resp.Status))
		return nil, &v
	}
	invalid := func() ([]string, *api.ArtifactValidation) {
		v := storeUnavailable("sandbox outputs listing returned an invalid response")
		return nil, &v
	}
	body, err := decodeObject(resp.Body)
	if err != nil {
		return invalid()
	}
	raw, ok := body["paths"].([]any)
	if !ok {
		return invalid()
	}
	var out []string
	for _, item := range raw {
		p, err := normalizeDeclared(strOf(item))
		if err != nil {
			return invalid()
		}
		if delivered(p) {
			out = append(out, p)
		}
	}
	return out, nil
}

type publishedArtifact struct {
	evidence    api.ArtifactEvidence
	contentType string
}

// publishedArtifacts is the newest published file of the task at each path: what a declared
// path the sandbox does not hold (gone, or never there: a runner's, a delegate's) is.
func (r runtime) publishedArtifacts(ctx context.Context, workspaceID, taskID string) (map[string]publishedArtifact, *api.ArtifactValidation) {
	q := taskQuery(workspaceID, taskID)
	h, err := r.s.fileAuth(sandboxcontrolauth.ScopeArtifactsRead, workspaceID, taskID, http.MethodGet, q, nil)
	var resp managerResponse
	if err == nil {
		resp, err = r.s.call(ctx, http.MethodGet, r.s.managerURL("/sandbox/artifacts", q), h, nil, 60*time.Second)
	}
	if err != nil {
		r.s.d.Log.WarnContext(ctx, "published artifacts could not be listed", "error", err)
		v := storeUnavailable("published artifacts could not be listed")
		return nil, &v
	}
	if resp.Status != http.StatusOK {
		v := storeUnavailable(fmt.Sprintf("published artifacts listing returned HTTP %d", resp.Status))
		return nil, &v
	}
	items, err := parseArtifactList(resp.Body)
	if err != nil {
		v := storeUnavailable("published artifacts listing returned an invalid response")
		return nil, &v
	}
	out := map[string]publishedArtifact{}
	for _, a := range items {
		if _, newer := out[a.Path]; newer || !isSHA256(a.SHA256) || a.Size < 0 {
			continue
		}
		out[a.Path] = publishedArtifact{
			evidence:    api.ArtifactEvidence{Path: a.Path, Validator: "published_artifact", SHA256: a.SHA256, Size: a.Size},
			contentType: a.ContentType,
		}
	}
	return out, nil
}

func sameMediaType(a, b string) bool {
	aBase, aParams, errA := mime.ParseMediaType(a)
	bBase, bParams, errB := mime.ParseMediaType(b)
	return errA == nil && errB == nil && mime.FormatMediaType(aBase, aParams) == mime.FormatMediaType(bBase, bParams)
}

func publicationOutcome(p string, resp managerResponse) (*api.ArtifactEvidence, *api.ArtifactIssue, *api.ArtifactValidation) {
	blocked := func(msg string) (*api.ArtifactEvidence, *api.ArtifactIssue, *api.ArtifactValidation) {
		v := storeUnavailable(msg)
		return nil, nil, &v
	}
	switch resp.Status {
	case http.StatusRequestEntityTooLarge:
		return nil, &api.ArtifactIssue{Path: p, Validator: "published_artifact", Code: "artifact_quota_exceeded",
			Message: "declared file exceeds the task artifact quota"}, nil
	case http.StatusCreated:
	default:
		return blocked(fmt.Sprintf("artifact store returned HTTP %d for %s", resp.Status, p))
	}
	item, err := decodeObject(resp.Body)
	if err != nil {
		return blocked("artifact store returned an invalid response")
	}
	rawSHA, hasSHA := item["sha256"]
	rawSize, hasSize := item["size"]
	if !hasSHA || !hasSize {
		return blocked("artifact store returned an invalid response")
	}
	sha := strOf(rawSHA)
	size, isInt := pyInt(rawSize)
	if !isSHA256(sha) || !isInt || size < 0 {
		return blocked(fmt.Sprintf("published artifact %s has no valid identity", p))
	}
	return &api.ArtifactEvidence{Path: p, Validator: "published_artifact", SHA256: sha, Size: size}, nil, nil
}

// pyInt is isinstance(v, int) over a decoded JSON value; a bool counts.
func pyInt(v any) (int64, bool) {
	switch x := v.(type) {
	case bool:
		if x {
			return 1, true
		}
		return 0, true
	case json.Number:
		n, err := x.Int64()
		return n, err == nil && !strings.ContainsAny(x.String(), ".eE")
	}
	return 0, false
}
