package handlers

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/identity/service"
)

// MountPermissions registers a folder's permission routes. The routes check
// per object (the caller manages the folder the path names), so a person who
// reaches the workspace by folders may call them.
func MountPermissions(r chi.Router, errs *httpx.Errors, edge Edge, svc *service.Service) {
	s := &Server{svc: svc, edge: edge, errs: errs}
	h := func(fn func(http.ResponseWriter, *http.Request) error) http.HandlerFunc {
		return errs.Handler(fn).ServeHTTP
	}
	w := r.With(edge.Workspace)
	base := httpx.WorkspacePrefix + "/projects/{project_id}/permissions"
	w.Get(base, h(s.listPermissions))
	w.Post(base, h(s.grantPermission))
	w.Patch(base+"/{permission_id}", h(s.updatePermission))
	w.Delete(base+"/{permission_id}", h(s.revokePermission))
}

func permissionObject(p service.Permission) wirejson.Object {
	var from any
	if p.InheritedFrom != nil {
		f := wirejson.Object{{Key: "type", Value: p.InheritedFrom.Type}, {Key: "id", Value: p.InheritedFrom.ID}}
		if p.InheritedFrom.Name != "" {
			f = append(f, wirejson.Member{Key: "name", Value: p.InheritedFrom.Name})
		}
		from = f
	}
	return wirejson.Object{
		{Key: "id", Value: p.ID},
		{Key: "type", Value: p.Type},
		{Key: "subject", Value: wirejson.Object{
			{Key: "id", Value: strOrNil(&p.Subject.ID)}, {Key: "name", Value: strOrNil(p.Subject.Name)}, {Key: "email", Value: strOrNil(p.Subject.Email)},
			{Key: "picture", Value: strOrNil(p.Subject.Picture)},
		}},
		{Key: "role", Value: p.Role},
		{Key: "app_role", Value: appRoleOrNil(p.AppRole)},
		{Key: "inherited", Value: p.Inherited},
		{Key: "inherited_from", Value: from},
		{Key: "status", Value: p.Status},
	}
}

func appRoleOrNil(role string) any {
	if role == "" {
		return nil
	}
	return role
}

// appRoleField is the optional app_role: absent is nil (keep), null is ""
// (no app role), a string is that role.
func appRoleField(o wirejson.Object, errs *[]httpx.FieldError) *string {
	v, set := str(o, "app_role", 1, 64, true, errs)
	if !set {
		return nil
	}
	if v == nil {
		none := ""
		return &none
	}
	return v
}

func projectParam(r *http.Request) (string, error) {
	id, err := pathUUID(r, "project_id")
	return id.String(), err
}

func (s *Server) listPermissions(w http.ResponseWriter, r *http.Request) error {
	c, err := caller(r.Context())
	if err != nil {
		return err
	}
	project, err := projectParam(r)
	if err != nil {
		return err
	}
	perms, err := s.svc.ListPermissions(r.Context(), c, project)
	if err != nil {
		return err
	}
	out := make([]wirejson.Object, len(perms))
	for i, p := range perms {
		out[i] = permissionObject(p)
	}
	return writeList(w, out)
}

func (s *Server) grantPermission(w http.ResponseWriter, r *http.Request) error {
	c, err := caller(r.Context())
	if err != nil {
		return err
	}
	project, err := projectParam(r)
	if err != nil {
		return err
	}
	var grant service.PermissionGrant
	err = body(r, func(o wirejson.Object, errs *[]httpx.FieldError) {
		if v, ok := o.Get("subject"); !ok {
			*errs = append(*errs, httpx.Missing("body", "subject"))
		} else if sub, isObj := v.(wirejson.Object); !isObj {
			*errs = append(*errs, httpx.DictType("body", "subject"))
		} else {
			if id, _ := str(sub, "id", 1, 255, true, errs); id != nil {
				grant.UserID = *id
			}
			if email, _ := str(sub, "email", 1, InvitationEmailMaxLength, true, errs); email != nil {
				if validEmail(*email) {
					grant.Email = *email
				} else {
					*errs = append(*errs, httpx.StringPatternMismatch(InvitationEmailPattern, "body", "subject", "email"))
				}
			}
		}
		grant.Role = requiredStr(o, "role", errs)
		grant.AppRole = appRoleField(o, errs)
	})
	if err != nil {
		return err
	}
	granted, err := s.svc.GrantPermission(r.Context(), c, project, grant)
	if err != nil {
		return err
	}
	status := http.StatusCreated
	if granted.Invitation != nil {
		status = http.StatusAccepted
	}
	return writeJSON(w, status, permissionObject(granted.Permission))
}

func (s *Server) updatePermission(w http.ResponseWriter, r *http.Request) error {
	c, err := caller(r.Context())
	if err != nil {
		return err
	}
	project, err := projectParam(r)
	if err != nil {
		return err
	}
	var role string
	var appRole *string
	err = body(r, func(o wirejson.Object, errs *[]httpx.FieldError) {
		role = requiredStr(o, "role", errs)
		appRole = appRoleField(o, errs)
	})
	if err != nil {
		return err
	}
	p, err := s.svc.UpdatePermission(r.Context(), c, project, chi.URLParam(r, "permission_id"), role, appRole)
	if err != nil {
		return err
	}
	return writeJSON(w, http.StatusOK, permissionObject(p))
}

func (s *Server) revokePermission(w http.ResponseWriter, r *http.Request) error {
	c, err := caller(r.Context())
	if err != nil {
		return err
	}
	project, err := projectParam(r)
	if err != nil {
		return err
	}
	if err := s.svc.RevokePermission(r.Context(), c, project, chi.URLParam(r, "permission_id")); err != nil {
		return err
	}
	return noContent(w)
}
