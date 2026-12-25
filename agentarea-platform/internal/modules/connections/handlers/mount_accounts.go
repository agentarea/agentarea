package handlers

import (
	"net/http"
	"net/url"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx"
	"github.com/agentarea/agentarea/agentarea-platform/internal/kernel/httpx/wirejson"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/api"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/domain"
	"github.com/agentarea/agentarea/agentarea-platform/internal/modules/connections/service"
)

// mountAccounts routes the accounts an app's end users connect (ADR-0084).
// The app's side sits under the connection and asks to edit it: whose accounts
// are connected is not for everyone who may see the connection. The visitor's
// side, /v1/connect, has no session: the link and the browser's secret are the
// credentials.
func mountAccounts(g group) {
	svc := g.s.svc
	if !svc.OAuthConnectReady() {
		return
	}
	h := func(r chi.Router, method, path string, f func(http.ResponseWriter, *http.Request, *service.Service) error) {
		r.Method(method, path, g.errs.Handler(func(w http.ResponseWriter, r *http.Request) error { return f(w, r, svc) }))
	}
	h(g.r, http.MethodGet, "/v1/connect/{token}", connectPage)
	h(g.r, http.MethodPost, "/v1/connect/{token}/start", startConnect)
	h(g.r, http.MethodPost, "/v1/connect/finish", finishConnect)
	if !svc.OpenAPIWritesReady() {
		return
	}
	one := httpx.WorkspacePrefix + "/connections/{connection_id}"
	r := g.base.With(editsConnection(g.s, g.errs, "connection_id"), onlyKind(g.s, g.errs, api.KindOpenAPI, "accounts"))
	h(r, http.MethodPut, one+"/accounts", setAccounts)
	h(r, http.MethodGet, one+"/accounts", listAccounts)
	h(r, http.MethodPost, one+"/accounts/{account_id}/confirm", confirmAccount)
	h(r, http.MethodDelete, one+"/accounts/{account_id}", deleteAccount)
	h(r, http.MethodPost, one+"/connect-sessions", createConnectSession)
}

func accountJSON(a domain.Account) wirejson.Object {
	return wirejson.Object{
		{Key: "id", Value: a.ID},
		{Key: "connection_id", Value: a.ConnectionID},
		{Key: "end_user_id", Value: a.EndUserID},
		{Key: "label", Value: orNil(a.Label)},
		{Key: "status", Value: a.Status},
		{Key: "created_at", Value: a.CreatedAt.UTC().Format(time.RFC3339)},
		{Key: "updated_at", Value: a.UpdatedAt.UTC().Format(time.RFC3339)},
	}
}

// knownFields is a JSON object body with no keys but known.
func knownFields(r *http.Request, known ...string) (wirejson.Object, []httpx.FieldError, error) {
	v, err := readBody(r)
	if err != nil {
		return nil, nil, err
	}
	var fes []httpx.FieldError
	o, ok := model(v, &fes)
	if !ok {
		return nil, fes, nil
	}
	for _, m := range o {
		found := false
		for _, k := range known {
			found = found || k == m.Key
		}
		if !found {
			fes = append(fes, httpx.ExtraForbidden("body", m.Key))
		}
	}
	return o, fes, nil
}

func requiredText(o wirejson.Object, key string, maxLen int, fes *[]httpx.FieldError) string {
	s, ok := reqStr(o, key, fes)
	if !ok {
		return ""
	}
	switch n := utf8.RuneCountInString(s); {
	case n < 1:
		*fes = append(*fes, httpx.StringTooShort(1, "body", key))
	case n > maxLen:
		*fes = append(*fes, httpx.StringTooLong(maxLen, "body", key))
	}
	return s
}

func optionalText(o wirejson.Object, key string, maxLen int, fes *[]httpx.FieldError) string {
	if s := oauthBoundedStr(o, key, 1, maxLen, fes); s != nil {
		return *s
	}
	return ""
}

func setAccounts(w http.ResponseWriter, r *http.Request, svc *service.Service) error {
	o, fes, err := knownFields(r, "accounts")
	if err != nil {
		return err
	}
	mode := requiredText(o, "accounts", 16, &fes)
	if mode != "" && mode != domain.AccountsWorkspace && mode != domain.AccountsEndUser {
		fes = append(fes, httpx.LiteralError([]string{domain.AccountsWorkspace, domain.AccountsEndUser}, "body", "accounts"))
	}
	if err := httpx.Validation(fes...); err != nil {
		return err
	}
	c, err := caller(r.Context())
	if err != nil {
		return err
	}
	if err := svc.SetAccounts(r.Context(), c, pathID(r, "connection_id"), mode); err != nil {
		return err
	}
	return ok(w, wirejson.Object{{Key: "accounts", Value: mode}})
}

func listAccounts(w http.ResponseWriter, r *http.Request, svc *service.Service) error {
	c, err := caller(r.Context())
	if err != nil {
		return err
	}
	var endUser *string
	if v, given := last(r.URL.Query(), "end_user_id"); given {
		endUser = &v
	}
	found, err := svc.ListAccounts(r.Context(), c, pathID(r, "connection_id"), endUser)
	if err != nil {
		return err
	}
	out := make([]any, len(found.Items))
	for i, a := range found.Items {
		out[i] = accountJSON(a)
	}
	var host any
	if found.ConnectHost != "" {
		host = found.ConnectHost
	}
	return ok(w, wirejson.Object{{Key: "items", Value: out}, {Key: "connect_host", Value: host}, {Key: "redirect_uri", Value: found.RedirectURI}})
}

func confirmAccount(w http.ResponseWriter, r *http.Request, svc *service.Service) error {
	o, fes, err := knownFields(r, "end_user_id", "connect_code")
	if err != nil {
		return err
	}
	in := service.Confirmation{EndUserID: requiredText(o, "end_user_id", 256, &fes), Code: optionalText(o, "connect_code", 256, &fes)}
	id, fe := httpx.ValidateUUID(chi.URLParam(r, "account_id"), "path", "account_id")
	if fe != nil {
		fes = append(fes, *fe)
	}
	if err := httpx.Validation(fes...); err != nil {
		return err
	}
	c, err := caller(r.Context())
	if err != nil {
		return err
	}
	a, err := svc.ConfirmAccount(r.Context(), c, pathID(r, "connection_id"), uuidOf(id), in)
	if err != nil {
		return err
	}
	return ok(w, accountJSON(a))
}

func deleteAccount(w http.ResponseWriter, r *http.Request, svc *service.Service) error {
	id, fe := httpx.ValidateUUID(chi.URLParam(r, "account_id"), "path", "account_id")
	if fe != nil {
		return httpx.Validation(*fe)
	}
	c, err := caller(r.Context())
	if err != nil {
		return err
	}
	if err := svc.DeleteAccount(r.Context(), c, pathID(r, "connection_id"), uuidOf(id)); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func createConnectSession(w http.ResponseWriter, r *http.Request, svc *service.Service) error {
	o, fes, err := knownFields(r, "end_user_id", "app_name", "return_url", "expires_in")
	if err != nil {
		return err
	}
	in := service.ConnectSessionNew{EndUserID: requiredText(o, "end_user_id", 256, &fes),
		AppName: optionalText(o, "app_name", 80, &fes), ReturnURL: optionalText(o, "return_url", 2048, &fes)}
	if n, _ := optInt(o, "expires_in", 60, int64(service.MaxConnectSessionTTL.Seconds()), &fes); n != nil {
		in.TTL = time.Duration(*n) * time.Second
	}
	if err := httpx.Validation(fes...); err != nil {
		return err
	}
	c, err := caller(r.Context())
	if err != nil {
		return err
	}
	l, err := svc.CreateConnectSession(r.Context(), c, pathID(r, "connection_id"), in)
	if err != nil {
		return oauthHTTPError(err)
	}
	return writeOAuthJSON(w, http.StatusCreated, wirejson.Object{{Key: "url", Value: l.URL}, {Key: "expires_at", Value: l.ExpiresAt.UTC().Format(time.RFC3339)}})
}

func connectPageJSON(p service.ConnectPage) wirejson.Object {
	var icon any
	if p.IconURL != "" {
		icon = p.IconURL
	}
	return wirejson.Object{
		{Key: "app_name", Value: p.AppName}, {Key: "connection_name", Value: p.ConnectionName}, {Key: "icon_url", Value: icon},
		{Key: "own_address", Value: p.OwnAddress},
	}
}

func connectPage(w http.ResponseWriter, r *http.Request, svc *service.Service) error {
	p, err := svc.ConnectPage(r.Context(), pathToken(r), openedOn(r))
	if err != nil {
		return err
	}
	return ok(w, connectPageJSON(p))
}

func startConnect(w http.ResponseWriter, r *http.Request, svc *service.Service) error {
	loc, browser, err := svc.StartConnect(r.Context(), pathToken(r), openedOn(r))
	if err != nil {
		return err
	}
	return ok(w, wirejson.Object{{Key: "authorize_url", Value: loc}, {Key: "browser_secret", Value: browser}})
}

// openedOn is the address the visitor has the page open on, as the webapp saw it.
func openedOn(r *http.Request) string {
	host, _ := last(r.URL.Query(), "host")
	return host
}

func pathToken(r *http.Request) string {
	t, err := url.PathUnescape(chi.URLParam(r, "token"))
	if err != nil {
		return ""
	}
	return t
}

func finishConnect(w http.ResponseWriter, r *http.Request, svc *service.Service) error {
	o, fes, err := knownFields(r, "token", "browser_secret")
	if err != nil {
		return err
	}
	token, browser := requiredText(o, "token", 256, &fes), requiredText(o, "browser_secret", 256, &fes)
	if err := httpx.Validation(fes...); err != nil {
		return err
	}
	done, err := svc.FinishConnect(r.Context(), token, browser)
	if err != nil {
		return err
	}
	var loc any
	if done.Location != "" {
		loc = done.Location
	}
	return ok(w, append(connectPageJSON(done.Page), wirejson.Member{Key: "location", Value: loc}))
}
