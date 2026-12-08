package handlers

import (
	"net/http"
	"regexp"

	"github.com/go-chi/chi/v5"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/service"
)

var folderLinkToken = regexp.MustCompile(`^[A-Za-z0-9_-]{16,64}$`)

// MountFolderLinks registers a folder's link: its managers read, set and turn
// it off on the folder; a signed-in person previews and joins it by its token.
func MountFolderLinks(r chi.Router, errs *httpx.Errors, edge Edge, svc *service.Service) {
	s := &Server{svc: svc, edge: edge, errs: errs}
	h := func(fn func(http.ResponseWriter, *http.Request) error) http.HandlerFunc {
		return errs.Handler(fn).ServeHTTP
	}
	w := r.With(edge.Workspace)
	base := httpx.WorkspacePrefix + "/projects/{project_id}/link"
	w.Get(base, h(s.getFolderLink))
	w.Put(base, h(s.setFolderLink))
	w.Delete(base, h(s.revokeFolderLink))
	p := r.With(edge.Principal)
	p.Get("/v1/folder-links/{token}", h(s.previewFolderLink))
	p.Post("/v1/folder-links/{token}/join", h(s.joinFolderLink))
}

func folderLinkObject(v service.FolderLinkView) wirejson.Object {
	return wirejson.Object{
		{Key: "id", Value: v.Link.ID},
		{Key: "project_id", Value: v.Link.ProjectID},
		{Key: "mcp_url", Value: v.MCPURL},
		{Key: "role", Value: v.Link.Role},
		{Key: "app_role", Value: appRoleOrNil(v.Link.AppRole)},
		{Key: "email_domain", Value: strOrNil(v.Link.EmailDomain)},
		{Key: "created_at", Value: utcISO(v.Link.CreatedAt)},
	}
}

func (s *Server) getFolderLink(w http.ResponseWriter, r *http.Request) error {
	c, err := caller(r.Context())
	if err != nil {
		return err
	}
	project, err := projectParam(r)
	if err != nil {
		return err
	}
	v, err := s.svc.FolderLink(r.Context(), c, project)
	if err != nil {
		return err
	}
	var link any
	if v != nil {
		link = folderLinkObject(*v)
	}
	return writeJSON(w, http.StatusOK, wirejson.Object{{Key: "link", Value: link}})
}

func (s *Server) setFolderLink(w http.ResponseWriter, r *http.Request) error {
	c, err := caller(r.Context())
	if err != nil {
		return err
	}
	project, err := projectParam(r)
	if err != nil {
		return err
	}
	var set service.FolderLinkSettings
	var reset bool
	err = body(r, func(o wirejson.Object, errs *[]httpx.FieldError) {
		for _, m := range o {
			switch m.Key {
			case "role", "app_role", "email_domain", "reset":
			default:
				*errs = append(*errs, httpx.ExtraForbidden("body", m.Key))
			}
		}
		set.Role = requiredStr(o, "role", errs)
		if role := appRoleField(o, errs); role != nil {
			set.AppRole = *role
		}
		set.EmailDomain, _ = str(o, "email_domain", 0, 255, true, errs)
		if v, ok := o.Get("reset"); ok && v != nil {
			b, isBool := v.(bool)
			if !isBool {
				*errs = append(*errs, httpx.BoolType("body", "reset"))
			}
			reset = b
		}
	})
	if err != nil {
		return err
	}
	v, err := s.svc.SetFolderLink(r.Context(), c, project, set, reset)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, folderLinkObject(v))
}

func (s *Server) revokeFolderLink(w http.ResponseWriter, r *http.Request) error {
	c, err := caller(r.Context())
	if err != nil {
		return err
	}
	project, err := projectParam(r)
	if err != nil {
		return err
	}
	if err := s.svc.RevokeFolderLink(r.Context(), c, project); err != nil {
		return err
	}
	return noContent(w)
}

func linkToken(r *http.Request) (string, error) {
	token := chi.URLParam(r, "token")
	if !folderLinkToken.MatchString(token) {
		return "", domain.ErrFolderLinkNotFound
	}
	return token, nil
}

// joinedObject is what joining the link gives, with the workspace it is in.
func joinedObject(v service.FolderLinkView) wirejson.Object {
	return wirejson.Object{
		{Key: "workspace", Value: wirejson.Object{{Key: "slug", Value: v.WorkspaceSlug}, {Key: "name", Value: v.WorkspaceName}}},
		{Key: "folder", Value: wirejson.Object{{Key: "id", Value: v.Link.ProjectID}, {Key: "name", Value: v.FolderName}}},
		{Key: "role", Value: v.Link.Role},
		{Key: "app_role", Value: appRoleOrNil(v.Link.AppRole)},
		{Key: "email_domain", Value: strOrNil(v.Link.EmailDomain)},
	}
}

func (s *Server) previewFolderLink(w http.ResponseWriter, r *http.Request) error {
	if _, err := principal(r.Context()); err != nil {
		return err
	}
	token, err := linkToken(r)
	if err != nil {
		return err
	}
	v, err := s.svc.PreviewFolderLink(r.Context(), token)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, joinedObject(v))
}

func (s *Server) joinFolderLink(w http.ResponseWriter, r *http.Request) error {
	p, err := principal(r.Context())
	if err != nil {
		return err
	}
	token, err := linkToken(r)
	if err != nil {
		return err
	}
	v, err := s.svc.JoinFolderLink(r.Context(), p, token)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, joinedObject(v))
}
